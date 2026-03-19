// internal/lease/gc_test.go
package lease_test

import (
	"testing"
	"time"

	"github.com/saul-marquez/portos/internal/lease"
)

func expiredLease(app, id string, port int) *lease.Lease {
	exp := time.Now().Add(-time.Minute)
	return &lease.Lease{App: app, ID: id, Port: port, Permanent: false, ExpiresAt: &exp}
}

func activeLease(app, id string, port int) *lease.Lease {
	exp := time.Now().Add(time.Hour)
	return &lease.Lease{App: app, ID: id, Port: port, Permanent: false, ExpiresAt: &exp}
}

func permanentLease(app, id string, port int) *lease.Lease {
	return &lease.Lease{App: app, ID: id, Port: port, Permanent: true}
}

func TestPruneRemovesExpired(t *testing.T) {
	lf := &lease.LeaseFile{Leases: []*lease.Lease{
		expiredLease("a", "web", 3000),
		activeLease("b", "web", 3001),
		permanentLease("c", "db", 5432),
	}}
	n := lease.Prune(lf)
	if n != 1 {
		t.Errorf("pruned %d, want 1", n)
	}
	if len(lf.Leases) != 2 {
		t.Errorf("remaining %d, want 2", len(lf.Leases))
	}
}

func TestPruneNothingToRemove(t *testing.T) {
	lf := &lease.LeaseFile{Leases: []*lease.Lease{
		activeLease("a", "web", 3000),
	}}
	n := lease.Prune(lf)
	if n != 0 {
		t.Errorf("pruned %d, want 0", n)
	}
}

func TestPruneEmpty(t *testing.T) {
	lf := &lease.LeaseFile{}
	n := lease.Prune(lf)
	if n != 0 {
		t.Error("prune on empty should return 0")
	}
}
