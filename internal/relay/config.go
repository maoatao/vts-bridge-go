package relay

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	DefaultIOSPort           = 21412
	DefaultListenPort        = 21412
	DefaultVTSURL            = "ws://127.0.0.1:8001"
	DefaultSmoothing         = 0.35
	DefaultSendRate          = 60
	DefaultRequestIntervalMS = 1000
	DefaultRequestDuration   = 3.0
	DefaultPluginName        = "VTube Studio Bridge"
	DefaultPluginDeveloper   = "vts-bridge-go@maoatao"
	ThemeSystem              = "system"
	ThemeLight               = "light"
	ThemeDark                = "dark"
	DefaultTheme             = ThemeSystem

	MinSmoothing = 0.0
	MaxSmoothing = 0.95
	MinSendRate  = 10
	MaxSendRate  = 120
	MinRequestMS = 250
	MaxRequestMS = 5000
)

// Config is the complete on-disk configuration. AuthToken is never sent to the
// browser; web clients receive PublicConfig instead.
type Config struct {
	IOSIP             string  `json:"iosIP"`
	IOSPort           int     `json:"iosPort"`
	ListenPort        int     `json:"listenPort"`
	VTSURL            string  `json:"vtsURL"`
	Smoothing         float64 `json:"smoothing"`
	SendRate          int     `json:"sendRate"`
	RequestIntervalMS int     `json:"requestIntervalMs"`
	RequestDuration   float64 `json:"requestDuration"`
	PluginName        string  `json:"pluginName"`
	PluginDeveloper   string  `json:"pluginDeveloper"`
	Theme             string  `json:"theme"`
	Enabled           bool    `json:"enabled"`
	AuthToken         string  `json:"authToken,omitempty"`
}

// PublicConfig is the browser-safe portion of Config.
type PublicConfig struct {
	IOSIP             string  `json:"iosIP"`
	IOSPort           int     `json:"iosPort"`
	ListenPort        int     `json:"listenPort"`
	VTSURL            string  `json:"vtsURL"`
	VTSIP             string  `json:"vtsIP"`
	Smoothing         float64 `json:"smoothing"`
	SendRate          int     `json:"sendRate"`
	RequestIntervalMS int     `json:"requestIntervalMs"`
	RequestDuration   float64 `json:"requestDuration"`
	PluginName        string  `json:"pluginName"`
	PluginDeveloper   string  `json:"pluginDeveloper"`
	Theme             string  `json:"theme"`
	Enabled           bool    `json:"enabled"`
	HasAuthToken      bool    `json:"hasAuthToken"`
}

func DefaultConfig() Config {
	return Config{
		IOSIP:             "",
		IOSPort:           DefaultIOSPort,
		ListenPort:        DefaultListenPort,
		VTSURL:            DefaultVTSURL,
		Smoothing:         DefaultSmoothing,
		SendRate:          DefaultSendRate,
		RequestIntervalMS: DefaultRequestIntervalMS,
		RequestDuration:   DefaultRequestDuration,
		PluginName:        DefaultPluginName,
		PluginDeveloper:   DefaultPluginDeveloper,
		Theme:             DefaultTheme,
		// A fresh config has no iPhone address yet, so it must not auto-start.
		// The desktop shell turns Enabled on after the first successful setup.
		Enabled: false,
	}
}

func (c Config) Public() PublicConfig {
	vtsIP := ""
	if u, err := url.Parse(c.VTSURL); err == nil {
		vtsIP = u.Hostname()
	}
	return PublicConfig{
		IOSIP:             c.IOSIP,
		IOSPort:           c.IOSPort,
		ListenPort:        c.ListenPort,
		VTSURL:            c.VTSURL,
		VTSIP:             vtsIP,
		Smoothing:         c.Smoothing,
		SendRate:          c.SendRate,
		RequestIntervalMS: c.RequestIntervalMS,
		RequestDuration:   c.RequestDuration,
		PluginName:        c.PluginName,
		PluginDeveloper:   c.PluginDeveloper,
		Theme:             c.Theme,
		Enabled:           c.Enabled,
		HasAuthToken:      c.AuthToken != "",
	}
}

