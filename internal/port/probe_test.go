// internal/port/probe_test.go
package port_test

import (
	"net"
	"testing"

	"github.com/saul-marquez/portos/internal/port"
)

func TestIsInUse_Free(t *testing.T) {
	// Bind a port, check it's in use, close it, check it's free.
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	p := ln.Addr().(*net.TCPAddr).Port
	if !port.IsInUse(p) {
		t.Errorf("port %d should be in use while listener is open", p)
	}
	ln.Close()
	if port.IsInUse(p) {
		t.Errorf("port %d should be free after listener closed", p)
	}
}
