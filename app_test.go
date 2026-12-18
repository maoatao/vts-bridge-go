package main

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gitee.com/maoatao/vts-bridge-go/internal/relay"
)

func TestPrepareConfigMigratesLegacyAndBacksUpInvalid(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "user", "VTubeStudioBridge", "config.json")
	legacy := filepath.Join(dir, "legacy", "config.json")

	legacyCfg := relay.DefaultConfig()
	legacyCfg.IOSIP = "192.168.1.50"
	legacyCfg.Smoothing = 0.42
	legacyCfg.AuthToken = "legacy-token"
	legacyCfg.Enabled = false
	if err := relay.SaveConfig(legacy, legacyCfg); err != nil {
		t.Fatal(err)
	}

	cfg, warning := prepareConfig(target, []string{legacy})
	if cfg.IOSIP != legacyCfg.IOSIP || cfg.Smoothing != legacyCfg.Smoothing || cfg.AuthToken != "legacy-token" || cfg.Enabled {
		t.Errorf("legacy config was not imported: %+v", cfg)
	}
	if !strings.Contains(warning, "已从旧配置") {
		t.Errorf("migration warning = %q", warning)
	}
	onDisk, err := relay.LoadConfig(target)
	if err != nil {
		t.Fatalf("imported config not readable: %v", err)
	}
	if onDisk.AuthToken != "legacy-token" || onDisk.IOSIP != legacyCfg.IOSIP {
		t.Errorf("imported config on disk mismatch: %+v", onDisk)
	}

	// A valid target must not be overwritten by the legacy file.
	cfg2, warning := prepareConfig(target, []string{legacy})
	if warning != "" || cfg2.AuthToken != "legacy-token" || cfg2.IOSIP != legacyCfg.IOSIP {
		t.Errorf("existing config was unexpectedly changed: %+v / %q", cfg2, warning)
	}

	// Malformed JSON is renamed to a timestamped backup, then defaults are
	// written so the application can still start and show the warning.
	if err := os.WriteFile(target, []byte(`{"iosPort":`), 0o600); err != nil {
		t.Fatal(err)
	}
	fallback, warning := prepareConfig(target, nil)
	if fallback != relay.DefaultConfig() {
		t.Errorf("fallback config is not default: %+v", fallback)
	}
	if !strings.Contains(warning, "已备份为") {
		t.Errorf("invalid config warning = %q", warning)
	}
	backups, _ := filepath.Glob(target + ".invalid-*.json")
	if len(backups) != 1 {
		t.Errorf("invalid config backups = %v, want one", backups)
	}
	if _, err := relay.LoadConfig(target); err != nil {
		t.Errorf("default config was not written after recovery: %v", err)
	}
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

func TestPrepareConfigDisablesOldAutoRunWithoutIP(t *testing.T) {
	path := filepath.Join(t.TempDir(), "VTubeStudioBridge", "config.json")
	raw := `{"iosIP":"","enabled":true,"theme":"dark"}`
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, warning := prepareConfig(path, nil)
	if warning != "" {
		t.Fatalf("prepareConfig warning: %s", warning)
	}
	if cfg.Enabled {
		t.Error("config without an iPhone address stayed enabled")
	}
	onDisk, err := relay.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Enabled {
		t.Error("prepareConfig did not persist the paused state for an unconfigured config")
	}
	if onDisk.Theme != relay.ThemeDark {
		t.Errorf("normalization lost the saved theme: %+v", onDisk)
	}
}

