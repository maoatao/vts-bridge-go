package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gitee.com/maoatao/vts-bridge-go/internal/relay"
)

func TestPrepareConfigMigratesLegacyAndBacksUpInvalid(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "user", "VTSRelay", "config.json")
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

func TestAppStateConfigAndLogActions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "VTSRelay", "config.json")
	cfg := relay.DefaultConfig()
	cfg.Enabled = false
	cfg.AuthToken = "test-only-token"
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

	next, err := app.SaveConfig(ConfigInput{
		IOSIP:             "192.168.1.77",
		IOSPort:           21412,
		ListenPort:        21413,
		VTSURL:            "ws://127.0.0.1:18001",
		Smoothing:         0.5,
		SendRate:          45,
		RequestIntervalMS: 750,
		RequestDuration:   4,
		PluginName:        "Relay Test",
		PluginDeveloper:   "Test Dev",
	})
	if err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if next.Config.IOSIP != "192.168.1.77" || next.Config.ListenPort != 21413 || next.Config.Smoothing != 0.5 ||
		next.Config.SendRate != 45 || next.Config.PluginDeveloper != "Test Dev" {
		t.Errorf("SaveConfig did not return the applied config: %+v", next.Config)
	}
	if !next.Config.HasAuthToken || next.Enabled {
		t.Errorf("SaveConfig must preserve token and paused state: %+v", next)
	}
	onDisk, err := relay.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.IOSIP != "192.168.1.77" || onDisk.AuthToken != "test-only-token" || onDisk.Enabled {
		t.Errorf("config on disk mismatch: %+v", onDisk)
	}
	if len(next.Logs) == 0 || next.Logs[len(next.Logs)-1].Text != "设置已保存并应用" {
		t.Errorf("save was not logged: %+v", next.Logs)
	}

	// Invalid input is rejected and does not change the running config.
	before := app.GetState().Config
	if _, err := app.SaveConfig(ConfigInput{IOSIP: "not-an-ip", IOSPort: 21412, ListenPort: 21413, VTSURL: "ws://127.0.0.1:8001", Smoothing: 0.35, SendRate: 60, RequestIntervalMS: 1000, RequestDuration: 3, PluginName: "GoRelay", PluginDeveloper: "GoRelay Local"}); err == nil {
		t.Fatal("SaveConfig accepted an invalid iPhone IP")
	}
	if after := app.GetState().Config; after != before {
		t.Errorf("invalid save changed config: before=%+v after=%+v", before, after)
	}

	logsBeforeTheme := len(app.GetState().Logs)
	themed, err := app.SetTheme(relay.ThemeDark)
	if err != nil {
		t.Fatalf("SetTheme: %v", err)
	}
	if themed.Config.Theme != relay.ThemeDark || themed.Enabled || themed.Config.ListenPort != 21413 {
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
	if onDisk.Theme != relay.ThemeDark || onDisk.IOSIP != "192.168.1.77" {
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
