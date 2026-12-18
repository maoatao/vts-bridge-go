//go:build !windows

package firewall

import (
	"errors"
	"testing"
)

func TestNonWindowsFirewallIsUnavailable(t *testing.T) {
	status := Check()
	if status.State != "unavailable" || status.Supported || status.CanApply {
		t.Errorf("unexpected non-Windows status: %+v", status)
	}
	if !errors.Is(Allow(), ErrUnsupported) {
		t.Errorf("Allow() = %v, want ErrUnsupported", Allow())
	}
	if handled, _ := HandleHelper([]string{"--firewall-helper", "x"}); handled {
		t.Error("HandleHelper must be a no-op on non-Windows")
	}
}
