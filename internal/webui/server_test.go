package webui

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitee.com/maoatao/vts-bridge-go/internal/relay"
)

func pausedBridge(t *testing.T, mutate func(*relay.Config)) *relay.Bridge {
	t.Helper()
	cfg := relay.DefaultConfig()
	cfg.Enabled = false
	if mutate != nil {
		mutate(&cfg)
	}
	b := relay.NewBridge(cfg, nil)
	t.Cleanup(b.Close)
	return b
}

func doJSON(t *testing.T, client *http.Client, method, url, body, contentType, origin string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, data
}

func TestDashboardAssetsAndState(t *testing.T) {
	b := pausedBridge(t, func(c *relay.Config) { c.AuthToken = "very-secret-token" })
	server, err := New(b, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts := httptest.NewServer(server)
	defer ts.Close()

	resp, body := doJSON(t, ts.Client(), http.MethodGet, ts.URL+"/", "", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / status = %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), "VTS Relay") || !strings.Contains(string(body), "实时面捕") {
		t.Error("index.html does not contain the expected dashboard content")
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("index Content-Type = %q", ct)
	}
	if csp := resp.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
		t.Errorf("CSP = %q", csp)
	}
	if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing nosniff header")
	}

	for _, path := range []string{"/style.css", "/app.js", "/favicon.svg"} {
		resp, body := doJSON(t, ts.Client(), http.MethodGet, ts.URL+path, "", "", "")
		if resp.StatusCode != http.StatusOK || len(body) < 100 {
			t.Errorf("GET %s status=%d bytes=%d", path, resp.StatusCode, len(body))
		}
	}

	resp, body = doJSON(t, ts.Client(), http.MethodGet, ts.URL+"/api/state", "", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/state status = %d: %s", resp.StatusCode, body)
	}
	if bytes.Contains(body, []byte("very-secret-token")) || bytes.Contains(body, []byte("authToken")) {
		t.Error("/api/state leaked the authentication token")
	}
	var snap relay.Snapshot
	if err := json.Unmarshal(body, &snap); err != nil {
		t.Fatalf("state JSON: %v", err)
	}
	if snap.Enabled || snap.VTS.Status != "disabled" || snap.Config.Enabled {
		t.Errorf("unexpected initial state: %+v", snap)
	}
	if !snap.Config.HasAuthToken {
		t.Error("HasAuthToken = false, want true")
	}
	if snap.Params == nil || snap.History == nil || snap.Logs == nil {
		t.Error("state arrays should be empty arrays, not null")
	}
}

