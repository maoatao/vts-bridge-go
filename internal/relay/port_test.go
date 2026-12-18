package relay

import (
	"net"
	"testing"
)

func TestListenUDPWalksForwardPastOccupiedPort(t *testing.T) {
	occupied, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		t.Fatalf("reserve UDP port: %v", err)
	}
	defer occupied.Close()
	startPort := occupied.LocalAddr().(*net.UDPAddr).Port
	if startPort > 65535-autoPortScanLimit {
		t.Skip("reserved port is too close to the top of the range")
	}

	conn, boundPort, err := listenUDP("", startPort)
	if err != nil {
		t.Fatalf("listenUDP(%d): %v", startPort, err)
	}
	defer conn.Close()
	if boundPort <= startPort {
		t.Errorf("bound port = %d, want a port after occupied %d", boundPort, startPort)
	}
	if boundPort > startPort+autoPortScanLimit-1 {
		t.Errorf("bound port = %d, outside the %d-port scan window", boundPort, autoPortScanLimit)
	}
	if got := conn.LocalAddr().(*net.UDPAddr).Port; got != boundPort {
		t.Errorf("socket port = %d, returned port = %d", got, boundPort)
	}
}
