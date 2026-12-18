package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strings"
	"sync"

	"gitee.com/maoatao/vts-bridge-go/internal/firewall"
	"gitee.com/maoatao/vts-bridge-go/internal/relay"
)

// ConfigInput is the editable subset of relay.Config sent by the config page.
// Token and Enabled are deliberately not writable from the form.
type ConfigInput struct {
	IOSIP             string  `json:"iosIP"`
	VTSIP             string  `json:"vtsIP"`
	Smoothing         float64 `json:"smoothing"`
	SendRate          int     `json:"sendRate"`
	RequestIntervalMS int     `json:"requestIntervalMs"`
	RequestDuration   float64 `json:"requestDuration"`
}

// UIState is the small state object consumed by the desktop frontend. It is
// intentionally limited to status/settings/logs: the face preview, charts and
// 20-parameter dashboard from the old web monitor are gone.
type UIState struct {
	Version    string             `json:"version"`
	ConfigPath string             `json:"configPath"`
	Platform   string             `json:"platform"`
	Enabled    bool               `json:"enabled"`
	Config     relay.PublicConfig `json:"config"`
	UDP        relay.UDPStatus    `json:"udp"`
	IOS        relay.IOSStatus    `json:"ios"`
	VTS        relay.VTSStatus    `json:"vts"`
	Input      relay.InputStatus  `json:"input"`
	Logs       []relay.LogEntry   `json:"logs"`
	Firewall   firewall.Status    `json:"firewall"`
}

// App is bound to the Wails frontend. The relay engine below it is unchanged:
// the desktop shell only owns UI methods, config location and firewall status.
type App struct {
	version        string
	configPath     string
	startupWarning string

	bridge *relay.Bridge
	ctx    context.Context

	mu sync.RWMutex
	fw firewall.Status

	fwOp sync.Mutex // serialises status checks and UAC elevation attempts
}

func newApp(cfg relay.Config, configPath, startupWarning, version string) *App {
	a := &App{
		version:        version,
		configPath:     configPath,
		startupWarning: startupWarning,
		fw:             firewall.InitialStatus(),
	}
	a.bridge = relay.NewBridge(cfg, a.persistConfig)
	return a
}

