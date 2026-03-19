// internal/lease/gc.go
package lease

// Prune removes expired leases from lf in-place and returns the count removed.
func Prune(lf *LeaseFile) int {
	active := lf.Leases[:0]
	removed := 0
	for _, l := range lf.Leases {
		if l.IsExpired() {
			removed++
		} else {
			active = append(active, l)
		}
	}
	lf.Leases = active
	return removed
}
