//go:build !windows

package firewall

func check() Status {
	return Status{
		State:   "unavailable",
		Message: "当前系统不需要设置 Windows 防火墙",
	}
}

func allow() error {
	return ErrUnsupported
}

func handleHelper(_ []string) (bool, int) {
	return false, 0
}
