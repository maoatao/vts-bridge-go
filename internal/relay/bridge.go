package relay

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	receivingWindow = 1500 * time.Millisecond
	historyEvery    = 200 * time.Millisecond
	historyLength   = 150 // 30 seconds at historyEvery
	maxLogEntries   = 60
)

var (
	ErrPaused = errors.New("转发已暂停，请先开始转发")
	ErrNoUDP  = errors.New("UDP 监听未运行，请先修正监听端口")
)

// UDPStatus describes the local UDP listener that receives iPhone packets.
type UDPStatus struct {
	Listening bool   `json:"listening"`
	Port      int    `json:"port"`
	Error     string `json:"error,omitempty"`
}

// IOSStatus describes the keep-alive request sender aimed at the iPhone.
type IOSStatus struct {
	Configured    bool   `json:"configured"`
	IP            string `json:"ip"`
	Port          int    `json:"port"`
	LastRequestAt int64  `json:"lastRequestAt,omitempty"`
	Error         string `json:"error,omitempty"`
}

// VTSStatus describes the WebSocket plugin-API connection to PC VTube Studio.
// Status is one of: disabled, connecting, authorizing, connected, error.
type VTSStatus struct {
	Status      string `json:"status"`
	Message     string `json:"message,omitempty"`
	Version     string `json:"version,omitempty"`
	ConnectedAt int64  `json:"connectedAt,omitempty"`
}

// InputStatus is the live health of the tracking stream.
type InputStatus struct {
	Receiving    bool    `json:"receiving"`
	FaceFound    bool    `json:"faceFound"`
	Source       string  `json:"source"`
	Sender       string  `json:"sender,omitempty"`
	LastPacketAt int64   `json:"lastPacketAt,omitempty"`
	RXRate       float64 `json:"rxRate"`
	TXRate       float64 `json:"txRate"`
	RXTotal      uint64  `json:"rxTotal"`
	TXTotal      uint64  `json:"txTotal"`
	Invalid      uint64  `json:"invalid"`
	Hotkey       int     `json:"hotkey"`
	RawTimestamp int64   `json:"rawTimestamp,omitempty"`
}

// HistoryPoint is a compact sample for the 30-second monitor charts.
type HistoryPoint struct {
	T            int64   `json:"t"`
	MouthOpen    float64 `json:"mouthOpen"`
	MouthSmile   float64 `json:"mouthSmile"`
	Yaw          float64 `json:"yaw"`
	Pitch        float64 `json:"pitch"`
	Roll         float64 `json:"roll"`
	EyeOpenLeft  float64 `json:"eyeOpenLeft"`
	EyeOpenRight float64 `json:"eyeOpenRight"`
}

// LogEntry is one line in the browser's event list.
type LogEntry struct {
	ID    uint64 `json:"id"`
	At    int64  `json:"at"`
	Level string `json:"level"`
	Text  string `json:"text"`
}

// Snapshot is everything the web dashboard needs for one refresh. It never
// contains the authentication token.
type Snapshot struct {
	Config   PublicConfig   `json:"config"`
	Enabled  bool           `json:"enabled"`
	UDP      UDPStatus      `json:"udp"`
	IOS      IOSStatus      `json:"ios"`
	VTS      VTSStatus      `json:"vts"`
	Input    InputStatus    `json:"input"`
	Simulate bool           `json:"simulate"`
	Params   []ParamValue   `json:"params"`
	History  []HistoryPoint `json:"history"`
	Logs     []LogEntry     `json:"logs"`
}

