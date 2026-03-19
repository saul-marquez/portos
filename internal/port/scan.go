// internal/port/scan.go
package port

import (
	"fmt"

	"github.com/saul-marquez/portos/internal/lease"
)

// Next returns the first port in [min, max] not held by any active lease
// and not currently in use. Returns an error if the range is exhausted.
func Next(min, max int, active []*lease.Lease) (int, error) {
	held := make(map[int]bool, len(active))
	for _, l := range active {
		held[l.Port] = true
	}
	for p := min; p <= max; p++ {
		if !held[p] && !IsInUse(p) {
			return p, nil
		}
	}
	return 0, fmt.Errorf("no available ports in range %d–%d", min, max)
}
