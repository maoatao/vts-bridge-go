package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"gitee.com/maoatao/vts-bridge-go/internal/firewall"
)

// The whole frontend directory is embedded; no Node/Vite build step is needed.
//
//go:embed all:frontend
var embeddedFrontend embed.FS

// version is set at build time with -ldflags "-X main.version=1.1.0".
var version = "1.1.0"

func main() {
	// The firewall helper is an elevated, hidden instance of this same exe. It
	// must run before flag parsing because the normal CLI flags do not apply.
	if handled, exitCode := firewall.HandleHelper(os.Args[1:]); handled {
		os.Exit(exitCode)
	}

	log.SetFlags(0)
	configFlag := flag.String("config", "", "配置文件路径（默认使用用户配置目录）")
	showVersion := flag.Bool("version", false, "显示版本号后退出")
	flag.Parse()
	if *showVersion {
		fmt.Printf("vts-relay %s\n", version)
		return
	}

	configPath, legacyCandidates, pathWarning := resolveConfigPath(*configFlag)
	cfg, configWarning := prepareConfig(configPath, legacyCandidates)
	app := newApp(cfg, configPath, joinWarnings(pathWarning, configWarning), version)

	assets, err := fs.Sub(embeddedFrontend, "frontend")
	if err != nil {
		log.Fatalf("初始化内嵌界面失败: %v", err)
	}

	err = wails.Run(&options.App{
		Title:            "VTS Relay",
		Width:            1120,
		Height:           780,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: &options.RGBA{R: 10, G: 15, B: 17, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind:             []interface{}{app},
		Windows: &windows.Options{
			Theme: windows.Dark,
		},
		Mac: &mac.Options{
			Appearance: mac.NSAppearanceNameDarkAqua,
		},
	})
	if err != nil {
		log.Printf("桌面客户端退出: %v", err)
		app.shutdown(nil)
		os.Exit(1)
	}
}
