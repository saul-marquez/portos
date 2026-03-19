// internal/port/scan_test.go
package port_test

import (
	"net"
	"testing"
	"time"

	"github.com/saul-marquez/portos/internal/lease"
	"github.com/saul-marquez/portos/internal/port"
)

func activeLeases(ports ...int) []*lease.Lease {
	ls := make([]*lease.Lease, len(ports))
	for i, p := range ports {
		exp := time.Now().Add(time.Hour)
		ls[i] = &lease.Lease{Port: p, Permanent: false, ExpiresAt: &exp}
	}
	return ls
}

func TestNextReturnsFirstFreePort(t *testing.T) {
	p, err := port.Next(9800, 9900, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p < 9800 || p > 9900 {
		t.Errorf("port %d out of range [9800, 9900]", p)
	}
}

func TestNextSkipsLeasedPort(t *testing.T) {
	active := activeLeases(9800, 9801)
	p, err := port.Next(9800, 9810, active)
	if err != nil {
		t.Fatal(err)
	}
	if p == 9800 || p == 9801 {
		t.Errorf("returned leased port %d", p)
	}
}

func TestNextSkipsInUsePort(t *testing.T) {
	// Bind 9800, expect scan to return 9801+.
	ln, err := net.Listen("tcp", ":9800")
	if err != nil {
		t.Skip("port 9800 already in use, skipping")
	}
	defer ln.Close()

	p, err := port.Next(9800, 9810, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p == 9800 {
		t.Errorf("should have skipped in-use port 9800")
	}
}

func TestNextExhausted(t *testing.T) {
	// All ports in range leased.
	active := activeLeases(9800, 9801, 9802)
	_, err := port.Next(9800, 9802, active)
	if err == nil {
		t.Error("expected error when range exhausted")
	}
}
