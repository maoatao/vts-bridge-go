package relay

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
)

// udpReadLoop receives raw iPhone tracking datagrams. The configured iPhone IP
// is used for outgoing requests, not as a hard source filter: DHCP changes and
// local simulators then keep working, and the monitor shows the actual sender.
func (b *Bridge) udpReadLoop(ctx context.Context, conn *net.UDPConn) {
	defer b.runWG.Done()
	buf := make([]byte, 65535)
	for {
		n, addr, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			msg := fmt.Sprintf("读取 UDP 数据失败：%v", err)
			b.mu.Lock()
			if b.udpConn == conn {
				b.udp.Listening = false
				b.udp.Error = msg
			}
			b.mu.Unlock()
			b.addLog("error", msg)
			return
		}
		raw, err := ParseTrackingPacket(buf[:n])
		if err != nil {
			b.invalidCount.Add(1)
			continue
		}
		b.ingest(raw, "iphone", addr.String(), b.now())
	}
}

// requestLoop sends the official iOSTrackingDataRequest keep-alive. The iPhone
// answers by sending every frame to the source IP on the listed ports.
func (b *Bridge) requestLoop(ctx context.Context, conn *net.UDPConn) {
	defer b.runWG.Done()
	cfg := b.Config()
	if cfg.IOSIP == "" {
		return
	}
	target := &net.UDPAddr{IP: net.ParseIP(cfg.IOSIP), Port: cfg.IOSPort}
	payload, err := json.Marshal(BuildIOSRequest(cfg))
	if err != nil {
		b.addLog("error", fmt.Sprintf("生成 iPhone 请求包失败：%v", err))
		return
	}
	interval := time.Duration(cfg.RequestIntervalMS) * time.Millisecond
	first := true
	for {
		if ctx.Err() != nil {
			return
		}
		_ = conn.SetWriteDeadline(b.now().Add(2 * time.Second))
		_, err := conn.WriteToUDP(payload, target)
		now := b.now()
		if err != nil {
			msg := fmt.Sprintf("向 iPhone 发送请求失败：%v", err)
			b.mu.Lock()
			b.ios.Error = msg
			b.ios.LastRequestAt = 0
			b.mu.Unlock()
			b.addLog("warn", msg)
		} else {
			b.mu.Lock()
			b.ios.Error = ""
			b.ios.LastRequestAt = now.UnixMilli()
			b.mu.Unlock()
			if first {
				first = false
				b.addLog("info", fmt.Sprintf("已开始向 iPhone %s 请求面捕数据（每 %d ms，持续 %.1f 秒）",
					net.JoinHostPort(cfg.IOSIP, fmt.Sprintf("%d", cfg.IOSPort)),
					cfg.RequestIntervalMS, cfg.RequestDuration))
			}
		}

		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return
		case <-timer.C:
		}
	}
}

// statsLoop turns the monotonic packet counters into per-second rates and
// samples history at 5 Hz. History only advances while fresh input is arriving,
// so the chart naturally shows a gap when the stream stops.
func (b *Bridge) statsLoop(ctx context.Context) {
	defer b.runWG.Done()
	lastRX, lastTX := b.rxCount.Load(), b.txCount.Load()
	lastAt := b.now()
	var lastHistorySeq uint64
	ticker := time.NewTicker(historyEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			rx, tx := b.rxCount.Load(), b.txCount.Load()
			dt := now.Sub(lastAt).Seconds()
			if dt <= 0 {
				dt = historyEvery.Seconds()
			}
			var rxRate, txRate float64
			if rx >= lastRX {
				rxRate = float64(rx-lastRX) / dt
			}
			if tx >= lastTX {
				txRate = float64(tx-lastTX) / dt
			}
			lastRX, lastTX, lastAt = rx, tx, now

			frame := b.latestFrame()
			b.mu.Lock()
			b.rxRate = rxRate
			b.txRate = txRate
			receiving := b.enabled && b.udp.Listening && b.lastPacketAt > 0 &&
				now.UnixMilli()-b.lastPacketAt < receivingWindow.Milliseconds()
			if receiving && frame.Seq > 0 && frame.Seq != lastHistorySeq && frame.FaceFound {
				values := paramValues(frame)
				point := HistoryPoint{
					T:            now.UnixMilli(),
					MouthOpen:    values["MouthOpen"],
					MouthSmile:   values["MouthSmile"],
					Yaw:          values["FaceAngleX"],
					Pitch:        values["FaceAngleY"],
					Roll:         values["FaceAngleZ"],
					EyeOpenLeft:  values["EyeOpenLeft"],
					EyeOpenRight: values["EyeOpenRight"],
				}
				b.history = append(b.history, point)
				if len(b.history) > historyLength {
					b.history = append([]HistoryPoint(nil), b.history[len(b.history)-historyLength:]...)
				}
				lastHistorySeq = frame.Seq
			}
			b.mu.Unlock()
		}
	}
}
