package webui

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"gitee.com/maoatao/vts-bridge-go/internal/relay"
)

//go:embed web
var embedded embed.FS

const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// Server serves the embedded dashboard and the local JSON API. It is designed
// for loopback only: both the Host header and write-request Origin are checked
// so a random website cannot reconfigure the relay through the user's browser.
type Server struct {
	bridge *relay.Bridge
	onQuit func()

	index   []byte
	css     []byte
	js      []byte
	favicon []byte
}

func New(bridge *relay.Bridge, onQuit func()) (*Server, error) {
	s := &Server{bridge: bridge, onQuit: onQuit}
	var err error
	if s.index, err = fs.ReadFile(embedded, "web/index.html"); err != nil {
		return nil, err
	}
	if s.css, err = fs.ReadFile(embedded, "web/style.css"); err != nil {
		return nil, err
	}
	if s.js, err = fs.ReadFile(embedded, "web/app.js"); err != nil {
		return nil, err
	}
	if s.favicon, err = fs.ReadFile(embedded, "web/favicon.svg"); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", contentSecurityPolicy)

	if !isLoopbackHost(r.Host) {
		http.Error(w, "only loopback hosts are allowed", http.StatusForbidden)
		return
	}

	switch r.URL.Path {
	case "/":
		if !methodAllowed(w, r, http.MethodGet, http.MethodHead) {
			return
		}
		serveAsset(w, r, "text/html; charset=utf-8", s.index)
	case "/style.css":
		if !methodAllowed(w, r, http.MethodGet, http.MethodHead) {
			return
		}
		serveAsset(w, r, "text/css; charset=utf-8", s.css)
	case "/app.js":
		if !methodAllowed(w, r, http.MethodGet, http.MethodHead) {
			return
		}
		serveAsset(w, r, "application/javascript; charset=utf-8", s.js)
	case "/favicon.svg":
		if !methodAllowed(w, r, http.MethodGet, http.MethodHead) {
			return
		}
		serveAsset(w, r, "image/svg+xml", s.favicon)
	case "/api/state":
		if !methodAllowed(w, r, http.MethodGet) {
			return
		}
		writeJSON(w, http.StatusOK, s.bridge.Snapshot())
	case "/api/config":
		if !methodAllowed(w, r, http.MethodPut) {
			return
		}
		if !sameOriginWrite(w, r) {
			return
		}
		s.handleConfig(w, r)
	case "/api/control":
		if !methodAllowed(w, r, http.MethodPost) {
			return
		}
		if !sameOriginWrite(w, r) {
			return
		}
		s.handleControl(w, r)
	case "/api/simulate":
		if !methodAllowed(w, r, http.MethodPost) {
			return
		}
		if !sameOriginWrite(w, r) {
			return
		}
		s.handleSimulate(w, r)
	case "/api/auth/reset":
		if !methodAllowed(w, r, http.MethodPost) {
			return
		}
		if !sameOriginWrite(w, r) {
			return
		}
		s.bridge.ResetAuth()
		writeJSON(w, http.StatusOK, map[string]any{"state": s.bridge.Snapshot()})
	case "/api/quit":
		if !methodAllowed(w, r, http.MethodPost) {
			return
		}
		if !sameOriginWrite(w, r) {
			return
		}
		if s.onQuit == nil {
			writeError(w, http.StatusServiceUnavailable, "当前运行方式不支持从网页退出")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		go s.onQuit()
	default:
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeError(w, http.StatusNotFound, "未知的 API 路径")
			return
		}
		http.NotFound(w, r)
	}
}

type configPayload struct {
	IOSIP             string  `json:"iosIP"`
	IOSPort           int     `json:"iosPort"`
	ListenPort        int     `json:"listenPort"`
	VTSURL            string  `json:"vtsURL"`
	Smoothing         float64 `json:"smoothing"`
	SendRate          int     `json:"sendRate"`
	RequestIntervalMS int     `json:"requestIntervalMs"`
	RequestDuration   float64 `json:"requestDuration"`
	PluginName        string  `json:"pluginName"`
	PluginDeveloper   string  `json:"pluginDeveloper"`
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	var payload configPayload
	if err := decodeStrictJSON(w, r, &payload, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg := s.bridge.Config() // keeps the current token and Enabled
	cfg.IOSIP = payload.IOSIP
	cfg.IOSPort = payload.IOSPort
	cfg.ListenPort = payload.ListenPort
	cfg.VTSURL = payload.VTSURL
	cfg.Smoothing = payload.Smoothing
	cfg.SendRate = payload.SendRate
	cfg.RequestIntervalMS = payload.RequestIntervalMS
	cfg.RequestDuration = payload.RequestDuration
	cfg.PluginName = payload.PluginName
	cfg.PluginDeveloper = payload.PluginDeveloper
	if err := s.bridge.UpdateConfig(cfg); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": s.bridge.Snapshot()})
}

type togglePayload struct {
	Enabled *bool `json:"enabled"`
}

func (s *Server) handleControl(w http.ResponseWriter, r *http.Request) {
	var payload togglePayload
	if err := decodeStrictJSON(w, r, &payload, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if payload.Enabled == nil {
		writeError(w, http.StatusBadRequest, "缺少 enabled 字段")
		return
	}
	s.bridge.SetEnabled(*payload.Enabled)
	writeJSON(w, http.StatusOK, map[string]any{"state": s.bridge.Snapshot()})
}

func (s *Server) handleSimulate(w http.ResponseWriter, r *http.Request) {
	var payload togglePayload
	if err := decodeStrictJSON(w, r, &payload, false); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if payload.Enabled == nil {
		writeError(w, http.StatusBadRequest, "缺少 enabled 字段")
		return
	}
	if err := s.bridge.SetSimulate(*payload.Enabled); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, relay.ErrPaused) || errors.Is(err, relay.ErrNoUDP) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"state": s.bridge.Snapshot()})
}

// sameOriginWrite rejects browser cross-site writes while still allowing
// command-line clients (which send no Origin).
func sameOriginWrite(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !strings.EqualFold(u.Host, r.Host) {
			writeError(w, http.StatusForbidden, "已拒绝跨站写入请求")
			return false
		}
	} else if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
		writeError(w, http.StatusForbidden, "已拒绝跨站写入请求")
		return false
	}
	ct := r.Header.Get("Content-Type")
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	if !strings.EqualFold(strings.TrimSpace(ct), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "请求的 Content-Type 必须是 application/json")
		return false
	}
	return true
}

func methodAllowed(w http.ResponseWriter, r *http.Request, methods ...string) bool {
	for _, m := range methods {
		if r.Method == m {
			return true
		}
	}
	w.Header().Set("Allow", strings.Join(methods, ", "))
	writeError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
	return false
}

func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	} else if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func serveAsset(w http.ResponseWriter, r *http.Request, contentType string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, dst any, allowEmpty bool) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if errors.Is(err, io.EOF) {
		if allowEmpty {
			return nil
		}
		return errors.New("请求体不能为空")
	}
	if err != nil {
		return errors.New("请求 JSON 无效：" + err.Error())
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("请求 JSON 后存在多余内容")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
