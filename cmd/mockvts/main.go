// Command mockvts is a tiny local stand-in for PC VTube Studio's WebSocket
// plugin API. It exists only for development and smoke tests; it is not part of
// VTubeStudioBridge.exe and does not emulate a Live2D model.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

var (
	addr    = flag.String("addr", "127.0.0.1:8001", "WebSocket 监听地址")
	token   = flag.String("token", "mock-vts-token", "模拟 VTube Studio 颁发的授权令牌")
	version = flag.String("version", "mock-vts-1.0.0", "返回给客户端的 VTube Studio 版本号")
	quiet   = flag.Bool("quiet", false, "不打印每秒注入统计")
)

type request struct {
	APIName     string          `json:"apiName"`
	APIVersion  string          `json:"apiVersion"`
	RequestID   string          `json:"requestID"`
	MessageType string          `json:"messageType"`
	Data        json.RawMessage `json:"data"`
}

type injectData struct {
	FaceFound       bool   `json:"faceFound"`
	Mode            string `json:"mode"`
	ParameterValues []struct {
		ID    string  `json:"id"`
		Value float64 `json:"value"`
	} `json:"parameterValues"`
}

var (
	injectTotal atomic.Uint64
	connected   atomic.Int64
	connMu      sync.Mutex
	connSeq     uint64
)

func main() {
	log.SetFlags(log.Ltime)
	flag.Parse()

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !websocket.IsWebSocketUpgrade(r) {
			fmt.Fprintln(w, "mockvts: WebSocket endpoint for VTube Studio plugin API tests")
			return
		}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		connMu.Lock()
		connSeq++
		connID := connSeq
		connMu.Unlock()
		connected.Add(1)
		defer func() {
			connected.Add(-1)
			_ = conn.Close()
			log.Printf("[conn %d] 客户端已断开", connID)
		}()
		log.Printf("[conn %d] 客户端已连接 %s", connID, r.RemoteAddr)
		serveConn(conn, connID)
	})

	server := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("无法监听 %s: %v", *addr, err)
	}
	log.Printf("Mock VTube Studio WebSocket: ws://%s", ln.Addr())
	log.Printf("模拟令牌: %s（VTube Studio Bridge 首次连接后会自动保存）", *token)

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	go func() {
		if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("HTTP 服务退出: %v", err)
		}
	}()
	<-stop
	_ = server.Close()
	log.Printf("已退出。本次共模拟接收 %d 次参数注入。", injectTotal.Load())
}

func serveConn(conn *websocket.Conn, connID uint64) {
	upgraderName := ""
	var injects uint64
	writeResponse := func(req request, messageType string, data any) bool {
		payload := map[string]any{
			"apiName":     "VTubeStudioPublicAPI",
			"apiVersion":  "1.0",
			"timestamp":   time.Now().UnixMilli(),
			"requestID":   req.RequestID,
			"messageType": messageType,
			"data":        data,
		}
		if err := conn.WriteJSON(payload); err != nil {
			if !*quiet {
				log.Printf("[conn %d] 写回响应失败: %v", connID, err)
			}
			return false
		}
		return true
	}
	writeAPIError := func(req request, id int, message string) bool {
		return writeResponse(req, "APIError", map[string]any{"errorID": id, "message": message})
	}

	for {
		var req request
		if err := conn.ReadJSON(&req); err != nil {
			return
		}
		switch req.MessageType {
		case "AuthenticationTokenRequest":
			var d struct {
				PluginName      string `json:"pluginName"`
				PluginDeveloper string `json:"pluginDeveloper"`
			}
			_ = json.Unmarshal(req.Data, &d)
			upgraderName = strings.TrimSpace(d.PluginName + " / " + d.PluginDeveloper)
			log.Printf("[conn %d] 收到授权令牌请求: %s；模拟用户点击 Allow", connID, upgraderName)
			if !writeResponse(req, "AuthenticationTokenResponse", map[string]any{"authenticationToken": *token}) {
				return
			}
		case "AuthenticationRequest":
			var d struct {
				AuthenticationToken string `json:"authenticationToken"`
			}
			_ = json.Unmarshal(req.Data, &d)
			ok := d.AuthenticationToken == *token
			if ok {
				log.Printf("[conn %d] 插件认证成功", connID)
			} else {
				log.Printf("[conn %d] 插件认证失败: 令牌不匹配", connID)
			}
			if !writeResponse(req, "AuthenticationResponse", map[string]any{
				"authenticated": ok,
				"reason":        "mock token check",
			}) {
				return
			}
		case "APIStateRequest":
			if !writeResponse(req, "APIStateResponse", map[string]any{
				"active":                      true,
				"vTubeStudioVersion":          *version,
				"currentSessionAuthenticated": true,
			}) {
				return
			}
		case "InjectParameterDataRequest":
			var d injectData
			if err := json.Unmarshal(req.Data, &d); err != nil {
				if !writeAPIError(req, 2, "invalid JSON in InjectParameterDataRequest") {
					return
				}
				continue
			}
			injects++
			injectTotal.Add(1)
			if injects <= 2 || injects%60 == 0 {
				if !*quiet {
					sample := ""
					if len(d.ParameterValues) > 0 {
						p := d.ParameterValues[0]
						sample = fmt.Sprintf("，首项 %s=%.3f", p.ID, p.Value)
					}
					log.Printf("[conn %d] 注入 #%d：faceFound=%v，参数 %d 项%s", connID, injects, d.FaceFound, len(d.ParameterValues), sample)
				}
			}
			if !writeResponse(req, "InjectParameterDataResponse", map[string]any{}) {
				return
			}
		default:
			if !writeAPIError(req, 7, "unknown messageType: "+req.MessageType) {
				return
			}
		}
	}
}
