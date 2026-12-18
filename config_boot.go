package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gitee.com/maoatao/vts-bridge-go/internal/relay"
)

const (
	configDirName   = "VTubeStudioBridge"
	legacyConfigDir = "VTSRelay"
)

// resolveConfigPath chooses the per-user config directory. The original web
// version kept config.json next to the working directory; when no explicit
// -config flag is given, prepareConfig can import that file on first launch.
func resolveConfigPath(override string) (path string, legacyCandidates []string, warning string) {
	if strings.TrimSpace(override) != "" {
		if abs, err := filepath.Abs(override); err == nil {
			return abs, nil, ""
		}
		return override, nil, ""
	}
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		path = filepath.Join(dir, configDirName, "config.json")
		legacyCandidates = append(legacyCandidates, filepath.Join(dir, legacyConfigDir, "config.json"))
	} else {
		cwd, _ := os.Getwd()
		path = filepath.Join(cwd, "config.json")
		warning = "无法定位用户配置目录，将使用当前目录的 config.json"
	}

	cwd, _ := os.Getwd()
	legacyCandidates = append(legacyCandidates, filepath.Join(cwd, "config.json"))
	if exe, err := os.Executable(); err == nil {
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		dir := filepath.Dir(exe)
		candidate := filepath.Join(dir, "config.json")
		duplicate := false
		for _, existing := range legacyCandidates {
			if existing == candidate {
				duplicate = true
				break
			}
		}
		if !duplicate {
			legacyCandidates = append(legacyCandidates, candidate)
		}
	}
	return path, legacyCandidates, warning
}

// prepareConfig loads path, migrating a legacy config.json when the new
// per-user file does not exist yet. A damaged config is renamed to a timestamped
// backup instead of being overwritten, then defaults are used. Startup never
// fails because of a config problem: the user sees a warning in the Logs page.
func prepareConfig(path string, legacyCandidates []string) (cfg relay.Config, warning string) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		warning = fmt.Sprintf("无法创建配置目录 %s：%v；将尝试用默认配置继续", dir, err)
	}

	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		for _, candidate := range legacyCandidates {
			if candidate == "" || samePath(candidate, path) {
				continue
			}
			if _, statErr := os.Stat(candidate); statErr != nil {
				continue
			}
			legacyCfg, loadErr := relay.LoadConfig(candidate)
			if loadErr != nil {
				continue
			}
			normalizeRunState(&legacyCfg)
			if saveErr := relay.SaveConfig(path, legacyCfg); saveErr != nil {
				return legacyCfg, fmt.Sprintf("已读取旧配置 %s，但写入新位置 %s 失败：%v", candidate, path, saveErr)
			}
			return legacyCfg, fmt.Sprintf("已从旧配置 %s 导入设置到 %s", candidate, path)
		}
	}

	loaded, err := relay.LoadConfig(path)
	if err == nil {
		normalizeRunState(&loaded)
		if saveErr := relay.SaveConfig(path, loaded); saveErr != nil {
			warning = joinWarnings(warning, fmt.Sprintf("无法保存配置 %s：%v", path, saveErr))
		}
		return loaded, warning
	}

	// A malformed or invalid file: keep a copy, then fall back to defaults.
	backup := fmt.Sprintf("%s.invalid-%s.json", path, time.Now().Format("20060102-150405"))
	if renameErr := os.Rename(path, backup); renameErr == nil {
		warning = joinWarnings(warning, fmt.Sprintf("配置文件无效，已备份为 %s，并使用默认设置启动", backup))
	} else {
		warning = joinWarnings(warning, fmt.Sprintf("配置文件无效（%v），且无法备份原文件，已使用默认设置启动", err))
	}
	fallback := relay.DefaultConfig()
	if saveErr := relay.SaveConfig(path, fallback); saveErr != nil {
		warning = joinWarnings(warning, fmt.Sprintf("无法保存默认配置 %s：%v", path, saveErr))
	}
	return fallback, warning
}

// normalizeRunState keeps a config without an iPhone address paused. This also
// upgrades old v1.x configs that defaulted to Enabled=true before any setup.
func normalizeRunState(cfg *relay.Config) {
	if strings.TrimSpace(cfg.IOSIP) == "" {
		cfg.Enabled = false
	}
}

func samePath(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA == nil && errB == nil {
		return strings.EqualFold(filepath.Clean(aa), filepath.Clean(bb))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func joinWarnings(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			out = append(out, part)
		}
	}
	return strings.Join(out, "；")
}
