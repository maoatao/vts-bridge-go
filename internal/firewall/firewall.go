// Package firewall optionally adds a Windows Defender Firewall rule for
// VTubeStudioBridge.exe. The rule is program-scoped and inbound-UDP only, so changing
// the local listening port does not require the user to touch Windows Firewall
// settings. Other operating systems need no rule and return an unavailable
// status.
package firewall

import (
	"errors"
	"runtime"
)

// RuleName is the display name of the inbound rule created by this package.
const RuleName = "VTube Studio Bridge UDP-In"

var (
	// ErrUnsupported is returned on systems other than Windows.
	ErrUnsupported = errors.New("当前系统不需要设置 Windows 防火墙")
	// ErrElevationCancelled is returned when the UAC prompt is dismissed.
	ErrElevationCancelled = errors.New("已取消管理员授权")
)

// Status is the browser-facing firewall state.
// State is one of: checking, allowed, missing, unavailable, unknown.
type Status struct {
	State     string `json:"state"`
	Supported bool   `json:"supported"`
	CanApply  bool   `json:"canApply"`
	RuleName  string `json:"ruleName,omitempty"`
	Message   string `json:"message,omitempty"`
}

// InitialStatus is used before the first (possibly slow) PowerShell check.
func InitialStatus() Status {
	if runtime.GOOS == "windows" {
		return Status{
			State:     "checking",
			Supported: true,
			CanApply:  true,
			RuleName:  RuleName,
			Message:   "正在检查 Windows 防火墙规则…",
		}
	}
	return Status{
		State:   "unavailable",
		Message: "当前系统不需要设置 Windows 防火墙",
	}
}

// Check reads the current Windows firewall state. On non-Windows systems it
// immediately returns an unavailable status.
func Check() Status { return check() }

// Allow shows a UAC prompt (Windows only) and asks an elevated helper instance
// of this program to replace the firewall rule. It blocks until the helper
// finishes or the user cancels the prompt.
func Allow() error { return allow() }

// HandleHelper runs the elevated helper mode and exits. It must be called
// before flag parsing. handled is false for normal application invocations.
func HandleHelper(args []string) (handled bool, exitCode int) { return handleHelper(args) }
