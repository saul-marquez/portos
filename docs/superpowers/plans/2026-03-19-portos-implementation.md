# portos Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `portos`, a Go CLI tool that assigns stable, conflict-free ports to dev services via a YAML-backed lease system.

**Architecture:** Internal packages handle data concerns (config, lease model, store, gc, port probe/scan) with clean interfaces; `cmd/portos/` contains only cobra command wiring that calls into them. Integration tests build the binary via `TestMain` and exercise it end-to-end using `PORTOS_STATE_DIR` pointing to a temp dir.

**Tech Stack:** Go, cobra (CLI), gopkg.in/yaml.v3 (lease state), BurntSushi/toml (config), golang.org/x/sys/unix (Flock)

---

## File Map

| File | Responsibility |
|---|---|
| `go.mod` / `go.sum` | Module definition and deps |
| `Makefile` | Build, test, install targets |
| `internal/config/config.go` | Resolve state dir, load config.toml, validate |
| `internal/config/config_test.go` | Unit tests for config loading |
| `internal/lease/model.go` | `Lease` struct, YAML tags, `IsExpired()` |
| `internal/lease/model_test.go` | Unit tests for `IsExpired` |
| `internal/lease/store.go` | Read/write `leases.yaml`; exclusive + shared file lock with timeout |
| `internal/lease/store_test.go` | Unit tests for load/save/locking |
| `internal/lease/gc.go` | `Prune(lf)` — removes expired leases, returns count |
| `internal/lease/gc_test.go` | Unit tests for prune logic |
| `internal/port/probe.go` | `IsInUse(port int) bool` via `net.Listen` |
| `internal/port/probe_test.go` | Unit tests for probe |
| `internal/port/scan.go` | `Next(min, max, active)` — first free port in range |
| `internal/port/scan_test.go` | Unit tests for scan |
| `cmd/portos/main.go` | Root cobra command, globals (`--quiet`, `--no-color`, `--version`) |
| `cmd/portos/lease.go` | `portos lease` subcommand |
| `cmd/portos/release.go` | `portos release` subcommand |
| `cmd/portos/list.go` | `portos list` subcommand |
| `cmd/portos/prune.go` | `portos prune` / `gc` subcommand |
| `cmd/portos/completion.go` | `portos completion` subcommand |
| `tests/integration/main_test.go` | `TestMain` — builds binary into temp dir |
| `tests/integration/lease_test.go` | Integration tests for `portos lease` |
| `tests/integration/release_test.go` | Integration tests for `portos release` |
| `tests/integration/list_test.go` | Integration tests for `portos list` |
| `tests/integration/prune_test.go` | Integration tests for `portos prune` |
| `tests/integration/concurrent_test.go` | Concurrency safety test |

---

## Task 1: Project scaffolding

**Files:**
- Create: `go.mod`
- Create: `Makefile`
- Create: directories

- [ ] **Step 1: Initialise the Go module**

```bash
cd ~/src/portos
git init  # already done
go mod init github.com/saul-marquez/portos
```

- [ ] **Step 2: Add dependencies**

```bash
go get github.com/spf13/cobra@latest
go get github.com/BurntSushi/toml@latest
go get gopkg.in/yaml.v3@latest
go get golang.org/x/sys@latest
```

- [ ] **Step 3: Create directory structure**

```bash
mkdir -p cmd/portos internal/config internal/lease internal/port tests/integration
```

- [ ] **Step 4: Write Makefile**

```makefile
# Makefile
BINARY   := portos
CMD      := ./cmd/portos
INSTALL  := $(HOME)/.local/bin

VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  := -ldflags "-X 'github.com/saul-marquez/portos/cmd/portos.version=$(VERSION)'"

.PHONY: build test install lint clean

build:
	go build $(LDFLAGS) -o $(BINARY) $(CMD)

test:
	go test ./internal/...
	go test -timeout 60s ./tests/integration/...

install: build
	install -m 0755 $(BINARY) $(INSTALL)/$(BINARY)

lint:
	go vet ./...

clean:
	rm -f $(BINARY)
```

- [ ] **Step 5: Commit**

```bash
git add go.mod go.sum Makefile
git commit -m "chore: initialise go module and project structure"
```

---

## Task 2: Config package

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`

- [ ] **Step 1: Write failing tests**

```go
// internal/config/config_test.go
package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/saul-marquez/portos/internal/config"
)

func TestDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PORTOS_STATE_DIR", dir)

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PortMin != 3000 {
		t.Errorf("PortMin: got %d, want 3000", cfg.PortMin)
	}
	if cfg.PortMax != 9999 {
		t.Errorf("PortMax: got %d, want 9999", cfg.PortMax)
	}
	if cfg.DefaultTTL.Hours() != 24 {
		t.Errorf("DefaultTTL: got %v, want 24h", cfg.DefaultTTL)
	}
}

func TestConfigFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PORTOS_STATE_DIR", dir)

	toml := "port_min = 4000\nport_max = 4999\ndefault_ttl = \"48h\"\n"
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(toml), 0644); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PortMin != 4000 {
		t.Errorf("PortMin: got %d, want 4000", cfg.PortMin)
	}
	if cfg.PortMax != 4999 {
		t.Errorf("PortMax: got %d, want 4999", cfg.PortMax)
	}
	if cfg.DefaultTTL.Hours() != 48 {
		t.Errorf("DefaultTTL: got %v, want 48h", cfg.DefaultTTL)
	}
}

