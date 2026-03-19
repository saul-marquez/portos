// internal/lease/store_test.go
package lease_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/saul-marquez/portos/internal/lease"
)

func newStore(t *testing.T) (*lease.Store, string) {
	t.Helper()
	dir := t.TempDir()
	return lease.NewStore(dir), dir
}

func TestStoreLoadEmpty(t *testing.T) {
	s, _ := newStore(t)
	lf, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(lf.Leases) != 0 {
		t.Errorf("expected 0 leases, got %d", len(lf.Leases))
	}
}

func TestStoreSaveAndLoad(t *testing.T) {
	s, _ := newStore(t)
	exp := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	lf := &lease.LeaseFile{
		Leases: []*lease.Lease{
			{App: "myapp", ID: "web", Port: 3001, Permanent: false, CreatedAt: time.Now().UTC(), ExpiresAt: &exp},
		},
	}
	if err := s.WithLock(func() error { return s.Save(lf) }); err != nil {
		t.Fatal(err)
	}

	lf2, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(lf2.Leases) != 1 {
		t.Fatalf("expected 1 lease, got %d", len(lf2.Leases))
	}
	if lf2.Leases[0].Port != 3001 {
		t.Errorf("port: got %d, want 3001", lf2.Leases[0].Port)
	}
}

func TestStorePermanentLease(t *testing.T) {
	s, _ := newStore(t)
	lf := &lease.LeaseFile{
		Leases: []*lease.Lease{
			{App: "myapp", ID: "db", Port: 5432, Permanent: true, CreatedAt: time.Now().UTC(), ExpiresAt: nil},
		},
	}
	if err := s.WithLock(func() error { return s.Save(lf) }); err != nil {
		t.Fatal(err)
	}
	lf2, _ := s.Load()
	if lf2.Leases[0].ExpiresAt != nil {
		t.Error("permanent lease should have nil ExpiresAt after round-trip")
	}
}

func TestStoreLockFileCreated(t *testing.T) {
	s, dir := newStore(t)
	s.WithLock(func() error { return nil })
	if _, err := os.Stat(filepath.Join(dir, "leases.yaml.lock")); err != nil {
		t.Error("lock file should exist after WithLock call")
	}
}