func TestConfigAPI(t *testing.T) {
	b := pausedBridge(t, func(c *relay.Config) { c.AuthToken = "keep-this-token" })
	server, _ := New(b, nil)
	ts := httptest.NewServer(server)
	defer ts.Close()

	body := `{
		"iosIP":"192.168.1.50","iosPort":21412,"listenPort":11125,
		"vtsURL":"ws://127.0.0.1:8002","smoothing":0.6,"sendRate":45,
		"requestIntervalMs":750,"requestDuration":4.5,
		"pluginName":"Relay Test","pluginDeveloper":"Test Dev"
	}`
	resp, data := doJSON(t, ts.Client(), http.MethodPut, ts.URL+"/api/config", body, "application/json", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /api/config status = %d: %s", resp.StatusCode, data)
	}
	if bytes.Contains(data, []byte("keep-this-token")) {
		t.Error("config API response leaked token")
	}
	var out struct {
		State relay.Snapshot `json:"state"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("config response: %v", err)
	}
	cfg := out.State.Config
	if cfg.IOSIP != "192.168.1.50" || cfg.ListenPort != 11125 || cfg.VTSURL != "ws://127.0.0.1:8002" ||
		cfg.Smoothing != 0.6 || cfg.SendRate != 45 || cfg.RequestIntervalMS != 750 || cfg.RequestDuration != 4.5 ||
		cfg.PluginName != "Relay Test" || cfg.PluginDeveloper != "Test Dev" {
		t.Errorf("config not applied: %+v", cfg)
	}
	if !out.State.Config.HasAuthToken {
		t.Error("token was dropped by config update")
	}
	if b.Config().AuthToken != "keep-this-token" {
		t.Error("bridge token changed by config update")
	}

	// Invalid values are rejected and leave the current config untouched.
	bad := strings.Replace(body, `"listenPort":11125`, `"listenPort":99999`, 1)
	resp, data = doJSON(t, ts.Client(), http.MethodPut, ts.URL+"/api/config", bad, "application/json", "")
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(data), "本机监听端口") {
		t.Errorf("invalid config: status=%d body=%s", resp.StatusCode, data)
	}
	if b.Config().ListenPort != 11125 {
		t.Error("invalid config changed the bridge")
	}

	// Unknown fields are rejected, not silently ignored.
	bad = strings.Replace(body, `"sendRate":45`, `"sendRate":45,"authToken":"injected"`, 1)
	resp, data = doJSON(t, ts.Client(), http.MethodPut, ts.URL+"/api/config", bad, "application/json", "")
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(data), "unknown field") {
		t.Errorf("unknown config field: status=%d body=%s", resp.StatusCode, data)
	}
	if b.Config().AuthToken != "keep-this-token" {
		t.Error("unknown field changed the token")
	}

	// Wrong content type is refused before decoding.
	resp, _ = doJSON(t, ts.Client(), http.MethodPut, ts.URL+"/api/config", body, "text/plain", "")
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain config PUT status = %d, want 415", resp.StatusCode)
	}
}

func TestControlSimulateResetAndQuitAPI(t *testing.T) {
	b := pausedBridge(t, func(c *relay.Config) { c.AuthToken = "remove-me" })
	quitCalled := make(chan struct{}, 1)
	server, _ := New(b, func() { quitCalled <- struct{}{} })
	ts := httptest.NewServer(server)
	defer ts.Close()

	resp, data := doJSON(t, ts.Client(), http.MethodPost, ts.URL+"/api/control", `{"enabled":false}`, "application/json", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("control false status = %d: %s", resp.StatusCode, data)
	}
	resp, _ = doJSON(t, ts.Client(), http.MethodPost, ts.URL+"/api/control", `{}`, "application/json", "")
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("control without enabled status = %d, want 400", resp.StatusCode)
	}

	// Starting the simulator while paused must be a conflict, not a silent start.
	resp, data = doJSON(t, ts.Client(), http.MethodPost, ts.URL+"/api/simulate", `{"enabled":true}`, "application/json", "")
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(data), "暂停") {
		t.Errorf("simulate while paused: status=%d body=%s", resp.StatusCode, data)
	}

	resp, data = doJSON(t, ts.Client(), http.MethodPost, ts.URL+"/api/auth/reset", `{}`, "application/json", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("auth reset status = %d: %s", resp.StatusCode, data)
	}
	if b.Config().AuthToken != "" {
		t.Error("auth reset did not clear the token")
	}

	resp, _ = doJSON(t, ts.Client(), http.MethodPost, ts.URL+"/api/quit", `{}`, "application/json", "")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("quit status = %d, want 200", resp.StatusCode)
	}
	select {
	case <-quitCalled:
	case <-time.After(time.Second):
		t.Error("quit callback was not called")
	}
}

func TestLoopbackAndOriginGuard(t *testing.T) {
	b := pausedBridge(t, nil)
	server, _ := New(b, nil)

	request := func(method, target, host, origin, contentType, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Host = host
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		return rec
	}

	cases := []struct {
		name       string
		host       string
		wantStatus int
	}{
		{"ipv4", "127.0.0.1:8787", http.StatusOK},
		{"localhost", "localhost:8787", http.StatusOK},
		{"ipv6", "[::1]:8787", http.StatusOK},
		{"dns rebinding", "evil.example:8787", http.StatusForbidden},
		{"lan host", "192.168.1.20:8787", http.StatusForbidden},
	}
	for _, tc := range cases {
		rec := request(http.MethodGet, "/api/state", tc.host, "", "", "")
		if rec.Code != tc.wantStatus {
			t.Errorf("%s Host=%q status=%d, want %d", tc.name, tc.host, rec.Code, tc.wantStatus)
		}
	}

	// Cross-origin browser POST is refused even though Host is loopback.
	rec := request(http.MethodPost, "/api/control", "127.0.0.1:8787", "http://evil.example", "application/json", `{"enabled":false}`)
	if rec.Code != http.StatusForbidden {
		t.Errorf("cross-origin POST status=%d, want 403", rec.Code)
	}
	rec = request(http.MethodPost, "/api/control", "127.0.0.1:8787", "http://127.0.0.1:9999", "application/json", `{"enabled":false}`)
	if rec.Code != http.StatusForbidden {
		t.Errorf("different localhost port Origin status=%d, want 403", rec.Code)
	}
	rec = request(http.MethodPost, "/api/control", "127.0.0.1:8787", "http://127.0.0.1:8787", "application/json", `{"enabled":false}`)
	if rec.Code != http.StatusOK {
		t.Errorf("same-origin POST status=%d, want 200: %s", rec.Code, rec.Body.String())
	}
	rec = request(http.MethodPost, "/api/control", "127.0.0.1:8787", "", "text/plain", `{"enabled":false}`)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain POST status=%d, want 415", rec.Code)
	}
	rec = request(http.MethodPost, "/api/control", "127.0.0.1:8787", "", "application/json", `{"enabled":false,"extra":1}`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("unknown body field status=%d, want 400", rec.Code)
	}
}