func TestInvalidRange(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PORTOS_STATE_DIR", dir)

	toml := "port_min = 9000\nport_max = 3000\n"
	os.WriteFile(filepath.Join(dir, "config.toml"), []byte(toml), 0644)

	_, err := config.Load()
	if err == nil {
		t.Fatal("expected error for port_min > port_max")
	}
}

func TestStateDirFromEnv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PORTOS_STATE_DIR", dir)

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.StateDir != dir {
		t.Errorf("StateDir: got %q, want %q", cfg.StateDir, dir)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/config/... -v
```

Expected: `FAIL — package not found`

- [ ] **Step 3: Write config.go**

```go
// internal/config/config.go
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

type Config struct {
	PortMin    int
	PortMax    int
	DefaultTTL time.Duration
	StateDir   string
}

func Load() (*Config, error) {
	stateDir := resolveStateDir()
	cfg := &Config{
		PortMin:    3000,
		PortMax:    9999,
		DefaultTTL: 24 * time.Hour,
		StateDir:   stateDir,
	}

	cfgPath := filepath.Join(stateDir, "config.toml")
	if _, err := os.Stat(cfgPath); err == nil {
		var raw struct {
			PortMin    int    `toml:"port_min"`
			PortMax    int    `toml:"port_max"`
			DefaultTTL string `toml:"default_ttl"`
		}
		if _, err := toml.DecodeFile(cfgPath, &raw); err != nil {
			return nil, fmt.Errorf("config: %w", err)
		}
		if raw.PortMin != 0 {
			cfg.PortMin = raw.PortMin
		}
		if raw.PortMax != 0 {
			cfg.PortMax = raw.PortMax
		}
		if raw.DefaultTTL != "" {
			d, err := time.ParseDuration(raw.DefaultTTL)
			if err != nil {
				return nil, fmt.Errorf("config: invalid default_ttl %q: %w", raw.DefaultTTL, err)
			}
			cfg.DefaultTTL = d
		}
	}

	if cfg.PortMin > cfg.PortMax {
		return nil, fmt.Errorf("config: port_min (%d) > port_max (%d)", cfg.PortMin, cfg.PortMax)
	}
	return cfg, nil
}

func EnsureStateDir(dir string) error {
	return os.MkdirAll(dir, 0755)
}

func resolveStateDir() string {
	if dir := os.Getenv("PORTOS_STATE_DIR"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".portos"
	}
	return filepath.Join(home, ".portos")
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/config/... -v
```

Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add internal/config/
git commit -m "feat: add config package with state dir resolution and toml loading"
```

---

## Task 3: Lease model

**Files:**
- Create: `internal/lease/model.go`
- Create: `internal/lease/model_test.go`

- [ ] **Step 1: Write failing tests**

```go
// internal/lease/model_test.go
package lease_test

import (
	"testing"
	"time"

	"github.com/saul-marquez/portos/internal/lease"
)

func TestIsExpired_Permanent(t *testing.T) {
	l := &lease.Lease{Permanent: true}
	if l.IsExpired() {
		t.Error("permanent lease should never be expired")
	}
}

func TestIsExpired_Future(t *testing.T) {
	exp := time.Now().Add(time.Hour)
	l := &lease.Lease{Permanent: false, ExpiresAt: &exp}
	if l.IsExpired() {
		t.Error("lease expiring in the future should not be expired")
	}
}

func TestIsExpired_Past(t *testing.T) {
	exp := time.Now().Add(-time.Minute)
	l := &lease.Lease{Permanent: false, ExpiresAt: &exp}
	if !l.IsExpired() {
		t.Error("lease with past expiry should be expired")
	}
}

func TestIsExpired_NilExpiry(t *testing.T) {
	l := &lease.Lease{Permanent: false, ExpiresAt: nil}
	if l.IsExpired() {
		t.Error("lease with nil expiry and permanent=false should not be considered expired")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/lease/... -v
```

Expected: FAIL — package not found

- [ ] **Step 3: Write model.go**

```go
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
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/lease/... -v
```

Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add internal/lease/model.go internal/lease/model_test.go
git commit -m "feat: add lease model with IsExpired logic"
```

---

## Task 4: Store (read / write / lock)

**Files:**
- Create: `internal/lease/store.go`
- Create: `internal/lease/store_test.go`

- [ ] **Step 1: Write failing tests**

```go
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
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/lease/... -v -run TestStore
```

Expected: FAIL — Store not defined

- [ ] **Step 3: Write store.go**

```go
// internal/lease/store.go
package lease

import (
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
	done := make(chan error, 1)
	go func() {
		done <- unix.Flock(int(f.Fd()), how)
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		return fmt.Errorf("store: lock timeout after %v", timeout)
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/lease/... -v -run TestStore
```

Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add internal/lease/store.go internal/lease/store_test.go
git commit -m "feat: add lease store with file lock and atomic writes"
```

---

## Task 5: GC (prune)

**Files:**
- Create: `internal/lease/gc.go`
- Create: `internal/lease/gc_test.go`

- [ ] **Step 1: Write failing tests**

```go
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
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/lease/... -v -run TestPrune
```

Expected: FAIL — Prune not defined

- [ ] **Step 3: Write gc.go**

```go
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
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/lease/... -v -run TestPrune
```

Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add internal/lease/gc.go internal/lease/gc_test.go
git commit -m "feat: add lease gc (prune expired leases)"
```

---

## Task 6: Port probe

**Files:**
- Create: `internal/port/probe.go`
- Create: `internal/port/probe_test.go`

- [ ] **Step 1: Write failing tests**

```go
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
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/port/... -v -run TestIsInUse
```

Expected: FAIL — package not found

- [ ] **Step 3: Write probe.go**

```go
// internal/port/probe.go
package port

import "fmt"
import "net"

// IsInUse returns true if port p is already bound on the local machine.
func IsInUse(p int) bool {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
	if err != nil {
		return true
	}
	ln.Close()
	return false
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/port/... -v -run TestIsInUse
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/port/probe.go internal/port/probe_test.go
git commit -m "feat: add port probe (IsInUse via net.Listen)"
```

---

## Task 7: Port scan

**Files:**
- Create: `internal/port/scan.go`
- Create: `internal/port/scan_test.go`

- [ ] **Step 1: Write failing tests**

```go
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
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/port/... -v -run TestNext
```

Expected: FAIL — Next not defined

- [ ] **Step 3: Write scan.go**

```go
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
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/port/... -v
```

Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add internal/port/scan.go internal/port/scan_test.go
git commit -m "feat: add port scanner (next free port in range)"
```

---

## Task 8: Root command

**Files:**
- Create: `cmd/portos/main.go`

No tests needed — this is pure wiring.

- [ ] **Step 1: Write main.go**

```go
// cmd/portos/main.go
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var version = "dev"

var (
	quiet   bool
	noColor bool
)

func main() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

var rootCmd = &cobra.Command{
	Use:          "portos",
	Short:        "Port lease manager for local dev services",
	SilenceUsage: true, // don't print usage on runtime errors
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&quiet, "quiet", "q", false, "Suppress informational stderr output")
	rootCmd.PersistentFlags().BoolVar(&noColor, "no-color", false, "Disable color output")
	rootCmd.Version = version
	rootCmd.SetVersionTemplate("portos {{.Version}}\n")

	cobra.OnInitialize(func() {
		if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
			noColor = true
		}
	})
}

// logf writes to stderr when not in --quiet mode.
func logf(format string, args ...any) {
	if !quiet {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}

// errorf always writes to stderr (respects --quiet=false).
func errorf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "error: "+format+"\n", args...)
}
```

- [ ] **Step 2: Verify it compiles**

```bash
go build ./cmd/portos/
```

Expected: no errors (binary produces no subcommands yet)

- [ ] **Step 3: Commit**

```bash
git add cmd/portos/main.go
git commit -m "feat: add root cobra command with global flags"
```

---

## Task 9: Integration test scaffolding

**Files:**
- Create: `tests/integration/main_test.go`
- Create: `tests/integration/helpers_test.go`

- [ ] **Step 1: Write TestMain and shared helpers**

```go
// tests/integration/main_test.go
package integration_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var portosPath string

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "portos-bin-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)

	portosPath = filepath.Join(tmp, "portos")

	// Use the full module import path so this works regardless of working directory.
	out, err := exec.Command("go", "build", "-o", portosPath, "github.com/saul-marquez/portos/cmd/portos").CombinedOutput()
	if err != nil {
		panic("build failed: " + string(out))
	}

	os.Exit(m.Run())
}
```

```go
// tests/integration/helpers_test.go
package integration_test

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// run executes portos with its own isolated state dir and returns stdout, stderr, exit code.
func run(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	dir := t.TempDir()
	cmd := exec.Command(portosPath, args...)
	cmd.Env = append(os.Environ(), "PORTOS_STATE_DIR="+dir)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	}
	return strings.TrimSpace(out.String()), strings.TrimSpace(errOut.String()), code
}

// runDir is like run but uses a shared dir across calls (for testing stateful sequences).
func runDir(t *testing.T, dir string, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(portosPath, args...)
	cmd.Env = append(os.Environ(), "PORTOS_STATE_DIR="+dir)
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	}
	return strings.TrimSpace(out.String()), strings.TrimSpace(errOut.String()), code
}
```

- [ ] **Step 2: Verify the test file compiles (build will fail since no subcommands yet)**

```bash
cd tests/integration && go test -run ^$ . 2>&1 | head -5
```

Expected: build succeeds (TestMain runs, no tests executed yet)

- [ ] **Step 3: Commit**

```bash
git add tests/integration/
git commit -m "test: add integration test scaffolding with TestMain binary build"
```

---

## Task 10: `portos lease` subcommand

**Files:**
- Create: `cmd/portos/lease.go`
- Create: `tests/integration/lease_test.go`

- [ ] **Step 1: Write failing integration tests**

```go
// tests/integration/lease_test.go
package integration_test

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestLeaseBasic(t *testing.T) {
	stdout, _, code := run(t, "lease", "--app", "myapp", "--id", "web")
	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stdout)
	}
	p, err := strconv.Atoi(stdout)
	if err != nil {
		t.Fatalf("expected integer port, got %q", stdout)
	}
	if p < 3000 || p > 9999 {
		t.Errorf("port %d out of default range [3000, 9999]", p)
	}
}

func TestLeaseIdempotent(t *testing.T) {
	dir := t.TempDir()
	stdout1, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--id", "web")
	stdout2, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--id", "web")
	if stdout1 != stdout2 {
		t.Errorf("second call returned %s, want %s", stdout2, stdout1)
	}
}

func TestLeaseDifferentIDs(t *testing.T) {
	dir := t.TempDir()
	s1, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--id", "web")
	s2, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--id", "db")
	if s1 == s2 {
		t.Errorf("different IDs should get different ports, both got %s", s1)
	}
}

func TestLeasePermanent(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "myapp", "--id", "web", "--permanent")
	// List should show permanent
	stdout, _, _ := runDir(t, dir, "list", "--plain")
	if !strings.Contains(stdout, "permanent") {
		t.Errorf("expected 'permanent' in list output, got: %s", stdout)
	}
}

func TestLeaseUpgradeToPermanent(t *testing.T) {
	dir := t.TempDir()
	p1, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--id", "web")
	p2, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--id", "web", "--permanent")
	if p1 != p2 {
		t.Errorf("upgrade should return same port: %s vs %s", p1, p2)
	}
	stdout, _, _ := runDir(t, dir, "list", "--plain")
	if !strings.Contains(stdout, "permanent") {
		t.Errorf("expected permanent in list after upgrade, got: %s", stdout)
	}
}

func TestLeaseCustomTTL(t *testing.T) {
	_, _, code := run(t, "lease", "--app", "myapp", "--id", "web", "--ttl", "48h")
	if code != 0 {
		t.Errorf("expected exit 0, got %d", code)
	}
}

func TestLeaseInvalidTTL(t *testing.T) {
	_, _, code := run(t, "lease", "--app", "myapp", "--id", "web", "--ttl", "0")
	if code != 2 {
		t.Errorf("expected exit 2 for --ttl 0, got %d", code)
	}
}

func TestLeaseMissingApp(t *testing.T) {
	_, _, code := run(t, "lease", "--id", "web")
	if code != 2 {
		t.Errorf("expected exit 2 for missing --app, got %d", code)
	}
}

func TestLeaseInvalidAppName(t *testing.T) {
	_, _, code := run(t, "lease", "--app", "my app!", "--id", "web")
	if code != 2 {
		t.Errorf("expected exit 2 for invalid --app, got %d", code)
	}
}

func TestLeaseReclaimsExpiredPort(t *testing.T) {
	dir := t.TempDir()
	// Write a leases.yaml with a past-expired lease manually
	past := "2020-01-01T00:00:00Z"
	yaml := "leases:\n- app: myapp\n  id: web\n  port: 3777\n  permanent: false\n  created_at: \"" + past + "\"\n  expires_at: \"" + past + "\"\n"
	os.WriteFile(dir+"/leases.yaml", []byte(yaml), 0644)

	stdout, _, code := runDir(t, dir, "lease", "--app", "myapp", "--id", "web")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if stdout != "3777" {
		t.Errorf("expected reclaimed port 3777, got %s", stdout)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd tests/integration && go test -v -run TestLease .
```

Expected: all FAIL (binary has no `lease` subcommand)

- [ ] **Step 3: Write lease.go**

```go
// cmd/portos/lease.go
package main

import (
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/saul-marquez/portos/internal/config"
	"github.com/saul-marquez/portos/internal/lease"
	"github.com/saul-marquez/portos/internal/port"
	"github.com/spf13/cobra"
)

var namePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

var leaseCmd = &cobra.Command{
	Use:   "lease",
	Short: "Acquire or renew a port lease",
	RunE:  runLease,
}

var (
	leaseApp       string
	leaseID        string
	leasePermanent bool
	leaseTTL       time.Duration
)

func init() {
	leaseCmd.Flags().StringVar(&leaseApp, "app", "", "App name [a-zA-Z0-9_-], max 64 chars (required)")
	leaseCmd.Flags().StringVar(&leaseID, "id", "", "Service ID [a-zA-Z0-9_-], max 64 chars (required)")
	leaseCmd.Flags().BoolVar(&leasePermanent, "permanent", false, "No expiry")
	leaseCmd.Flags().DurationVar(&leaseTTL, "ttl", 0, "Override default TTL for this call (e.g. 48h)")
	leaseCmd.MarkFlagRequired("app")
	leaseCmd.MarkFlagRequired("id")
	rootCmd.AddCommand(leaseCmd)
}

func runLease(cmd *cobra.Command, _ []string) error {
	if !namePattern.MatchString(leaseApp) {
		fmt.Fprintf(os.Stderr, "error: --app %q: must match [a-zA-Z0-9_-], max 64 chars\n", leaseApp)
		os.Exit(2)
	}
	if !namePattern.MatchString(leaseID) {
		fmt.Fprintf(os.Stderr, "error: --id %q: must match [a-zA-Z0-9_-], max 64 chars\n", leaseID)
		os.Exit(2)
	}
	if !leasePermanent && cmd.Flags().Changed("ttl") && leaseTTL <= 0 {
		fmt.Fprintln(os.Stderr, "error: --ttl must be > 0")
		os.Exit(2)
	}

	cfg, err := config.Load()
	if err != nil {
		errorf("%v", err)
		os.Exit(1)
	}
	if err := config.EnsureStateDir(cfg.StateDir); err != nil {
		errorf("create state dir: %v", err)
		os.Exit(1)
	}

	ttl := cfg.DefaultTTL
	if !leasePermanent && cmd.Flags().Changed("ttl") {
		ttl = leaseTTL
	}

	store := lease.NewStore(cfg.StateDir)
	var assignedPort int

	err = store.WithLock(func() error {
		lf, err := store.Load()
		if err != nil {
			return err
		}

		// Capture previous port of this app+id before pruning.
		var prevPort int
		for _, l := range lf.Leases {
			if l.App == leaseApp && l.ID == leaseID {
				if l.IsExpired() {
					prevPort = l.Port
				}
				break
			}
		}

		if pruned := lease.Prune(lf); pruned > 0 {
			if err := store.Save(lf); err != nil {
				return err
			}
		}

		// Check for live lease.
		for _, l := range lf.Leases {
			if l.App == leaseApp && l.ID == leaseID {
				if leasePermanent && !l.Permanent {
					l.Permanent = true
					l.ExpiresAt = nil
					if err := store.Save(lf); err != nil {
						return err
					}
				} else if !leasePermanent && !l.Permanent {
					exp := time.Now().UTC().Add(ttl)
					l.ExpiresAt = &exp
					if err := store.Save(lf); err != nil {
						return err
					}
				}
				// permanent→permanent: skip write (no-op)
				assignedPort = l.Port
				return nil
			}
		}

		// Try to reclaim the previous port.
		if prevPort != 0 {
			held := false
			for _, l := range lf.Leases {
				if l.Port == prevPort {
					held = true
					break
				}
			}
			if !held && !port.IsInUse(prevPort) {
				assignedPort = prevPort
				lf.Leases = append(lf.Leases, newLease(leaseApp, leaseID, prevPort, leasePermanent, ttl))
				return store.Save(lf)
			}
		}

		// Scan for a new port.
		p, err := port.Next(cfg.PortMin, cfg.PortMax, lf.Leases)
		if err != nil {
			return fmt.Errorf("no available ports in range %d–%d", cfg.PortMin, cfg.PortMax)
		}
		assignedPort = p
		lf.Leases = append(lf.Leases, newLease(leaseApp, leaseID, p, leasePermanent, ttl))
		return store.Save(lf)
	})
	if err != nil {
		errorf("%v", err)
		os.Exit(1)
	}

	fmt.Println(assignedPort)
	if leasePermanent {
		logf("leased %s/%s → %d (permanent)", leaseApp, leaseID, assignedPort)
	} else {
		logf("leased %s/%s → %d", leaseApp, leaseID, assignedPort)
	}
	return nil
}

func newLease(app, id string, p int, permanent bool, ttl time.Duration) *lease.Lease {
	now := time.Now().UTC()
	l := &lease.Lease{
		App:       app,
		ID:        id,
		Port:      p,
		Permanent: permanent,
		CreatedAt: now,
	}
	if !permanent {
		exp := now.Add(ttl)
		l.ExpiresAt = &exp
	}
	return l
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd tests/integration && go test -v -run TestLease .
```

Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add cmd/portos/lease.go tests/integration/lease_test.go
git commit -m "feat: add portos lease subcommand"
```

---

## Task 11: `portos release` subcommand

**Files:**
- Create: `cmd/portos/release.go`
- Create: `tests/integration/release_test.go`

- [ ] **Step 1: Write failing integration tests**

```go
// tests/integration/release_test.go
package integration_test

import (
	"testing"
)

func TestReleaseBasic(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "myapp", "--id", "web")
	_, _, code := runDir(t, dir, "release", "--app", "myapp", "--id", "web")
	if code != 0 {
		t.Errorf("expected exit 0, got %d", code)
	}
	// After release, a new lease call may get the same or different port — the
	// important thing is no error.
	_, _, code2 := runDir(t, dir, "lease", "--app", "myapp", "--id", "web")
	if code2 != 0 {
		t.Errorf("lease after release failed with exit %d", code2)
	}
}

func TestReleaseIdempotent(t *testing.T) {
	dir := t.TempDir()
	_, _, code := runDir(t, dir, "release", "--app", "nobody", "--id", "web")
	if code != 0 {
		t.Errorf("releasing non-existent lease should exit 0, got %d", code)
	}
}

func TestReleasePermanentLease(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "myapp", "--id", "db", "--permanent")
	_, _, code := runDir(t, dir, "release", "--app", "myapp", "--id", "db")
	if code != 0 {
		t.Errorf("releasing permanent lease should exit 0, got %d", code)
	}
}

func TestReleaseMissingFlags(t *testing.T) {
	_, _, code := run(t, "release", "--app", "myapp")
	if code != 2 {
		t.Errorf("missing --id should exit 2, got %d", code)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd tests/integration && go test -v -run TestRelease .
```

Expected: FAIL — `release` subcommand unknown

- [ ] **Step 3: Write release.go**

```go
// cmd/portos/release.go
package main

import (
	"fmt"
	"os"

	"github.com/saul-marquez/portos/internal/config"
	"github.com/saul-marquez/portos/internal/lease"
	"github.com/spf13/cobra"
)

var releaseCmd = &cobra.Command{
	Use:   "release",
	Short: "Release a port lease",
	RunE:  runRelease,
}

var (
	releaseApp string
	releaseID  string
)

func init() {
	releaseCmd.Flags().StringVar(&releaseApp, "app", "", "App name (required)")
	releaseCmd.Flags().StringVar(&releaseID, "id", "", "Service ID (required)")
	releaseCmd.MarkFlagRequired("app")
	releaseCmd.MarkFlagRequired("id")
	rootCmd.AddCommand(releaseCmd)
}

func runRelease(_ *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil {
		errorf("%v", err)
		os.Exit(1)
	}
	if err := config.EnsureStateDir(cfg.StateDir); err != nil {
		errorf("create state dir: %v", err)
		os.Exit(1)
	}

	store := lease.NewStore(cfg.StateDir)
	var releasedPort int

	err = store.WithLock(func() error {
		lf, err := store.Load()
		if err != nil {
			return err
		}
		updated := lf.Leases[:0]
		for _, l := range lf.Leases {
			if l.App == releaseApp && l.ID == releaseID {
				releasedPort = l.Port
				continue
			}
			updated = append(updated, l)
		}
		if releasedPort == 0 {
			return nil // nothing to remove, idempotent
		}
		lf.Leases = updated
		return store.Save(lf)
	})
	if err != nil {
		errorf("%v", err)
		os.Exit(1)
	}

	if releasedPort != 0 {
		logf("released %s/%s (port %d)", releaseApp, releaseID, releasedPort)
	}
	fmt.Fprint(os.Stdout, "") // ensure stdout is empty
	return nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd tests/integration && go test -v -run TestRelease .
```

Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add cmd/portos/release.go tests/integration/release_test.go
git commit -m "feat: add portos release subcommand"
```

---

## Task 12: `portos list` subcommand

**Files:**
- Create: `cmd/portos/list.go`
- Create: `tests/integration/list_test.go`

- [ ] **Step 1: Write failing integration tests**

```go
// tests/integration/list_test.go
package integration_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestListEmpty(t *testing.T) {
	stdout, _, code := run(t, "list")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	_ = stdout // empty is fine
}

func TestListShowsActiveLeases(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "myapp", "--id", "web")
	runDir(t, dir, "lease", "--app", "myapp", "--id", "db")

	stdout, _, _ := runDir(t, dir, "list")
	if !strings.Contains(stdout, "myapp") {
		t.Errorf("expected myapp in list output, got: %s", stdout)
	}
}

func TestListHidesExpiredByDefault(t *testing.T) {
	dir := t.TempDir()
	past := "2020-01-01T00:00:00Z"
	yaml := "leases:\n- app: old\n  id: web\n  port: 3500\n  permanent: false\n  created_at: \"" + past + "\"\n  expires_at: \"" + past + "\"\n"
	writeFile(t, dir+"/leases.yaml", yaml)

	stdout, _, _ := runDir(t, dir, "list")
	if strings.Contains(stdout, "old") {
		t.Errorf("expired lease 'old' should be hidden by default")
	}
}

func TestListExpiredFlag(t *testing.T) {
	dir := t.TempDir()
	past := "2020-01-01T00:00:00Z"
	yaml := "leases:\n- app: old\n  id: web\n  port: 3500\n  permanent: false\n  created_at: \"" + past + "\"\n  expires_at: \"" + past + "\"\n"
	writeFile(t, dir+"/leases.yaml", yaml)

	stdout, _, _ := runDir(t, dir, "list", "--expired")
	if !strings.Contains(stdout, "old") {
		t.Errorf("expired lease should appear with --expired flag")
	}
}

func TestListJSON(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "myapp", "--id", "web")

	stdout, _, code := runDir(t, dir, "list", "--json")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	var leases []map[string]any
	if err := json.Unmarshal([]byte(stdout), &leases); err != nil {
		t.Fatalf("invalid JSON: %v\noutput: %s", err, stdout)
	}
	if len(leases) != 1 {
		t.Errorf("expected 1 lease, got %d", len(leases))
	}
}

func TestListPlainSortOrder(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "zapp", "--id", "web")
	runDir(t, dir, "lease", "--app", "aapp", "--id", "web")

	stdout, _, _ := runDir(t, dir, "list", "--plain")
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected 2 lines, got: %s", stdout)
	}
	if !strings.HasPrefix(lines[0], "aapp") {
		t.Errorf("first row should be aapp (sorted), got: %s", lines[0])
	}
}

// writeFile is a test helper shared across list, prune, and other tests.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd tests/integration && go test -v -run TestList .
```

Expected: FAIL — `list` subcommand unknown

- [ ] **Step 3: Write list.go**

```go
// cmd/portos/list.go
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/saul-marquez/portos/internal/config"
	"github.com/saul-marquez/portos/internal/lease"
	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List port leases",
	RunE:  runList,
}

var (
	listJSON    bool
	listPlain   bool
	listExpired bool
)

func init() {
	listCmd.Flags().BoolVar(&listJSON, "json", false, "JSON output")
	listCmd.Flags().BoolVar(&listPlain, "plain", false, "Tab-separated output")
	listCmd.Flags().BoolVar(&listExpired, "expired", false, "Include expired leases")
	rootCmd.AddCommand(listCmd)
}

func runList(_ *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil {
		errorf("%v", err)
		os.Exit(1)
	}
	if err := config.EnsureStateDir(cfg.StateDir); err != nil {
		errorf("%v", err)
		os.Exit(1)
	}

	store := lease.NewStore(cfg.StateDir)
	var leases []*lease.Lease

	if err := store.WithReadLock(func() error {
		lf, err := store.Load()
		if err != nil {
			return err
		}
		leases = lf.Leases
		return nil
	}); err != nil {
		errorf("%v", err)
		os.Exit(1)
	}

	// Filter.
	filtered := leases[:0]
	for _, l := range leases {
		if !listExpired && l.IsExpired() {
			continue
		}
		filtered = append(filtered, l)
	}
	leases = filtered

	// Sort: app asc, then id asc.
	sort.Slice(leases, func(i, j int) bool {
		if leases[i].App != leases[j].App {
			return leases[i].App < leases[j].App
		}
		return leases[i].ID < leases[j].ID
	})

	switch {
	case listJSON:
		return printJSON(leases)
	case listPlain:
		return printPlain(leases)
	default:
		return printTable(leases)
	}
}

func printJSON(leases []*lease.Lease) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(leases)
}

func printPlain(leases []*lease.Lease) error {
	for _, l := range leases {
		exp := "permanent"
		if !l.Permanent && l.ExpiresAt != nil {
			exp = l.ExpiresAt.UTC().Format(time.RFC3339)
		}
		fmt.Fprintf(os.Stdout, "%s\t%s\t%d\t%s\n", l.App, l.ID, l.Port, exp)
	}
	return nil
}

func printTable(leases []*lease.Lease) error {
	if len(leases) == 0 {
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "APP\tID\tPORT\tEXPIRES")
	for _, l := range leases {
		exp := "permanent"
		if !l.Permanent && l.ExpiresAt != nil {
			exp = l.ExpiresAt.Local().Format("2006-01-02 15:04")
			if l.IsExpired() {
				exp += " (EXPIRED)"
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", l.App, l.ID, l.Port, exp)
	}
	return w.Flush()
}
```

- [ ] **Step 4: Fix the writeFile helper in list_test.go** — replace the placeholder with a proper import and implementation:

```go
// Replace the writeFile function in list_test.go with:
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
```

- [ ] **Step 5: Run tests to verify they pass**

```bash
cd tests/integration && go test -v -run TestList .
```

Expected: all PASS

- [ ] **Step 6: Commit**

```bash
git add cmd/portos/list.go tests/integration/list_test.go
git commit -m "feat: add portos list subcommand with json/plain/expired flags"
```

---

## Task 13: `portos prune` subcommand

**Files:**
- Create: `cmd/portos/prune.go`
- Create: `tests/integration/prune_test.go`

- [ ] **Step 1: Write failing integration tests**

```go
// tests/integration/prune_test.go
package integration_test

import (
	"strings"
	"testing"
)

func TestPruneRemovesExpired(t *testing.T) {
	dir := t.TempDir()
	past := "2020-01-01T00:00:00Z"
	yaml := "leases:\n- app: old\n  id: web\n  port: 3500\n  permanent: false\n  created_at: \"" + past + "\"\n  expires_at: \"" + past + "\"\n"
	writeFile(t, dir+"/leases.yaml", yaml)

	_, _, code := runDir(t, dir, "prune")
	if code != 0 {
		t.Errorf("expected exit 0, got %d", code)
	}

	stdout, _, _ := runDir(t, dir, "list", "--expired")
	if strings.Contains(stdout, "old") {
		t.Errorf("expired lease should be gone after prune")
	}
}

func TestPruneIdempotent(t *testing.T) {
	dir := t.TempDir()
	_, _, code := runDir(t, dir, "prune")
	if code != 0 {
		t.Errorf("prune on empty state should exit 0, got %d", code)
	}
	_, _, code2 := runDir(t, dir, "prune")
	if code2 != 0 {
		t.Errorf("second prune should exit 0, got %d", code2)
	}
}

func TestPruneKeepsActive(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "myapp", "--id", "web")
	runDir(t, dir, "prune")

	stdout, _, _ := runDir(t, dir, "list")
	if !strings.Contains(stdout, "myapp") {
		t.Errorf("active lease should survive prune")
	}
}

func TestPruneGCAlias(t *testing.T) {
	_, _, code := run(t, "gc")
	if code != 0 {
		t.Errorf("gc alias should exit 0, got %d", code)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd tests/integration && go test -v -run TestPrune .
```

Expected: FAIL — `prune` subcommand unknown

- [ ] **Step 3: Write prune.go**

```go
// cmd/portos/prune.go
package main

import (
	"fmt"
	"os"

	"github.com/saul-marquez/portos/internal/config"
	"github.com/saul-marquez/portos/internal/lease"
	"github.com/spf13/cobra"
)

var pruneCmd = &cobra.Command{
	Use:     "prune",
	Aliases: []string{"gc"},
	Short:   "Remove expired leases",
	RunE:    runPrune,
}

func init() {
	rootCmd.AddCommand(pruneCmd)
}

func runPrune(_ *cobra.Command, _ []string) error {
	cfg, err := config.Load()
	if err != nil {
		errorf("%v", err)
		os.Exit(1)
	}
	if err := config.EnsureStateDir(cfg.StateDir); err != nil {
		errorf("%v", err)
		os.Exit(1)
	}

	store := lease.NewStore(cfg.StateDir)
	var pruned int

	if err := store.WithLock(func() error {
		lf, err := store.Load()
		if err != nil {
			return err
		}
		pruned = lease.Prune(lf)
		if pruned > 0 {
			return store.Save(lf)
		}
		return nil
	}); err != nil {
		errorf("%v", err)
		os.Exit(1)
	}

	if pruned > 0 {
		logf("pruned %d expired %s", pruned, plural(pruned, "lease", "leases"))
	}
	fmt.Fprint(os.Stdout, "") // stdout always empty
	return nil
}

func plural(n int, singular, plural string) string {
	if n == 1 {
		return singular
	}
	return plural
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd tests/integration && go test -v -run TestPrune .
```

Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add cmd/portos/prune.go tests/integration/prune_test.go
git commit -m "feat: add portos prune subcommand (gc alias)"
```

---

## Task 14: `portos completion` subcommand

**Files:**
- Create: `cmd/portos/completion.go`

- [ ] **Step 1: Write completion.go**

Cobra generates completion scripts natively. We wrap it to restrict to supported shells and produce exit `2` for invalid input.

```go
// cmd/portos/completion.go
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var completionCmd = &cobra.Command{
	Use:       "completion <shell>",
	Short:     "Generate shell completion script",
	Args:      cobra.ExactArgs(1),
	ValidArgs: []string{"bash", "zsh", "fish"},
	RunE:      runCompletion,
}

func init() {
	rootCmd.AddCommand(completionCmd)
}

func runCompletion(_ *cobra.Command, args []string) error {
	shell := args[0]
	var err error
	switch shell {
	case "bash":
		err = rootCmd.GenBashCompletion(os.Stdout)
	case "zsh":
		err = rootCmd.GenZshCompletion(os.Stdout)
	case "fish":
		err = rootCmd.GenFishCompletion(os.Stdout, true)
	default:
		fmt.Fprintf(os.Stderr, "error: unsupported shell %q; supported: bash, zsh, fish\n", shell)
		os.Exit(2)
	}
	if err != nil {
		errorf("completion: %v", err)
		os.Exit(1)
	}
	return nil
}
```

- [ ] **Step 2: Verify completion works**

```bash
make build
./portos completion zsh | head -5
./portos completion powershell; echo "exit: $?"
```

Expected: zsh script printed; `powershell` exits `2`

- [ ] **Step 3: Commit**

```bash
git add cmd/portos/completion.go
git commit -m "feat: add portos completion subcommand (bash/zsh/fish)"
```

---

## Task 15: Concurrency safety test

**Files:**
- Create: `tests/integration/concurrent_test.go`

- [ ] **Step 1: Write the concurrency test**

```go
// tests/integration/concurrent_test.go
package integration_test

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentLease_NoDuplicatePorts(t *testing.T) {
	dir := t.TempDir()
	n := 10 // launch 10 concurrent lease requests

	results := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			cmd := exec.Command(portosPath,
				"lease",
				"--app", "concurrent",
				"--id", strconv.Itoa(i),
			)
			cmd.Env = append(os.Environ(), "PORTOS_STATE_DIR="+dir)
			out, err := cmd.Output()
			errs[i] = err
			results[i] = strings.TrimSpace(string(out))
		}()
	}
	wg.Wait()

	seen := make(map[string]int)
	for i, r := range results {
		if errs[i] != nil {
			t.Errorf("goroutine %d: error: %v", i, errs[i])
			continue
		}
		if _, err := strconv.Atoi(r); err != nil {
			t.Errorf("goroutine %d: expected integer port, got %q", i, r)
			continue
		}
		if prev, ok := seen[r]; ok {
			t.Errorf("duplicate port %s assigned to goroutines %d and %d", r, prev, i)
		}
		seen[r] = i
	}
}
```

- [ ] **Step 2: Run the concurrency test**

```bash
cd tests/integration && go test -v -run TestConcurrent -count=5 .
```

Expected: PASS consistently across 5 runs (no duplicate port assignments)

- [ ] **Step 3: Commit**

```bash
git add tests/integration/concurrent_test.go
git commit -m "test: add concurrency safety test for portos lease"
```

---

## Task 16: Full test run + build + install

- [ ] **Step 1: Run all unit tests**

```bash
go test ./internal/... -v
```

Expected: all PASS

- [ ] **Step 2: Run all integration tests**

```bash
go test -v -timeout 60s ./tests/integration/...
```

Expected: all PASS

- [ ] **Step 3: Build release binary**

```bash
make build
./portos --version
```

Expected: `portos dev` (or tagged version if on a git tag)

- [ ] **Step 4: Smoke test**

```bash
PORT=$(./portos lease --app smoketest --id web)
echo "Got port: $PORT"
./portos list
./portos release --app smoketest --id web
./portos list
```

Expected: port in `[3000, 9999]`, listed then gone after release

- [ ] **Step 5: Install**

```bash
make install
which portos
portos --version
```

Expected: `~/.local/bin/portos` found, version printed

- [ ] **Step 6: Final commit**

```bash
git add .
git commit -m "chore: verified full test suite passes, binary builds and installs"
```
