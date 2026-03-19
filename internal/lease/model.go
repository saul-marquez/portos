// internal/lease/model.go
package lease

import "time"

// Lease represents a single port reservation.
type Lease struct {
	App       string     `yaml:"app"`
	ID        string     `yaml:"id"`
	Port      int        `yaml:"port"`
	Permanent bool       `yaml:"permanent"`
	CreatedAt time.Time  `yaml:"created_at"`
	ExpiresAt *time.Time `yaml:"expires_at"` // nil for permanent leases
}

// IsExpired returns true when the lease has passed its expiry time.
// Permanent leases never expire.
func (l *Lease) IsExpired() bool {
	if l.Permanent || l.ExpiresAt == nil {
		return false
	}
	return time.Now().After(*l.ExpiresAt)
}

// LeaseFile is the top-level YAML document.
type LeaseFile struct {
	Leases []*Lease `yaml:"leases"`
}