func (c *Config) Normalize() {
	c.IOSIP = strings.TrimSpace(c.IOSIP)
	c.VTSURL = strings.TrimSpace(c.VTSURL)
	if strings.HasSuffix(c.VTSURL, "/") {
		c.VTSURL = strings.TrimRight(c.VTSURL, "/")
	}
	// The VTS plugin identity is fixed to the project; the UI does not expose
	// it. Always overwrite legacy values so the Allow popup and token are tied
	// to the current project identity.
	c.PluginName = DefaultPluginName
	c.PluginDeveloper = DefaultPluginDeveloper
	c.Theme = strings.ToLower(strings.TrimSpace(c.Theme))
	if c.Theme == "" {
		c.Theme = DefaultTheme
	}
}

// ValidateTheme accepts only the three appearance modes exposed by the client.
func ValidateTheme(theme string) error {
	switch theme {
	case ThemeSystem, ThemeLight, ThemeDark:
		return nil
	default:
		return fmt.Errorf("主题必须是 system、light 或 dark")
	}
}

// Validate checks every value before it reaches the network loops or the disk.
func (c Config) Validate() error {
	if c.IOSIP != "" {
		if ip := net.ParseIP(c.IOSIP); ip == nil {
			return fmt.Errorf("iPhone 地址必须是 IPv4 或 IPv6 地址（例如 192.168.1.23）")
		}
	}
	if c.IOSPort < 1 || c.IOSPort > 65535 {
		return fmt.Errorf("iPhone UDP 端口必须在 1–65535 之间")
	}
	if c.ListenPort < 1 || c.ListenPort > 65535 {
		return fmt.Errorf("本机监听端口必须在 1–65535 之间")
	}
	u, err := url.Parse(c.VTSURL)
	if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Hostname() == "" {
		return fmt.Errorf("VTube Studio WebSocket 地址格式应为 ws://127.0.0.1:8001")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return fmt.Errorf("VTube Studio WebSocket 地址只能是 ws(s)://主机:端口，不要带路径、参数或账号信息")
	}
	if c.Smoothing < MinSmoothing || c.Smoothing > MaxSmoothing {
		return fmt.Errorf("平滑系数必须在 0–0.95 之间")
	}
	if c.SendRate < MinSendRate || c.SendRate > MaxSendRate {
		return fmt.Errorf("发送帧率必须在 10–120 帧/秒之间")
	}
	if c.RequestIntervalMS < MinRequestMS || c.RequestIntervalMS > MaxRequestMS {
		return fmt.Errorf("请求间隔必须在 250–5000 毫秒之间")
	}
	if c.RequestDuration < 1 || c.RequestDuration > 10 || math.Trunc(c.RequestDuration) != c.RequestDuration {
		return fmt.Errorf("每次请求的持续时间必须是 1–10 的整数秒")
	}
	if n := utf8.RuneCountInString(c.PluginName); n < 3 || n > 32 {
		return fmt.Errorf("插件名称长度必须在 3–32 个字符之间")
	}
	if n := utf8.RuneCountInString(c.PluginDeveloper); n < 3 || n > 32 {
		return fmt.Errorf("开发者名称长度必须在 3–32 个字符之间")
	}
	if strings.ContainsAny(c.PluginName+c.PluginDeveloper, "\r\n\t") {
		return fmt.Errorf("插件名称和开发者名称不能包含控制字符")
	}
	if err := ValidateTheme(c.Theme); err != nil {
		return err
	}
	if len(c.AuthToken) > 256 {
		return fmt.Errorf("授权令牌过长")
	}
	return nil
}

// LoadConfig reads path over the defaults, so new fields added in later
// versions keep sensible values for an old config.json.
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("读取配置 %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("解析配置 %s: %w", path, err)
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return cfg, fmt.Errorf("配置 %s 无效: %w", path, err)
	}
	return cfg, nil
}

// SaveConfig writes atomically enough for a single-instance desktop tool:
// a temporary file in the same directory is synced and renamed over the target.
func SaveConfig(path string, cfg Config) error {
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".vtubestudio-bridge-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
