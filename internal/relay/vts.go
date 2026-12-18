package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/gorilla/websocket"
)

const (
	vtsDialTimeout     = 5 * time.Second
	vtsTokenWait       = 2 * time.Minute
	vtsAuthWait        = 15 * time.Second
	vtsStateWait       = 6 * time.Second
	vtsWriteTimeout    = 2 * time.Second
	vtsMaxMessageBytes = 4 << 20
)

type userFacingError struct {
	text string
}

func (e *userFacingError) Error() string { return e.text }

func userErrorf(format string, args ...any) error {
	return &userFacingError{text: fmt.Sprintf(format, args...)}
}

// vtsLoop keeps one plugin-API connection alive and reconnects with a short
// capped backoff. Authentication state and the WebSocket connection are owned
// entirely by this goroutine.
func (b *Bridge) vtsLoop(ctx context.Context, cfg Config, runID uint64) {
	defer b.runWG.Done()
	backoff := time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		started := b.now()
		err := b.runVTSSession(ctx, cfg, runID)
		if ctx.Err() != nil {
			return
		}
		message := friendlyVTSError(err)
		b.setVTS("error", message, "")
		b.addLog("warn", message)
		if isAuthDenied(err) {
			// Asking again immediately would pop the VTS Allow window every few
			// seconds after the user explicitly clicked Deny. Wait for the user
			// to pause/start or save settings, which restarts this loop.
			<-ctx.Done()
			return
		}

		if b.now().Sub(started) > 20*time.Second {
			backoff = time.Second
		}
		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return
		case <-timer.C:
		}
		backoff *= 2
		if backoff > 5*time.Second {
			backoff = 5 * time.Second
		}
	}
}

func (b *Bridge) runVTSSession(ctx context.Context, cfg Config, runID uint64) error {
	b.setVTS("connecting", "正在连接 PC VTube Studio…", "")

	dialer := &websocket.Dialer{
		HandshakeTimeout: vtsDialTimeout,
		Proxy:            nil, // local/LAN endpoint; a system proxy must not intercept it
	}
	dialCtx, cancel := context.WithTimeout(ctx, vtsDialTimeout+time.Second)
	conn, resp, err := dialer.DialContext(dialCtx, cfg.VTSURL, nil)
	cancel()
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return userErrorf("无法连接 PC VTube Studio：请确认 VTube Studio 正在运行、已开启「插件 API 访问」，且地址和端口正确")
	}
	defer conn.Close()
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	conn.SetReadLimit(vtsMaxMessageBytes)

	if _, err := b.authorize(ctx, conn, cfg, runID); err != nil {
		return err
	}

	var state struct {
		Active                      bool   `json:"active"`
		VTubeStudioVersion          string `json:"vTubeStudioVersion"`
		CurrentSessionAuthenticated bool   `json:"currentSessionAuthenticated"`
	}
	stateMsg, err := exchange(ctx, conn, vtsRequest{
		APIName:     apiName,
		APIVersion:  apiVersion,
		RequestID:   b.nextRequestID(),
		MessageType: "APIStateRequest",
	}, "APIStateResponse", vtsStateWait)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var apiErr *vtsAPIError
		if !errors.As(err, &apiErr) {
			return err
		}
		// Not fatal: an older VTS may reject state polling but still accept
		// InjectParameterDataRequest.
	} else {
		_ = json.Unmarshal(stateMsg.Data, &state)
	}

	version := state.VTubeStudioVersion
	b.setVTS("connected", "", version)
	if version != "" {
		b.addLog("info", "已连接 PC VTube Studio "+version)
	} else {
		b.addLog("info", "已连接 PC VTube Studio")
	}
	// The handshake used finite read deadlines. Injection uses a continuous
	// reader, so clear that deadline before handing the socket over.
	_ = conn.SetReadDeadline(time.Time{})
	return b.runInjection(ctx, conn, cfg)
}

