// internal/port/probe.go
package port

import (
	"fmt"
	"net"
)

// IsInUse returns true if port p is already bound on the local machine.
func IsInUse(p int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
	if err != nil {
		return true
	}
	ln.Close()
	return false
}
