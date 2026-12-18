// Command sim impersonates an iPhone running VTube Studio's "3rd Party PC
// Clients" UDP listener. It waits for iOSTrackingDataRequest packets from
// VTube Studio Bridge, then sends the same 52-blendshape-style stream to the requested port.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"gitee.com/maoatao/vts-bridge-go/internal/relay"
)

type iosRequest struct {
	MessageType string  `json:"messageType"`
	Time        float64 `json:"time"`
	SentBy      string  `json:"sentBy"`
	Ports       []int   `json:"ports"`
}

type requestUpdate struct {
	targets  []*net.UDPAddr
	duration time.Duration
	label    string
}

var (
	listen = flag.String("listen", "127.0.0.1:21412", "模拟 iPhone 的 UDP 监听地址；真机局域网测试可设为 0.0.0.0:21412")
	fps    = flag.Int("fps", 60, "模拟跟踪帧率（1–120）")
	quiet  = flag.Bool("quiet", false, "不打印每个新请求的日志")
)

func main() {
	log.SetFlags(log.Ltime)
	flag.Parse()
	if *fps < 1 || *fps > 120 {
		log.Fatal("fps 必须在 1–120 之间")
	}
	conn, err := net.ListenUDP("udp4", mustResolveUDP(*listen))
	if err != nil {
		log.Fatalf("无法监听模拟 iPhone 地址 %s: %v", *listen, err)
	}
	defer conn.Close()
	log.Printf("Mock iPhone UDP 监听: %s（等待 VTube Studio Bridge 的 iOSTrackingDataRequest）", conn.LocalAddr())

	updates := make(chan requestUpdate, 8)
	stopRead := make(chan struct{})
	var readWG sync.WaitGroup
	readWG.Add(1)
	go func() {
		defer readWG.Done()
		buf := make([]byte, 65535)
		for {
			n, from, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			var req iosRequest
			if err := json.Unmarshal(buf[:n], &req); err != nil || req.MessageType != "iOSTrackingDataRequest" {
				continue
			}
			if len(req.Ports) == 0 || len(req.Ports) > 32 || req.Time < 0.5 || req.Time > 10 {
				continue
			}
			targets := make([]*net.UDPAddr, 0, len(req.Ports))
			for _, port := range req.Ports {
				if port >= 1 && port <= 65535 {
					targets = append(targets, &net.UDPAddr{IP: append(net.IP(nil), from.IP...), Port: port})
				}
			}
			if len(targets) == 0 {
				continue
			}
			label := fmt.Sprintf("%s -> %v（sentBy=%s，time=%.1fs）", from, req.Ports, req.SentBy, req.Time)
			select {
			case updates <- requestUpdate{targets: targets, duration: time.Duration(req.Time * float64(time.Second)), label: label}:
			default:
			}
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	ticker := time.NewTicker(time.Second / time.Duration(*fps))
	defer ticker.Stop()
	started := time.Now()
	var active []*net.UDPAddr
	var deadline time.Time
	var label string
	wasSending := false

	for {
		select {
		case <-sig:
			close(stopRead)
			_ = conn.SetReadDeadline(time.Now())
			readWG.Wait()
			log.Println("已退出。")
			return
		case upd := <-updates:
			active = upd.targets
			deadline = time.Now().Add(upd.duration)
			if upd.label != label {
				label = upd.label
				if !*quiet {
					log.Printf("收到请求: %s", label)
				}
			}
		case now := <-ticker.C:
			if active == nil || now.After(deadline) {
				if wasSending && !*quiet {
					log.Printf("最近的请求已到期，暂停回包；等待 VTube Studio Bridge 的下一次请求")
				}
				wasSending = false
				continue
			}
			raw := relay.SimulatedTracking(now.Sub(started).Seconds(), now.UnixMilli())
			payload, err := json.Marshal(raw)
			if err != nil {
				continue
			}
			for _, target := range active {
				if _, err := conn.WriteToUDP(payload, target); err == nil {
					wasSending = true
				}
			}
		}
	}
}

func mustResolveUDP(addr string) *net.UDPAddr {
	udpAddr, err := net.ResolveUDPAddr("udp4", addr)
	if err != nil {
		log.Fatalf("UDP 地址 %q 无效: %v", addr, err)
	}
	if !strings.Contains(addr, ":") {
		log.Fatalf("UDP 地址必须包含端口，例如 127.0.0.1:21412")
	}
	return udpAddr
}
