// internal/lease/store.go
package lease

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
	"gopkg.in/yaml.v3"
)

// Store manages reading and writing leases.yaml with file locking.
type Store struct {
	leasePath string
	lockPath  string
}

func NewStore(dir string) *Store {
	return &Store{
		leasePath: filepath.Join(dir, "leases.yaml"),
		lockPath:  filepath.Join(dir, "leases.yaml.lock"),
	}
}

// Load reads leases.yaml. Returns an empty LeaseFile if the file does not exist.
func (s *Store) Load() (*LeaseFile, error) {
	data, err := os.ReadFile(s.leasePath)
	if os.IsNotExist(err) {
		return &LeaseFile{Leases: []*Lease{}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: read: %w", err)
	}
	var lf LeaseFile
	if err := yaml.Unmarshal(data, &lf); err != nil {
		return nil, fmt.Errorf("store: parse: %w", err)
	}
	if lf.Leases == nil {
		lf.Leases = []*Lease{}
	}
	return &lf, nil
}

// Save writes lf to leases.yaml atomically (write to .tmp then rename).
func (s *Store) Save(lf *LeaseFile) error {
	data, err := yaml.Marshal(lf)
	if err != nil {
		return fmt.Errorf("store: marshal: %w", err)
	}
	tmp := s.leasePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("store: write: %w", err)
	}
	if err := os.Rename(tmp, s.leasePath); err != nil {
		return fmt.Errorf("store: rename: %w", err)
	}
	return nil
}

// WithLock acquires an exclusive lock, calls fn, then releases.
// Times out after 5 seconds.
func (s *Store) WithLock(fn func() error) error {
	return s.withFlock(unix.LOCK_EX, fn)
}

// WithReadLock acquires a shared lock, calls fn, then releases.
func (s *Store) WithReadLock(fn func() error) error {
	return s.withFlock(unix.LOCK_SH, fn)
}

func (s *Store) withFlock(how int, fn func() error) error {
	f, err := os.OpenFile(s.lockPath, os.O_CREATE|os.O_RDWR, 0644)
	if err != nil {
		return fmt.Errorf("store: open lock: %w", err)
	}
	defer f.Close()

	if err := flockTimeout(f, how, 5*time.Second); err != nil {
		return err
	}
	defer unix.Flock(int(f.Fd()), unix.LOCK_UN) //nolint:errcheck

	return fn()
}

func flockTimeout(f *os.File, how int, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		err := unix.Flock(int(f.Fd()), how|unix.LOCK_NB)
		if err == nil {
			return nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) {
			return fmt.Errorf("store: flock: %w", err)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("store: lock timeout after %v", timeout)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