// authorize uses a saved token when available. A token that VTS reports as not
// authenticated is discarded and replaced through the normal Allow popup once.
func (b *Bridge) authorize(ctx context.Context, conn *websocket.Conn, cfg Config, runID uint64) (string, error) {
	token := cfg.AuthToken
	if token != "" {
		ok, reason, err := b.authenticate(ctx, conn, cfg, token)
		if err == nil && ok {
			return token, nil
		}
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			var apiErr *vtsAPIError
			if !errors.As(err, &apiErr) || apiErr.ErrorID < 100 || apiErr.ErrorID > 102 {
				return "", err
			}
		}
		_ = reason
		b.updateToken(runID, "")
		b.addLog("warn", "已保存的 VTube Studio 授权令牌已失效，正在重新请求授权")
	}

	b.setVTS("authorizing", fmt.Sprintf("请在 VTube Studio 弹出的窗口中允许 %s 连接", cfg.PluginName), "")
	token, err := b.requestToken(ctx, conn, cfg, runID)
	if err != nil {
		return "", err
	}
	ok, reason, err := b.authenticate(ctx, conn, cfg, token)
	if err != nil {
		return "", err
	}
	if !ok {
		b.updateToken(runID, "")
		text := "VTube Studio 没有接受授权令牌"
		if reason != "" {
			text += "：" + reason
		}
		return "", &userFacingError{text: text}
	}
	return token, nil
}

func (b *Bridge) requestToken(ctx context.Context, conn *websocket.Conn, cfg Config, runID uint64) (string, error) {
	type tokenRequestData struct {
		PluginName      string `json:"pluginName"`
		PluginDeveloper string `json:"pluginDeveloper"`
	}
	msg, err := exchange(ctx, conn, vtsRequest{
		APIName:     apiName,
		APIVersion:  apiVersion,
		RequestID:   b.nextRequestID(),
		MessageType: "AuthenticationTokenRequest",
		Data: tokenRequestData{
			PluginName:      cfg.PluginName,
			PluginDeveloper: cfg.PluginDeveloper,
		},
	}, "AuthenticationTokenResponse", vtsTokenWait)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return "", userErrorf("等待 VTube Studio 授权超时：请在 VTube Studio 弹窗中点击 Allow 后重试")
		}
		return "", err
	}
	var data struct {
		AuthenticationToken string `json:"authenticationToken"`
	}
	if err := json.Unmarshal(msg.Data, &data); err != nil || data.AuthenticationToken == "" {
		return "", userErrorf("VTube Studio 返回的授权令牌为空")
	}
	b.updateToken(runID, data.AuthenticationToken)
	return data.AuthenticationToken, nil
}

func (b *Bridge) authenticate(ctx context.Context, conn *websocket.Conn, cfg Config, token string) (bool, string, error) {
	type authData struct {
		PluginName          string `json:"pluginName"`
		PluginDeveloper     string `json:"pluginDeveloper"`
		AuthenticationToken string `json:"authenticationToken"`
	}
	msg, err := exchange(ctx, conn, vtsRequest{
		APIName:     apiName,
		APIVersion:  apiVersion,
		RequestID:   b.nextRequestID(),
		MessageType: "AuthenticationRequest",
		Data: authData{
			PluginName:          cfg.PluginName,
			PluginDeveloper:     cfg.PluginDeveloper,
			AuthenticationToken: token,
		},
	}, "AuthenticationResponse", vtsAuthWait)
	if err != nil {
		return false, "", err
	}
	var data struct {
		Authenticated bool   `json:"authenticated"`
		Reason        string `json:"reason"`
	}
	if err := json.Unmarshal(msg.Data, &data); err != nil {
		return false, "", fmt.Errorf("解析 AuthenticationResponse 失败: %w", err)
	}
	return data.Authenticated, data.Reason, nil
}