func TestAppStateConfigAndLogActions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "VTubeStudioBridge", "config.json")
	cfg := relay.DefaultConfig()
	cfg.AuthToken = "test-only-token"
	listenPort := freeUDPPort(t)
	cfg.ListenPort = listenPort
	if err := relay.SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, warning := prepareConfig(path, nil)
	if warning != "" {
		t.Fatalf("prepareConfig warning: %s", warning)
	}
	app := newApp(loaded, path, "", "test-version")
	t.Cleanup(func() { app.shutdown(context.Background()) })

	state := app.GetState()
	if state.Enabled || state.Version != "test-version" || state.Platform != runtime.GOOS || state.ConfigPath != path {
		t.Errorf("unexpected initial state: %+v", state)
	}
	if !state.Config.HasAuthToken || state.Logs == nil || state.Firewall.State == "" {
		t.Errorf("initial state incomplete: %+v", state)
	}
	raw, _ := json.Marshal(state)
	if strings.Contains(string(raw), "test-only-token") || strings.Contains(string(raw), "authToken") {
		t.Error("UIState leaked the VTS auth token")
	}
	if _, err := app.SetEnabled(true); err == nil {
		t.Error("SetEnabled(true) without an iPhone address should fail")
	}
	if app.GetState().Enabled {
		t.Error("SetEnabled(true) without an iPhone address enabled the bridge")
	}

	next, err := app.SaveConfig(ConfigInput{
		IOSIP:             "192.168.1.77",
		VTSIP:             "127.0.0.1",
		Smoothing:         0.5,
		SendRate:          45,
		RequestIntervalMS: 750,
		RequestDuration:   4,
	})
	if err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if next.Config.IOSIP != "192.168.1.77" || next.Config.ListenPort != listenPort || next.Config.Smoothing != 0.5 ||
		next.Config.SendRate != 45 || next.Config.PluginName != relay.DefaultPluginName ||
		next.Config.PluginDeveloper != relay.DefaultPluginDeveloper ||
		next.Config.VTSIP != "127.0.0.1" || next.Config.VTSURL != "ws://127.0.0.1:8001" || next.Config.IOSPort != 21412 {
		t.Errorf("SaveConfig did not return the applied config: %+v", next.Config)
	}
	if !next.Config.HasAuthToken || !next.Enabled {
		t.Errorf("first valid setup should preserve token and auto-start forwarding: %+v", next)
	}
	onDisk, err := relay.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.IOSIP != "192.168.1.77" || onDisk.AuthToken != "test-only-token" || !onDisk.Enabled {
		t.Errorf("config on disk mismatch: %+v", onDisk)
	}
	if len(next.Logs) == 0 || next.Logs[len(next.Logs)-1].Text != "设置已保存并应用" {
		t.Errorf("save was not logged: %+v", next.Logs)
	}
	firstRunLogged := false
	for _, entry := range next.Logs {
		if strings.Contains(entry.Text, "首次配置完成") {
			firstRunLogged = true
			break
		}
	}
	if !firstRunLogged {
		t.Errorf("first configured save was not logged: %+v", next.Logs)
	}

	// Invalid input is rejected and does not change the running config.
	before := app.GetState().Config
	if _, err := app.SaveConfig(ConfigInput{IOSIP: "not-an-ip", VTSIP: "127.0.0.1", Smoothing: 0.35, SendRate: 60, RequestIntervalMS: 1000, RequestDuration: 3}); err == nil {
		t.Fatal("SaveConfig accepted an invalid iPhone IP")
	}
	if after := app.GetState().Config; after != before {
		t.Errorf("invalid save changed config: before=%+v after=%+v", before, after)
	}
	if _, err := app.SaveConfig(ConfigInput{IOSIP: "192.168.1.77", VTSIP: "ws://127.0.0.1:8001", Smoothing: 0.35, SendRate: 60, RequestIntervalMS: 1000, RequestDuration: 3}); err == nil {
		t.Fatal("SaveConfig accepted a URL where only a PC VTS IP is allowed")
	}

	// Pausing is persisted, and later edits must not silently auto-start again.
	pausedState, err := app.SetEnabled(false)
	if err != nil {
		t.Fatalf("SetEnabled(false): %v", err)
	}
	if pausedState.Enabled || pausedState.Config.Enabled {
		t.Errorf("pause was not reflected in state: %+v", pausedState)
	}
	stillPaused, err := app.SaveConfig(ConfigInput{IOSIP: "192.168.1.77", VTSIP: "127.0.0.1", Smoothing: 0.55, SendRate: 45, RequestIntervalMS: 750, RequestDuration: 4})
	if err != nil {
		t.Fatalf("SaveConfig while paused: %v", err)
	}
	if stillPaused.Enabled || stillPaused.Config.Smoothing != 0.55 {
		t.Errorf("save while paused should stay paused and apply the setting: %+v", stillPaused)
	}

	logsBeforeTheme := len(app.GetState().Logs)
	themed, err := app.SetTheme(relay.ThemeDark)
	if err != nil {
		t.Fatalf("SetTheme: %v", err)
	}
	if themed.Config.Theme != relay.ThemeDark || themed.Enabled || themed.Config.ListenPort != listenPort {
		t.Errorf("SetTheme did not preserve relay state: %+v", themed)
	}
	if len(themed.Logs) != logsBeforeTheme {
		t.Error("SetTheme should not add log entries")
	}
	onDisk, _ = relay.LoadConfig(path)
	if onDisk.Theme != relay.ThemeDark {
		t.Errorf("theme was not persisted: %+v", onDisk)
	}
	if _, err := app.SetTheme("blue"); err == nil {
		t.Error("SetTheme accepted an unsupported theme")
	}

	cleared := app.ClearLogs()
	if len(cleared.Logs) != 0 {
		t.Errorf("ClearLogs left %d logs", len(cleared.Logs))
	}
	reset := app.ResetAuth()
	if reset.Config.HasAuthToken {
		t.Error("ResetAuth did not clear HasAuthToken")
	}
	if len(reset.Logs) == 0 {
		t.Error("ResetAuth did not add an explanatory log")
	}
	onDisk, _ = relay.LoadConfig(path)
	if onDisk.AuthToken != "" {
		t.Error("ResetAuth did not persist the cleared token")
	}
	if onDisk.Theme != relay.ThemeDark || onDisk.IOSIP != "192.168.1.77" || onDisk.Enabled {
		t.Errorf("final config lost theme or address: %+v", onDisk)
	}
}

