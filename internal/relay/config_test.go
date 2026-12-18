package relay

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultConfigValidates(t *testing.T) {
	cfg := DefaultConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("DefaultConfig invalid: %v", err)
	}
	if cfg.Enabled {
		t.Error("default Enabled = true, want false (a fresh config has no iPhone address)")
	}
	if cfg.Theme != ThemeSystem {
		t.Errorf("default Theme = %q, want %q", cfg.Theme, ThemeSystem)
	}
}

func TestConfigRejectsBadValues(t *testing.T) {
	cases := []struct {
		name string
		edit func(*Config)
		want string
	}{
		{"ios ip", func(c *Config) { c.IOSIP = "not-an-ip" }, "iPhone 地址"},
		{"ios ipv4 out of range", func(c *Config) { c.IOSIP = "192.168.1.300" }, "iPhone 地址"},
		{"ios port", func(c *Config) { c.IOSPort = 0 }, "iPhone UDP 端口"},
		{"listen port", func(c *Config) { c.ListenPort = 70000 }, "本机监听端口"},
		{"ws scheme", func(c *Config) { c.VTSURL = "http://127.0.0.1:8001" }, "WebSocket"},
		{"ws path", func(c *Config) { c.VTSURL = "ws://127.0.0.1:8001/foo" }, "WebSocket"},
		{"ws query", func(c *Config) { c.VTSURL = "ws://127.0.0.1:8001/?x=1" }, "WebSocket"},
		{"smoothing low", func(c *Config) { c.Smoothing = -0.01 }, "平滑系数"},
		{"smoothing high", func(c *Config) { c.Smoothing = 0.96 }, "平滑系数"},
		{"send rate", func(c *Config) { c.SendRate = 200 }, "发送帧率"},
		{"request interval", func(c *Config) { c.RequestIntervalMS = 100 }, "请求间隔"},
		{"request duration", func(c *Config) { c.RequestDuration = 11 }, "持续时间"},
		{"fractional request duration", func(c *Config) { c.RequestDuration = 2.5 }, "持续时间"},
		{"plugin name", func(c *Config) { c.PluginName = "ab" }, "插件名称"},
		{"developer", func(c *Config) { c.PluginDeveloper = "" }, "开发者名称"},
		{"theme", func(c *Config) { c.Theme = "blue" }, "主题"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tc.edit(&cfg)
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() error = %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestConfigNormalizeLocksPluginIdentity(t *testing.T) {
	cfg := DefaultConfig()
	cfg.PluginName = "GoRelay"
	cfg.PluginDeveloper = "GoRelay Local"
	cfg.Normalize()
	if cfg.PluginName != DefaultPluginName || cfg.PluginDeveloper != DefaultPluginDeveloper {
		t.Errorf("plugin identity was not normalized: %q / %q", cfg.PluginName, cfg.PluginDeveloper)
	}
	if DefaultPluginName != "VTube Studio Bridge" || DefaultPluginDeveloper != "vts-bridge-go@maoatao" {
		t.Errorf("unexpected fixed plugin identity: %q / %q", DefaultPluginName, DefaultPluginDeveloper)
	}
}

func TestConfigSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "config.json")
	want := DefaultConfig()
	want.IOSIP = "192.168.1.23"
	want.ListenPort = 11125
	want.Smoothing = 0.62
	want.RequestIntervalMS = 500
	want.AuthToken = "token-abc-123"
	want.Enabled = false
	if err := SaveConfig(path, want); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("config mode = %o, want 600", info.Mode().Perm())
	}
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got != want {
		t.Errorf("round trip mismatch:\n got %+v\nwant %+v", got, want)
	}
	public := got.Public()
	if !public.HasAuthToken {
		t.Error("PublicConfig.HasAuthToken = false, want true")
	}
}

func TestLoadConfigMissingUsesDefaults(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("LoadConfig missing: %v", err)
	}
	if cfg != DefaultConfig() {
		t.Errorf("missing config = %+v, want defaults", cfg)
	}
}

func TestLoadConfigKeepsDefaultsForNewFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"iosIP":"192.168.1.25","smoothing":0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IOSIP != "192.168.1.25" || cfg.Smoothing != 0 {
		t.Errorf("given fields not applied: %+v", cfg)
	}
	if cfg.IOSPort != DefaultIOSPort || cfg.VTSURL != DefaultVTSURL || cfg.PluginName != DefaultPluginName || cfg.Theme != ThemeSystem {
		t.Errorf("missing fields did not keep defaults: %+v", cfg)
	}
}

func TestLoadConfigRejectsInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"listenPort":99999}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("LoadConfig accepted invalid port")
	}
	if err := os.WriteFile(path, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("LoadConfig accepted malformed JSON")
	}
}
