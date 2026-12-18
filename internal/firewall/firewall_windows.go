//go:build windows

package firewall

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	helperFlag      = "--firewall-helper"
	legacyRuleName  = "VTS Relay UDP-In"
	helperTimeoutMS = 120000
	createNoWindow  = 0x08000000
	seeMaskNoClose  = 0x00000040
	seeMaskNoAsync  = 0x00000100
)

type shellExecuteInfo struct {
	cbSize       uint32
	fMask        uint32
	hwnd         uintptr
	lpVerb       *uint16
	lpFile       *uint16
	lpParameters *uint16
	lpDirectory  *uint16
	nShow        int32
	hInstApp     uintptr
	lpIDList     uintptr
	lpClass      *uint16
	hkeyClass    uintptr
	dwHotKey     uint32
	hIcon        uintptr
	hProcess     windows.Handle
}

var (
	shell32DLL      = windows.NewLazySystemDLL("shell32.dll")
	shellExecuteExW = shell32DLL.NewProc("ShellExecuteExW")
)

func check() Status {
	script := fmt.Sprintf(
		"$r = @(Get-NetFirewallRule -DisplayName '%s' -ErrorAction SilentlyContinue | Where-Object { $_.Enabled -eq 'True' -and $_.Direction -eq 'Inbound' -and $_.Action -eq 'Allow' }); if ($r.Count -gt 0) { '1' } else { '0' }",
		RuleName,
	)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	hideConsole(cmd)
	out, err := cmd.Output()
	if err != nil {
		return Status{
			State:     "unknown",
			Supported: true,
			CanApply:  true,
			RuleName:  RuleName,
			Message:   "无法读取防火墙状态；仍可点击下方按钮尝试放行",
		}
	}
	switch strings.TrimSpace(string(out)) {
	case "1":
		return Status{
			State:     "allowed",
			Supported: true,
			CanApply:  true,
			RuleName:  RuleName,
			Message:   "已放行 VTubeStudioBridge.exe 的 UDP 入站（仅专用/域网络）",
		}
	case "0":
		return Status{
			State:     "missing",
			Supported: true,
			CanApply:  true,
			RuleName:  RuleName,
			Message:   "尚未放行。iPhone 的回包可能被 Windows 防火墙拦截",
		}
	default:
		return Status{
			State:     "unknown",
			Supported: true,
			CanApply:  true,
			RuleName:  RuleName,
			Message:   "防火墙状态返回异常；仍可点击下方按钮尝试放行",
		}
	}
}

func allow() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("找不到当前程序路径: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}

	resultFile, err := os.CreateTemp("", "vtubestudio-bridge-firewall-*.txt")
	if err != nil {
		return fmt.Errorf("无法创建临时结果文件: %w", err)
	}
	resultPath := resultFile.Name()
	_ = resultFile.Close()
	_ = os.Remove(resultPath)
	defer os.Remove(resultPath)

	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	params, err := windows.UTF16PtrFromString(helperFlag + " " + syscall.EscapeArg(resultPath))
	if err != nil {
		return err
	}
	info := shellExecuteInfo{
		fMask:        seeMaskNoClose | seeMaskNoAsync,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: params,
		nShow:        0, // SW_HIDE: only the UAC prompt is shown
	}
	info.cbSize = uint32(unsafe.Sizeof(info))
	ok, _, callErr := shellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		if errors.Is(callErr, windows.ERROR_CANCELLED) {
			return ErrElevationCancelled
		}
		return fmt.Errorf("未能启动管理员授权窗口: %v", callErr)
	}
	if info.hProcess == 0 {
		return errors.New("管理员助手未返回进程句柄")
	}
	procHandle := info.hProcess
	defer windows.CloseHandle(procHandle)

	event, waitErr := windows.WaitForSingleObject(procHandle, helperTimeoutMS)
	if waitErr != nil {
		return fmt.Errorf("等待管理员助手失败: %w", waitErr)
	}
	if event == uint32(windows.WAIT_TIMEOUT) {
		return errors.New("等待管理员授权超时，请重试")
	}
	var exitCode uint32
	if err := windows.GetExitCodeProcess(procHandle, &exitCode); err != nil {
		return fmt.Errorf("读取管理员助手结果失败: %w", err)
	}

	result, readErr := os.ReadFile(resultPath)
	text := strings.TrimSpace(string(result))
	if readErr == nil && strings.HasPrefix(text, "OK") {
		return nil
	}
	if strings.HasPrefix(text, "ERROR:") {
		return errors.New(strings.TrimSpace(strings.TrimPrefix(text, "ERROR:")))
	}
	if readErr != nil {
		return fmt.Errorf("管理员助手未返回结果（退出码 %d）: %w", exitCode, readErr)
	}
	return fmt.Errorf("管理员助手执行失败（退出码 %d）", exitCode)
}

func handleHelper(args []string) (bool, int) {
	index := -1
	for i, arg := range args {
		if strings.EqualFold(arg, helperFlag) {
			index = i
			break
		}
	}
	if index < 0 {
		return false, 0
	}
	if index+1 >= len(args) {
		return true, 2
	}
	resultPath := args[index+1]
	writeResult := func(text string) {
		_ = os.WriteFile(resultPath, []byte(text), 0o600)
	}

	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		writeResult("ERROR:找不到当前程序路径")
		return true, 1
	}

	for _, name := range []string{RuleName, legacyRuleName} {
		deleteCmd := exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+name)
		hideConsole(deleteCmd)
		_ = deleteCmd.Run() // no existing rule is fine
	}

	addCmd := exec.Command(
		"netsh", "advfirewall", "firewall", "add", "rule",
		"name="+RuleName,
		"dir=in",
		"action=allow",
		"program="+exe,
		"protocol=udp",
		"profile=private,domain",
		"enable=yes",
	)
	hideConsole(addCmd)
	if err := addCmd.Run(); err != nil {
		result := "ERROR:无法运行 netsh: " + err.Error()
		if ee, ok := err.(*exec.ExitError); ok {
			result = fmt.Sprintf("ERROR:Windows 防火墙规则添加失败（netsh 退出码 %d）", ee.ExitCode())
		}
		writeResult(result)
		return true, 1
	}
	writeResult("OK")
	return true, 0
}

func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}