func TestAppStartupLogsConfigWarning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := relay.DefaultConfig()
	cfg.Enabled = false
	if err := relay.SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, _ := prepareConfig(path, nil)
	app := newApp(loaded, path, "测试用启动警告", "test-version")
	app.startup(context.Background())
	t.Cleanup(func() { app.shutdown(context.Background()) })
	state := app.GetState()
	found := false
	for _, entry := range state.Logs {
		if entry.Level == "warn" && strings.Contains(entry.Text, "测试用启动警告") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("startup warning was not written to logs: %+v", state.Logs)
	}
}

func TestAppResetAllRestoresFirstRunState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "VTubeStudioBridge", "config.json")
	cfg := relay.DefaultConfig()
	cfg.AuthToken = "test-only-token"
	cfg.ListenPort = freeUDPPort(t)
	if err := relay.SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, warning := prepareConfig(path, nil)
	if warning != "" {
		t.Fatalf("prepareConfig warning: %s", warning)
	}
	app := newApp(loaded, path, "", "test-version")
	t.Cleanup(func() { app.shutdown(context.Background()) })

	if _, err := app.SaveConfig(ConfigInput{IOSIP: "192.168.1.77", VTSIP: "127.0.0.1", Smoothing: 0.5, SendRate: 45, RequestIntervalMS: 750, RequestDuration: 4}); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if _, err := app.SetTheme(relay.ThemeDark); err != nil {
		t.Fatalf("SetTheme: %v", err)
	}
	if !app.GetState().Enabled {
		t.Fatal("test setup did not start forwarding")
	}

	reset, err := app.ResetAll()
	if err != nil {
		t.Fatalf("ResetAll: %v", err)
	}
	if reset.Enabled || reset.Config.Enabled || reset.Config.IOSIP != "" || reset.Config.HasAuthToken {
		t.Errorf("reset did not return to the first-run paused state: %+v", reset)
	}
	if reset.Config.VTSIP != "127.0.0.1" || reset.Config.VTSURL != relay.DefaultVTSURL || reset.Config.ListenPort != relay.DefaultListenPort {
		t.Errorf("reset did not restore default network settings: %+v", reset.Config)
	}
	if reset.Config.Theme != relay.ThemeSystem || reset.Config.Smoothing != relay.DefaultSmoothing || reset.Config.SendRate != relay.DefaultSendRate || reset.Config.RequestIntervalMS != relay.DefaultRequestIntervalMS || reset.Config.RequestDuration != relay.DefaultRequestDuration {
		t.Errorf("reset did not restore default preferences: %+v", reset.Config)
	}
	if reset.UDP.Listening || reset.Input.Receiving {
		t.Errorf("reset left the relay running: udp=%+v input=%+v", reset.UDP, reset.Input)
	}
	onDisk, err := relay.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk != relay.DefaultConfig() {
		t.Errorf("reset config on disk = %+v, want defaults", onDisk)
	}
	if len(reset.Logs) == 0 || !strings.Contains(reset.Logs[len(reset.Logs)-1].Text, "已恢复出厂设置") {
		t.Errorf("reset was not logged: %+v", reset.Logs)
	}
}