// exchange performs one request/response exchange during the handshake. Once
// the injection loop starts, responses are drained by its reader goroutine.
func exchange(ctx context.Context, conn *websocket.Conn, req vtsRequest, expectedType string, timeout time.Duration) (vtsMessage, error) {
	var out vtsMessage
	_ = conn.SetWriteDeadline(time.Now().Add(vtsWriteTimeout))
	if err := conn.WriteJSON(req); err != nil {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, fmt.Errorf("发送 %s 失败: %w", req.MessageType, err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	for {
		var msg vtsMessage
		if err := conn.ReadJSON(&msg); err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			return out, err
		}
		if msg.MessageType == "APIError" {
			var apiErr vtsAPIError
			_ = json.Unmarshal(msg.Data, &apiErr)
			if apiErr.ErrorID == 0 && apiErr.Message == "" {
				apiErr.Message = "未知错误"
			}
			return out, &apiErr
		}
		if msg.MessageType == expectedType {
			return msg, nil
		}
		// Ignore unrelated pushes (for example an event) while waiting for the
		// response to this specific request.
	}
}

// runInjection is the steady-state loop: a single writer sends the newest
// smoothed frame at the configured rate, while a reader drains every VTS
// response so the socket never backs up.
func (b *Bridge) runInjection(ctx context.Context, conn *websocket.Conn, cfg Config) error {
	fatal := make(chan *vtsAPIError, 1)
	apiErrors := make(chan *vtsAPIError, 64)
	readDone := make(chan error, 1)

	go func() {
		for {
			var msg vtsMessage
			if err := conn.ReadJSON(&msg); err != nil {
				readDone <- err
				return
			}
			if msg.MessageType != "APIError" {
				continue
			}
			var apiErr vtsAPIError
			_ = json.Unmarshal(msg.Data, &apiErr)
			// 1 = API access deactivated, 8 = request requires authentication,
			// 9 = permission missing. Those need a fresh connection.
			if apiErr.ErrorID == 1 || apiErr.ErrorID == 8 || apiErr.ErrorID == 9 {
				select {
				case fatal <- &apiErr:
				default:
				}
			} else {
				select {
				case apiErrors <- &apiErr:
				default:
				}
			}
		}
	}()

	latest := b.latestFrame()
	sentSeq := latest.Seq
	interval := time.Second / time.Duration(cfg.SendRate)
	if interval <= 0 {
		interval = time.Second / DefaultSendRate
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-readDone:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("VTube Studio WebSocket 已断开: %w", err)
		case apiErr := <-fatal:
			return apiErr
		case apiErr := <-apiErrors:
			b.addLog("warn", friendlyVTSError(apiErr))
		case <-ticker.C:
			frame := b.latestFrame()
			if frame.Seq == 0 || frame.Seq == sentSeq {
				continue
			}
			_ = conn.SetWriteDeadline(time.Now().Add(vtsWriteTimeout))
			if err := conn.WriteJSON(buildInjectRequest(b.nextRequestID(), frame)); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("向 VTube Studio 注入面捕数据失败: %w", err)
			}
			sentSeq = frame.Seq
			b.txCount.Add(1)
		}
	}
}

func (b *Bridge) setVTS(status, message, version string) {
	st := VTSStatus{Status: status, Message: message, Version: version}
	if status == "connected" {
		st.ConnectedAt = b.now().UnixMilli()
	}
	b.mu.Lock()
	b.vts = st
	b.mu.Unlock()
}

func friendlyVTSError(err error) string {
	if err == nil {
		return "未知错误"
	}
	var userErr *userFacingError
	if errors.As(err, &userErr) {
		return userErr.text
	}
	var apiErr *vtsAPIError
	if errors.As(err, &apiErr) {
		return friendlyVTSAPIError(apiErr)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return "与 PC VTube Studio 的连接已中断，正在重连"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "等待 VTube Studio 响应超时，正在自动重连"
	}
	return "与 PC VTube Studio 的连接已断开，正在自动重连"
}

func friendlyVTSAPIError(apiErr *vtsAPIError) string {
	switch apiErr.ErrorID {
	case 1:
		return "VTube Studio 的插件 API 访问已关闭，请在 VTube Studio 设置中重新开启「允许插件 API 访问」"
	case 8:
		return "当前 VTube Studio 会话需要重新认证，正在重连"
	case 9:
		return "VTube Studio 拒绝了该 API 请求的权限"
	case 50:
		return "你在 VTube Studio 中拒绝了插件授权。请先暂停再开始转发，然后在弹窗中点击 Allow"
	case 51:
		return "VTube Studio 正在处理另一个插件授权请求，请稍候重试"
	case 52, 53:
		return "插件名称或开发者名称不符合 VTube Studio 的要求（需为 3–32 个字符）"
	case 54:
		return "VTube Studio 拒绝了插件图标"
	case 100, 101, 102:
		return "VTube Studio 的授权令牌无效，请点击「重置授权」重新授权"
	case 453:
		return "VTube Studio 报告有参数不存在，请确认 VTube Studio 版本支持这 20 个默认输入参数"
	default:
		if apiErr.Message != "" {
			return fmt.Sprintf("VTube Studio API 错误 %d：%s", apiErr.ErrorID, apiErr.Message)
		}
		return fmt.Sprintf("VTube Studio API 错误 %d", apiErr.ErrorID)
	}
}

func isAuthDenied(err error) bool {
	var apiErr *vtsAPIError
	return errors.As(err, &apiErr) && apiErr.ErrorID == 50
}