func (a *App) persistConfig() {
	if a.bridge == nil {
		return
	}
	if err := relay.SaveConfig(a.configPath, a.bridge.Config()); err != nil {
		a.bridge.LogLine("error", "保存配置失败："+err.Error())
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if a.startupWarning != "" {
		a.bridge.LogLine("warn", a.startupWarning)
	}
	a.bridge.Start()
	go a.refreshFirewall()
}

func (a *App) shutdown(_ context.Context) {
	a.bridge.Close()
	if err := relay.SaveConfig(a.configPath, a.bridge.Config()); err != nil {
		a.bridge.LogLine("error", "退出时保存配置失败："+err.Error())
	}
}

// GetState is polled by the frontend roughly four times per second.
func (a *App) GetState() UIState {
	return a.buildState()
}

func (a *App) buildState() UIState {
	s := a.bridge.Snapshot()
	a.mu.RLock()
	fw := a.fw
	a.mu.RUnlock()
	logs := s.Logs
	if logs == nil {
		logs = []relay.LogEntry{}
	}
	return UIState{
		Version:    a.version,
		ConfigPath: a.configPath,
		Platform:   runtime.GOOS,
		Enabled:    s.Enabled,
		Config:     s.Config,
		UDP:        s.UDP,
		IOS:        s.IOS,
		VTS:        s.VTS,
		Input:      s.Input,
		Logs:       logs,
		Firewall:   fw,
	}
}

// SaveConfig validates and applies the config page. A running bridge restarts
// its UDP/WebSocket loops, while the saved VTS token is preserved.
func (a *App) SaveConfig(input ConfigInput) (UIState, error) {
	cfg := a.bridge.Config()
	wasConfigured := strings.TrimSpace(cfg.IOSIP) != ""
	cfg.IOSIP = input.IOSIP
	vtsIP := strings.TrimSpace(input.VTSIP)
	if net.ParseIP(vtsIP) == nil {
		return UIState{}, fmt.Errorf("PC VTube Studio 地址必须是有效的 IP 地址（例如 127.0.0.1）")
	}
	// The UI intentionally hides both non-IP fields: the VTS plugin API is
	// local plain WebSocket on fixed port 8001. Advanced users can still edit
	// vtsURL directly in config.json if their setup really needs it.
	cfg.VTSURL = "ws://" + net.JoinHostPort(vtsIP, "8001")
	cfg.Smoothing = input.Smoothing
	cfg.SendRate = input.SendRate
	cfg.RequestIntervalMS = input.RequestIntervalMS
	cfg.RequestDuration = input.RequestDuration
	if err := a.bridge.UpdateConfig(cfg); err != nil {
		return UIState{}, err
	}
	// The first saved setup with a real iPhone address starts forwarding right
	// away. Later saves preserve the current pause/running choice, and a clean
	// first launch (Enabled=false in DefaultConfig) never auto-starts.
	if !wasConfigured && strings.TrimSpace(input.IOSIP) != "" && !a.bridge.Enabled() {
		if err := a.bridge.SetEnabled(true); err != nil {
			return a.buildState(), err
		}
		a.bridge.LogLine("info", "首次配置完成，转发已自动开始")
	}
	a.bridge.LogLine("info", "设置已保存并应用")
	return a.buildState(), nil
}

func (a *App) SetEnabled(enabled bool) (UIState, error) {
	if err := a.bridge.SetEnabled(enabled); err != nil {
		return a.buildState(), err
	}
	return a.buildState(), nil
}

// SetTheme changes and persists the appearance preference immediately. Unlike
// SaveConfig it does not restart the relay loops.
func (a *App) SetTheme(theme string) (UIState, error) {
	if err := a.bridge.SetTheme(theme); err != nil {
		return a.buildState(), err
	}
	return a.buildState(), nil
}

func (a *App) ResetAuth() UIState {
	a.bridge.ResetAuth()
	return a.buildState()
}

func (a *App) ClearLogs() UIState {
	a.bridge.ClearLogs()
	return a.buildState()
}

// ResetAll restores the first-run state: empty iPhone address, default
// network settings, default theme, no auth token and forwarding paused. The
// OS firewall rule is external state and is intentionally left alone.
func (a *App) ResetAll() (UIState, error) {
	if err := a.bridge.SetEnabled(false); err != nil {
		return a.buildState(), err
	}
	if err := a.bridge.UpdateConfig(relay.DefaultConfig()); err != nil {
		return a.buildState(), err
	}
	a.bridge.ClearLogs()
	a.bridge.LogLine("info", "已恢复出厂设置，所有配置和授权已清除")
	return a.buildState(), nil
}

// CheckFirewall forces a fresh (locale-independent) status read. The cached
// state is returned by GetState, so the four-per-second polling never spawns a
// PowerShell process.
func (a *App) CheckFirewall() UIState {
	a.refreshFirewall()
	return a.buildState()
}

func (a *App) refreshFirewall() firewall.Status {
	a.fwOp.Lock()
	next := firewall.Check()
	a.mu.Lock()
	prev := a.fw
	a.fw = next
	a.mu.Unlock()
	a.fwOp.Unlock()
	a.logFirewallTransition(prev, next)
	return next
}

// AllowFirewall opens a UAC prompt and lets an elevated helper instance add a
// program-scoped inbound UDP rule for VTubeStudioBridge.exe. It blocks until the user
// finishes (or cancels) the prompt and the helper exits.
func (a *App) AllowFirewall() (UIState, error) {
	a.fwOp.Lock()
	allowErr := firewall.Allow()
	if allowErr != nil {
		a.fwOp.Unlock()
		if errors.Is(allowErr, firewall.ErrElevationCancelled) {
			a.bridge.LogLine("info", "已取消管理员授权，防火墙规则未修改")
		} else {
			a.bridge.LogLine("error", "防火墙放行失败："+allowErr.Error())
		}
		return a.buildState(), allowErr
	}

	next := firewall.Check()
	a.mu.Lock()
	prev := a.fw
	a.fw = next
	a.mu.Unlock()
	a.fwOp.Unlock()
	a.logFirewallTransition(prev, next)

	if next.State != "allowed" {
		err := fmt.Errorf("规则已提交，但暂未检测到防火墙规则；请稍后重试或在 Windows 防火墙中确认")
		a.bridge.LogLine("warn", err.Error())
		return a.buildState(), err
	}
	return a.buildState(), nil
}

func (a *App) logFirewallTransition(prev, next firewall.Status) {
	if prev.State == next.State {
		return
	}
	switch next.State {
	case "allowed":
		a.bridge.LogLine("info", "Windows 防火墙已放行 VTubeStudioBridge.exe 的 UDP 入站")
	case "missing":
		a.bridge.LogLine("warn", "Windows 防火墙尚未放行，iPhone 回包可能被拦截；可在配置页点击「允许通过防火墙」")
	case "unknown":
		if next.Message != "" {
			a.bridge.LogLine("warn", next.Message)
		}
	}
}
