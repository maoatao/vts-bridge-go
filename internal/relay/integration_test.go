package relay

import (
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type injectRecord struct {
	FaceFound       bool
	Mode            string
	ParameterValues []ParamValue
}

type fakeVTS struct {
	server        *httptest.Server
	token         string
	mu            sync.Mutex
	tokenRequests int
	authRequests  int
	injects       chan injectRecord
}

func newFakeVTS(t *testing.T) *fakeVTS {
	t.Helper()
	f := &fakeVTS{
		token:   "mock-token-for-integration-test",
		injects: make(chan injectRecord, 256),
	}
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			var req struct {
				APIName     string          `json:"apiName"`
				APIVersion  string          `json:"apiVersion"`
				RequestID   string          `json:"requestID"`
				MessageType string          `json:"messageType"`
				Data        json.RawMessage `json:"data"`
			}
			if err := conn.ReadJSON(&req); err != nil {
				return
			}
			respType := ""
			var data any = map[string]any{}
			switch req.MessageType {
			case "AuthenticationTokenRequest":
				f.mu.Lock()
				f.tokenRequests++
				f.mu.Unlock()
				respType = "AuthenticationTokenResponse"
				data = map[string]any{"authenticationToken": f.token}
			case "AuthenticationRequest":
				var d struct {
					AuthenticationToken string `json:"authenticationToken"`
				}
				_ = json.Unmarshal(req.Data, &d)
				f.mu.Lock()
				f.authRequests++
				f.mu.Unlock()
				respType = "AuthenticationResponse"
				data = map[string]any{
					"authenticated": d.AuthenticationToken == f.token,
					"reason":        "mock token check",
				}
			case "APIStateRequest":
				respType = "APIStateResponse"
				data = map[string]any{
					"active":                      true,
					"vTubeStudioVersion":          "mock-vts-1.0.0",
					"currentSessionAuthenticated": true,
				}
			case "InjectParameterDataRequest":
				var d injectRecord
				_ = json.Unmarshal(req.Data, &d)
				select {
				case f.injects <- d:
				default:
				}
				respType = "InjectParameterDataResponse"
			default:
				respType = "APIError"
				data = map[string]any{"errorID": 7, "message": "unknown message type in mock"}
			}
			if err := conn.WriteJSON(map[string]any{
				"apiName":     "VTubeStudioPublicAPI",
				"apiVersion":  "1.0",
				"timestamp":   time.Now().UnixMilli(),
				"requestID":   req.RequestID,
				"messageType": respType,
				"data":        data,
			}); err != nil {
				return
			}
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeVTS) wsURL() string {
	return "ws" + strings.TrimPrefix(f.server.URL, "http")
}

type phoneDatagram struct {
	req  IOSRequest
	from *net.UDPAddr
}

func startFakePhone(t *testing.T) (*net.UDPConn, chan phoneDatagram) {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("fake phone listen: %v", err)
	}
	ch := make(chan phoneDatagram, 64)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			var req IOSRequest
			if err := json.Unmarshal(buf[:n], &req); err != nil || req.MessageType != "iOSTrackingDataRequest" {
				continue
			}
			select {
			case ch <- phoneDatagram{req: req, from: from}:
			default:
			}
		}
	}()
	t.Cleanup(func() { _ = conn.Close() })
	return conn, ch
}

func freeUDPPort(t *testing.T) int {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		t.Fatalf("reserve UDP port: %v", err)
	}
	port := conn.LocalAddr().(*net.UDPAddr).Port
	_ = conn.Close()
	return port
}

func waitFor(t *testing.T, timeout time.Duration, description string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", description)
}

func waitInject(t *testing.T, ch <-chan injectRecord, description string) injectRecord {
	t.Helper()
	select {
	case rec := <-ch:
		return rec
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for VTS inject (%s)", description)
		return injectRecord{}
	}
}

func paramsByID(values []ParamValue) map[string]float64 {
	m := make(map[string]float64, len(values))
	for _, p := range values {
		m[p.ID] = p.Value
	}
	return m
}