// Bridge owns the UDP listener, the keep-alive request loop, the simulator and
// the VTS WebSocket loop. Its mutex layout is intentionally simple:
//   - ctrl serialises lifecycle/config changes and waits for goroutines;
//   - mu protects status/config/logs and is never held while waiting;
//   - frameMu protects the latest processed frame and the smoothing state and
//     is never nested inside mu.
type Bridge struct {
	mu       sync.RWMutex
	cfg      Config
	enabled  bool
	udp      UDPStatus
	ios      IOSStatus
	vts      VTSStatus
	simulate bool

	lastPacketAt int64
	faceFound    bool
	source       string
	sender       string
	hotkey       int
	rawTimestamp int64
	rxRate       float64
	txRate       float64
	seenInput    bool
	history      []HistoryPoint
	logs         []LogEntry
	logSeq       uint64
	logDedup     map[string]time.Time
	runID        uint64

	ctrl      sync.Mutex
	runCtx    context.Context
	runCancel context.CancelFunc
	runWG     sync.WaitGroup
	simCancel context.CancelFunc
	simWG     sync.WaitGroup
	udpConn   *net.UDPConn

	frameMu   sync.Mutex
	processor *Processor
	latest    Frame
	latestSeq uint64

	rxCount      atomic.Uint64
	txCount      atomic.Uint64
	invalidCount atomic.Uint64
	reqSeq       atomic.Uint64

	onConfigChange func()
	now            func() time.Time
}

// NewBridge creates a stopped bridge. Call Start after wiring the persistence
// callback to save Config back to disk.
func NewBridge(cfg Config, onConfigChange func()) *Bridge {
	cfg.Normalize()
	b := &Bridge{
		cfg:            cfg,
		enabled:        cfg.Enabled,
		udp:            UDPStatus{Port: cfg.ListenPort},
		ios:            IOSStatus{IP: cfg.IOSIP, Port: cfg.IOSPort},
		vts:            VTSStatus{Status: "disabled"},
		hotkey:         -1,
		history:        make([]HistoryPoint, 0, historyLength),
		logs:           make([]LogEntry, 0, 32),
		logDedup:       make(map[string]time.Time),
		onConfigChange: onConfigChange,
		now:            time.Now,
		processor:      NewProcessor(cfg.Smoothing),
	}
	b.addLog("info", "GoRelay 已启动，服务就绪")
	return b
}

// Config returns a copy of the full config, including the token. It is for the
// persistence layer only; HTTP responses use Snapshot.
func (b *Bridge) Config() Config {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.cfg
}

func (b *Bridge) Enabled() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.enabled
}

// Start starts the bridge if config.enabled is true.
func (b *Bridge) Start() {
	b.ctrl.Lock()
	defer b.ctrl.Unlock()
	b.mu.RLock()
	on := b.enabled
	b.mu.RUnlock()
	if on {
		b.startLocked()
	}
}

// Close stops all loops without changing config.enabled, so the next launch
// returns to the same running/paused state.
func (b *Bridge) Close() {
	b.ctrl.Lock()
	defer b.ctrl.Unlock()
	b.stopLoopsLocked()
	b.mu.Lock()
	b.enabled = false
	b.mu.Unlock()
}

// SetEnabled starts or pauses the bridge and persists the choice.
func (b *Bridge) SetEnabled(on bool) {
	b.ctrl.Lock()
	if on == b.Enabled() {
		b.ctrl.Unlock()
		return
	}
	if on {
		b.mu.Lock()
		b.cfg.Enabled = true
		b.enabled = true
		b.mu.Unlock()
		b.startLocked()
	} else {
		b.stopLoopsLocked()
		b.mu.Lock()
		b.enabled = false
		b.cfg.Enabled = false
		b.mu.Unlock()
		b.addLog("info", "转发已暂停")
	}
	b.ctrl.Unlock()
	b.notifyConfigChange()
}

// UpdateConfig validates cfg and applies it. If the bridge is running, all
// loops are restarted so a changed listen port or VTS URL takes effect cleanly.
func (b *Bridge) UpdateConfig(cfg Config) error {
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return err
	}
	b.ctrl.Lock()
	b.mu.Lock()
	cfg.Enabled = b.enabled
	b.runID++
	b.cfg = cfg
	running := b.enabled
	b.mu.Unlock()

	if running {
		b.startLocked()
	} else {
		b.mu.Lock()
		b.udp.Port = cfg.ListenPort
		b.ios = IOSStatus{IP: cfg.IOSIP, Port: cfg.IOSPort, Configured: cfg.IOSIP != ""}
		b.mu.Unlock()
		b.addLog("info", "设置已保存")
	}
	b.ctrl.Unlock()
	b.notifyConfigChange()
	return nil
}

