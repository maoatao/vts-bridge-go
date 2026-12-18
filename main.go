package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"gitee.com/maoatao/vts-bridge-go/internal/relay"
	"gitee.com/maoatao/vts-bridge-go/internal/webui"
)

// version is set at build time with -ldflags "-X main.version=1.0.0".
var version = "1.0.0"

func main() {
	log.SetFlags(0)
	configPath := flag.String("config", "config.json", "config.json 的路径")
	webAddr := flag.String("web", relay.DefaultWebAddr, "本地 Web 控制台监听地址（仅允许回环地址）")
	noBrowser := flag.Bool("no-browser", false, "启动后不自动打开浏览器")
	showVersion := flag.Bool("version", false, "显示版本号后退出")
	flag.Parse()

	if *showVersion {
		fmt.Printf("vts-relay %s\n", version)
		return
	}
	if err := validateWebAddr(*webAddr); err != nil {
		fatal(err)
	}

	cfg, err := relay.LoadConfig(*configPath)
	if err != nil {
		fatal(err)
	}
	if err := relay.SaveConfig(*configPath, cfg); err != nil {
		fatal(fmt.Errorf("无法写入配置 %s: %w", *configPath, err))
	}

	quitCh := make(chan struct{}, 1)
	notifyQuit := func() {
		select {
		case quitCh <- struct{}{}:
		default:
		}
	}

	var bridge *relay.Bridge
	persist := func() {
		if err := relay.SaveConfig(*configPath, bridge.Config()); err != nil {
			log.Printf("保存配置失败: %v", err)
		}
	}
	bridge = relay.NewBridge(cfg, persist)
	handler, err := webui.New(bridge, notifyQuit)
	if err != nil {
		fatal(fmt.Errorf("初始化内嵌网页失败: %w", err))
	}

	listener, err := net.Listen("tcp", *webAddr)
	if err != nil {
		fatal(fmt.Errorf("无法监听 Web 控制台 %s: %w\n\n端口可能已被占用。可关闭占用程序，或用 -web 127.0.0.1:8788 指定另一个回环端口。", *webAddr, err))
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	bridge.Start()
	serveErr := make(chan error, 1)
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	url := "http://" + listener.Addr().String()
	fmt.Printf("VTS Relay %s\n", version)
	fmt.Printf("Web 控制台: %s\n", url)
	fmt.Printf("配置文件:   %s\n", *configPath)
	fmt.Println("按 Ctrl+C 或点击页面右上角「退出」结束程序；使用期间请保持本窗口打开。")
	fmt.Println()

	if !*noBrowser {
		go func() {
			time.Sleep(250 * time.Millisecond)
			if err := openBrowser(url); err != nil {
				log.Printf("无法自动打开浏览器，请手动访问 %s（%v）", url, err)
			}
		}()
	}

	sigCtx, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	select {
	case <-sigCtx.Done():
		fmt.Println("\n正在关闭…")
	case <-quitCh:
		fmt.Println("收到网页退出请求，正在关闭…")
	case err := <-serveErr:
		log.Printf("Web 控制台异常退出: %v", err)
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 4*time.Second)
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("关闭 Web 控制台: %v", err)
	}
	cancelShutdown()
	bridge.Close()
	if err := relay.SaveConfig(*configPath, bridge.Config()); err != nil {
		log.Printf("保存配置失败: %v", err)
	}
	fmt.Println("VTS Relay 已退出。")
}

func validateWebAddr(addr string) error {
	host, port, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return fmt.Errorf("Web 监听地址 %q 无效，应为 127.0.0.1:8787 这样的回环地址: %w", addr, err)
	}
	if port == "" {
		return fmt.Errorf("Web 监听地址缺少端口")
	}
	if strings.EqualFold(host, "localhost") {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("Web 控制台只允许监听回环地址（127.0.0.1、::1 或 localhost），当前为 %q", addr)
	}
	return nil
}

func fatal(err error) {
	msg := err.Error()
	log.Printf("启动失败: %s", msg)
	showError("VTS Relay 启动失败", msg)
	os.Exit(1)
}

// Keep these two helpers in main.go (instead of platform-specific files) so a
// single-file GoLand run configuration ("go build main.go") works on every OS.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

func showError(title, message string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, message)
}