func TestBridgeEndToEndWithFakePhoneAndFakeVTS(t *testing.T) {
	fakeVTS := newFakeVTS(t)
	phoneConn, phoneCh := startFakePhone(t)
	phonePort := phoneConn.LocalAddr().(*net.UDPAddr).Port
	relayPort := freeUDPPort(t)

	cfg := DefaultConfig()
	cfg.IOSIP = "127.0.0.1"
	cfg.IOSPort = phonePort
	cfg.ListenPort = relayPort
	cfg.VTSURL = fakeVTS.wsURL()
	cfg.Smoothing = 0
	cfg.SendRate = 120
	cfg.RequestIntervalMS = 250
	cfg.RequestDuration = 2
	cfg.Enabled = true
	if err := cfg.Validate(); err != nil {
		t.Fatalf("test config invalid: %v", err)
	}

	var configSaves atomic.Int64
	b := NewBridge(cfg, func() { configSaves.Add(1) })
	b.Start()
	defer b.Close()

	waitFor(t, 3*time.Second, "UDP listener and VTS connection", func() bool {
		s := b.Snapshot()
		return s.UDP.Listening && s.VTS.Status == "connected"
	})

	var firstPhone phoneDatagram
	select {
	case firstPhone = <-phoneCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the iOSTrackingDataRequest")
	}
	if firstPhone.req.SentBy != "GoRelay" || firstPhone.req.Time != 2 || len(firstPhone.req.Ports) != 1 || firstPhone.req.Ports[0] != relayPort {
		t.Fatalf("unexpected iPhone request: %+v", firstPhone.req)
	}

	raw := RawTracking{
		Timestamp: time.Now().UnixMilli(),
		Hotkey:    -1,
		FaceFound: true,
		Rotation:  Vec3{X: 15, Y: -12, Z: -8},
		Position:  Vec3{X: -1.5, Y: 0.5, Z: 0.25},
		EyeLeft:   Vec3{X: -9, Y: 11},
		EyeRight:  Vec3{X: 9, Y: -11},
		BlendShapes: shapeList(map[string]float64{
			"jawOpen":         0.5,
			"eyeBlinkLeft":    0.5,
			"eyeBlinkRight":   0,
			"mouthSmileLeft":  0.6,
			"mouthSmileRight": 0.6,
		}),
	}
	payload, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := phoneConn.WriteToUDP(payload, firstPhone.from); err != nil {
		t.Fatalf("send fake tracking from phone: %v", err)
	}

	first := waitInject(t, fakeVTS.injects, "first tracking frame")
	if !first.FaceFound || first.Mode != "set" || len(first.ParameterValues) != 20 {
		t.Fatalf("unexpected first inject: %+v", first)
	}
	firstParams := paramsByID(first.ParameterValues)
	want := map[string]float64{
		"FaceAngleX": 15, "FaceAngleY": 12, "FaceAngleZ": 8,
		"FacePositionX": 1.5, "FacePositionY": 0.5, "FacePositionZ": 0.25,
		"EyeOpenLeft": 0.36, "EyeOpenRight": 1,
		"EyeLeftX": 0.5, "EyeLeftY": 0.5, "EyeRightX": -0.5, "EyeRightY": -0.5,
		"MouthOpen": 0.5, "MouthSmile": 0.6,
	}
	for id, exp := range want {
		if got := firstParams[id]; got != exp {
			t.Errorf("injected %s = %v, want %v", id, got, exp)
		}
	}

	waitFor(t, 2*time.Second, "history sample and connected snapshot", func() bool {
		s := b.Snapshot()
		return len(s.History) > 0 && s.Input.Receiving && s.Input.FaceFound &&
			s.Input.Source == "iphone" && s.Input.RXTotal >= 1 && s.VTS.Status == "connected"
	})

	// A face-lost packet must still be injected, with faceFound=false and
	// neutral values so VTS can play its tracking-lost state.
	raw.FaceFound = false
	raw.BlendShapes = nil
	payload, _ = json.Marshal(raw)
	if _, err := phoneConn.WriteToUDP(payload, firstPhone.from); err != nil {
		t.Fatalf("send face-lost packet: %v", err)
	}
	lost := waitInject(t, fakeVTS.injects, "face-lost frame")
	if lost.FaceFound {
		t.Fatal("face-lost inject has FaceFound=true")
	}
	lostParams := paramsByID(lost.ParameterValues)
	if lostParams["FaceAngleX"] != 0 || lostParams["EyeOpenLeft"] != 1 || lostParams["EyeOpenRight"] != 1 {
		t.Errorf("face-lost frame did not send neutral values: %v", lostParams)
	}

	waitFor(t, 2*time.Second, "face-lost snapshot", func() bool {
		s := b.Snapshot()
		return !s.Input.FaceFound && s.Input.Receiving && s.Input.RXTotal >= 2 && s.Input.TXTotal >= 2 &&
			len(s.Params) == 20 && len(s.History) > 0
	})

	snap := b.Snapshot()
	if snap.Input.Invalid != 0 {
		t.Errorf("invalid packet count = %d, want 0", snap.Input.Invalid)
	}
	if !snap.Config.HasAuthToken || !snap.IOS.Configured || snap.IOS.IP != "127.0.0.1" || snap.IOS.Port != phonePort {
		t.Errorf("unexpected config/IOS status: %+v / %+v", snap.Config, snap.IOS)
	}
	if snap.VTS.Version != "mock-vts-1.0.0" {
		t.Errorf("VTS version = %q, want mock-vts-1.0.0", snap.VTS.Version)
	}
	if snap.IOS.LastRequestAt == 0 {
		t.Error("IOS.LastRequestAt = 0, want a successful keep-alive timestamp")
	}
	stateJSON, _ := json.Marshal(snap)
	if bytes.Contains(stateJSON, []byte(fakeVTS.token)) {
		t.Error("Snapshot JSON leaked the authentication token")
	}
	if configSaves.Load() == 0 {
		t.Error("config change callback was never called after obtaining the token")
	}
	fakeVTS.mu.Lock()
	tokenRequests, authRequests := fakeVTS.tokenRequests, fakeVTS.authRequests
	fakeVTS.mu.Unlock()
	if tokenRequests != 1 || authRequests < 1 {
		t.Errorf("token/auth requests = %d/%d, want 1/>=1", tokenRequests, authRequests)
	}

	// Pausing must stop UDP, VTS and the simulator; the simulator must refuse
	// to start while paused.
	b.SetEnabled(false)
	waitFor(t, 2*time.Second, "paused snapshot", func() bool {
		s := b.Snapshot()
		return !s.Enabled && !s.UDP.Listening && !s.Input.Receiving && s.VTS.Status == "disabled" && !s.Simulate
	})
	if err := b.SetSimulate(true); !errors.Is(err, ErrPaused) {
		t.Errorf("SetSimulate(true) while paused = %v, want ErrPaused", err)
	}

	// Resuming must reuse the saved token: no new Allow popup/token request.
	b.SetEnabled(true)
	waitFor(t, 3*time.Second, "resumed VTS connection", func() bool {
		return b.Snapshot().VTS.Status == "connected"
	})
	fakeVTS.mu.Lock()
	tokenRequestsAfterResume := fakeVTS.tokenRequests
	authAfterResume := fakeVTS.authRequests
	fakeVTS.mu.Unlock()
	if tokenRequestsAfterResume != 1 {
		t.Errorf("token requests after resume = %d, want 1 (saved token reused)", tokenRequestsAfterResume)
	}
	if authAfterResume < 2 {
		t.Errorf("auth requests after resume = %d, want >=2", authAfterResume)
	}

	// The built-in simulator must feed the same mapping/injection path without
	// any iPhone packet.
	if err := b.SetSimulate(true); err != nil {
		t.Fatalf("SetSimulate(true): %v", err)
	}
	simFrame := waitInject(t, fakeVTS.injects, "simulator frame")
	if !simFrame.FaceFound || len(simFrame.ParameterValues) != 20 {
		t.Errorf("unexpected simulator inject: %+v", simFrame)
	}
	waitFor(t, 2*time.Second, "simulator snapshot", func() bool {
		s := b.Snapshot()
		return s.Simulate && s.Input.Receiving && s.Input.Source == "simulator" && s.Input.FaceFound
	})
	if err := b.SetSimulate(false); err != nil {
		t.Fatalf("SetSimulate(false): %v", err)
	}
	waitFor(t, time.Second, "simulator off", func() bool { return !b.Snapshot().Simulate })
}

func TestSimulatedTrackingHas52ShapesAndIsFinite(t *testing.T) {
	for _, seconds := range []float64{0, 0.37, 1.2, 3.8, 7.3, 123.45} {
		raw := simulatedTracking(seconds, int64(seconds*1000))
		if !raw.FaceFound {
			t.Errorf("t=%v FaceFound=false, want true", seconds)
		}
		if len(raw.BlendShapes) != 52 {
			t.Errorf("t=%v has %d blendshapes, want 52", seconds, len(raw.BlendShapes))
		}
		for _, bs := range raw.BlendShapes {
			if bs.V < 0 || bs.V > 1 {
				t.Errorf("t=%v blendshape %s=%v outside [0,1]", seconds, bs.K, bs.V)
			}
		}
		params := mapTracking(raw)
		for i, v := range params {
			if v != v { // NaN
				t.Errorf("t=%v parameter %s is NaN", seconds, trackedParameterIDs[i])
			}
		}
	}
}