// SetSimulate toggles the built-in 60 Hz demo source. It never contacts an
// iPhone; it feeds the exact same mapping and smoothing path as UDP packets.
func (b *Bridge) SetSimulate(on bool) error {
	b.ctrl.Lock()
	defer b.ctrl.Unlock()

	b.mu.RLock()
	currentlyOn := b.simulate
	enabled := b.enabled
	runCtx := b.runCtx
	b.mu.RUnlock()
	if currentlyOn == on {
		return nil
	}
	if !on {
		b.cancelSimLocked()
		b.addLog("info", "已停止内置模拟输入")
		return nil
	}
	if !enabled || runCtx == nil {
		if !enabled {
			return ErrPaused
		}
		return ErrNoUDP
	}

	ctx, cancel := context.WithCancel(runCtx)
	b.mu.Lock()
	b.simCancel = cancel
	b.simulate = true
	b.mu.Unlock()
	b.simWG.Add(1)
	go b.simLoop(ctx)
	b.addLog("info", "已开启内置模拟输入（60 帧/秒，仅用于本机验证）")
	return nil
}

// ResetAuth forgets the saved plugin token. A currently running bridge restarts
// immediately, so VTube Studio shows its Allow popup again.
func (b *Bridge) ResetAuth() {
	b.ctrl.Lock()
	b.mu.Lock()
	b.cfg.AuthToken = ""
	b.runID++
	running := b.enabled
	b.mu.Unlock()
	if running {
		b.startLocked()
		b.addLog("info", "已清除 VTS 授权令牌，正在重新请求授权")
	} else {
		b.addLog("info", "已清除 VTS 授权令牌，下次开始转发时会重新询问")
	}
	b.ctrl.Unlock()
	b.notifyConfigChange()
}

func (b *Bridge) notifyConfigChange() {
	if fn := b.onConfigChange; fn != nil {
		fn()
	}
}

// startLocked must be called with b.ctrl held.
func (b *Bridge) startLocked() {
	b.stopLoopsLocked()
	cfg := b.Config()

	b.mu.Lock()
	b.enabled = true
	b.cfg.Enabled = true
	b.runID++
	runID := b.runID
	b.udp = UDPStatus{Port: cfg.ListenPort}
	b.ios = IOSStatus{IP: cfg.IOSIP, Port: cfg.IOSPort, Configured: cfg.IOSIP != ""}
	b.vts = VTSStatus{Status: "connecting", Message: "正在连接 PC VTube Studio…"}
	b.simulate = false
	b.lastPacketAt = 0
	b.faceFound = false
	b.source = ""
	b.sender = ""
	b.hotkey = -1
	b.rawTimestamp = 0
	b.rxRate = 0
	b.txRate = 0
	b.history = make([]HistoryPoint, 0, historyLength)
	b.seenInput = false
	b.mu.Unlock()

	b.frameMu.Lock()
	b.processor = NewProcessor(cfg.Smoothing)
	b.latest = Frame{}
	b.latestSeq = 0
	b.frameMu.Unlock()
	b.rxCount.Store(0)
	b.txCount.Store(0)
	b.invalidCount.Store(0)

	conn, err := listenUDP(cfg.IOSIP, cfg.ListenPort)
	if err != nil {
		detail := listenErrorMessage(cfg.ListenPort, err)
		b.mu.Lock()
		b.udp.Error = detail
		b.vts = VTSStatus{Status: "error", Message: "UDP 监听失败，修正端口后重新保存"}
		b.runID++
		b.mu.Unlock()
		b.addLog("error", "UDP 监听失败："+detail)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	b.mu.Lock()
	b.udpConn = conn
	b.udp = UDPStatus{Listening: true, Port: cfg.ListenPort}
	b.runCtx = ctx
	b.runCancel = cancel
	b.mu.Unlock()

	b.runWG.Add(4)
	go b.udpReadLoop(ctx, conn)
	go b.requestLoop(ctx, conn)
	go b.statsLoop(ctx)
	go b.vtsLoop(ctx, cfg, runID)

	if cfg.IOSIP == "" {
		b.addLog("info", fmt.Sprintf("UDP 已监听 :%d；尚未设置 iPhone 地址，暂不请求数据", cfg.ListenPort))
	} else {
		b.addLog("info", fmt.Sprintf("转发已开启：UDP :%d → PC VTS（%s）", cfg.ListenPort, cfg.VTSURL))
	}
}

// stopLoopsLocked cancels and waits for every goroutine. It must be called
// with b.ctrl held and never with b.mu held.
func (b *Bridge) stopLoopsLocked() {
	b.mu.Lock()
	b.runID++
	b.mu.Unlock()

	b.cancelSimLocked()

	b.mu.Lock()
	cancel := b.runCancel
	conn := b.udpConn
	b.runCancel = nil
	b.runCtx = nil
	b.udpConn = nil
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if conn != nil {
		_ = conn.Close()
	}
	b.runWG.Wait()
	b.simWG.Wait()

	b.mu.Lock()
	b.udp = UDPStatus{Port: b.cfg.ListenPort}
	b.ios = IOSStatus{IP: b.cfg.IOSIP, Port: b.cfg.IOSPort, Configured: b.cfg.IOSIP != ""}
	b.vts = VTSStatus{Status: "disabled"}
	b.simulate = false
	b.lastPacketAt = 0
	b.faceFound = false
	b.source = ""
	b.sender = ""
	b.hotkey = -1
	b.rawTimestamp = 0
	b.rxRate = 0
	b.txRate = 0
	b.seenInput = false
	b.history = make([]HistoryPoint, 0, historyLength)
	b.mu.Unlock()
	b.frameMu.Lock()
	b.latest = Frame{}
	b.latestSeq = 0
	b.frameMu.Unlock()
	b.rxCount.Store(0)
	b.txCount.Store(0)
	b.invalidCount.Store(0)
}

// cancelSimLocked must be called with b.ctrl held.
func (b *Bridge) cancelSimLocked() {
	b.mu.Lock()
	cancel := b.simCancel
	b.simCancel = nil
	b.simulate = false
	b.mu.Unlock()
	if cancel != nil {
		cancel()
		b.simWG.Wait()
	}
}

// addLog appends an event, collapsing the same message repeated within five
// seconds. Never call it while holding b.mu.
func (b *Bridge) addLog(level, text string) {
	now := b.now()
	key := level + "\x00" + text
	b.mu.Lock()
	if last, ok := b.logDedup[key]; ok && now.Sub(last) < 5*time.Second {
		b.mu.Unlock()
		return
	}
	b.logDedup[key] = now
	b.logSeq++
	b.logs = append(b.logs, LogEntry{ID: b.logSeq, At: now.UnixMilli(), Level: level, Text: text})
	if len(b.logs) > maxLogEntries {
		b.logs = append([]LogEntry(nil), b.logs[len(b.logs)-maxLogEntries:]...)
	}
	b.mu.Unlock()
}

// LogLine writes one event into the shared event list. It is used by the
// desktop shell for firewall and config-path messages.
func (b *Bridge) LogLine(level, text string) {
	switch level {
	case "info", "warn", "error":
	default:
		level = "info"
	}
	b.addLog(level, text)
}

// ClearLogs empties the event list. The next event continues the monotonic ID
// sequence, which keeps frontend diffing simple.
func (b *Bridge) ClearLogs() {
	b.mu.Lock()
	b.logs = make([]LogEntry, 0, 32)
	b.logDedup = make(map[string]time.Time)
	b.mu.Unlock()
}

// ingest runs under frameMu for the smooth sample, then publishes the tiny
// status fields under mu. The two locks are never nested.
func (b *Bridge) ingest(raw RawTracking, source, sender string, now time.Time) {
	b.frameMu.Lock()
	frame := b.processor.Process(raw, now)
	b.latestSeq++
	frame.Seq = b.latestSeq
	b.latest = frame
	b.frameMu.Unlock()

	b.rxCount.Add(1)
	b.mu.Lock()
	first := !b.seenInput
	b.seenInput = true
	b.lastPacketAt = now.UnixMilli()
	b.faceFound = frame.FaceFound
	b.source = source
	b.sender = sender
	b.hotkey = raw.Hotkey
	b.rawTimestamp = raw.Timestamp
	b.mu.Unlock()

	if first && source == "iphone" {
		b.addLog("info", "收到来自 iPhone 的第一帧面捕数据")
	}
}

func (b *Bridge) latestFrame() Frame {
	b.frameMu.Lock()
	defer b.frameMu.Unlock()
	return b.latest
}

func (b *Bridge) nextRequestID() string {
	return fmt.Sprintf("gorelay-%d", b.reqSeq.Add(1))
}

// updateToken is called from the VTS loop. runID prevents a token obtained by
// an old session from overwriting a config that was changed in the meantime.
func (b *Bridge) updateToken(runID uint64, token string) {
	b.mu.Lock()
	if runID != b.runID || b.cfg.AuthToken == token {
		b.mu.Unlock()
		return
	}
	b.cfg.AuthToken = token
	b.mu.Unlock()
	b.notifyConfigChange()
}

// Snapshot builds a browser-safe copy of the current state.
func (b *Bridge) Snapshot() Snapshot {
	now := b.now()
	b.mu.RLock()
	s := Snapshot{
		Config:   b.cfg.Public(),
		Enabled:  b.enabled,
		UDP:      b.udp,
		IOS:      b.ios,
		VTS:      b.vts,
		Simulate: b.simulate,
	}
	lastPacketAt := b.lastPacketAt
	faceFound := b.faceFound
	source := b.source
	sender := b.sender
	hotkey := b.hotkey
	rawTS := b.rawTimestamp
	rxRate, txRate := b.rxRate, b.txRate
	s.History = append(make([]HistoryPoint, 0, len(b.history)), b.history...)
	s.Logs = append(make([]LogEntry, 0, len(b.logs)), b.logs...)
	b.mu.RUnlock()

	frame := b.latestFrame()
	s.Params = append(make([]ParamValue, 0, len(frame.Values)), frame.Values...)

	receiving := s.Enabled && s.UDP.Listening && lastPacketAt > 0 &&
		now.UnixMilli()-lastPacketAt < receivingWindow.Milliseconds()
	s.Input = InputStatus{
		Receiving: receiving,
		RXRate:    round1(rxRate),
		TXRate:    round1(txRate),
		RXTotal:   b.rxCount.Load(),
		TXTotal:   b.txCount.Load(),
		Invalid:   b.invalidCount.Load(),
		Hotkey:    -1,
	}
	if !receiving {
		return s
	}
	s.Input.FaceFound = faceFound
	s.Input.Source = source
	s.Input.Sender = sender
	s.Input.LastPacketAt = lastPacketAt
	s.Input.Hotkey = hotkey
	s.Input.RawTimestamp = rawTS
	return s
}

func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

// listenUDP binds the wildcard address in the same address family as the
// configured iPhone. Using udp4 for the normal IPv4 case keeps WriteToUDP
// valid on every Windows 11 installation and avoids v6-only dual-stack
// surprises. With no iPhone configured, IPv4 is the default so a local
// simulator can still send to the listener.
func listenUDP(iosIP string, port int) (*net.UDPConn, error) {
	if ip := net.ParseIP(iosIP); ip != nil && ip.To4() == nil {
		return net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6zero, Port: port})
	}
	return net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: port})
}

func listenErrorMessage(port int, err error) string {
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "address already in use") ||
		strings.Contains(text, "only one usage of each socket address") {
		return fmt.Sprintf("端口 %d 已被占用，请更换本机监听端口并保存", port)
	}
	return fmt.Sprintf("端口 %d 无法监听：%v", port, err)
}
