// tests/integration/release_test.go
package integration_test

import (
	"strings"
	"testing"
)

func TestReleaseBasic(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "myapp", "--service", "web")
	_, _, code := runDir(t, dir, "release", "--app", "myapp", "--service", "web")
	if code != 0 {
		t.Errorf("expected exit 0, got %d", code)
	}
	// After release, a new lease call may get the same or different port — the
	// important thing is no error.
	_, _, code2 := runDir(t, dir, "lease", "--app", "myapp", "--service", "web")
	if code2 != 0 {
		t.Errorf("lease after release failed with exit %d", code2)
	}
}

func TestReleaseIdempotent(t *testing.T) {
	dir := t.TempDir()
	_, _, code := runDir(t, dir, "release", "--app", "nobody", "--service", "web")
	if code != 0 {
		t.Errorf("releasing non-existent lease should exit 0, got %d", code)
	}
}

func TestReleasePermanentLease(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "myapp", "--service", "db", "--permanent")
	_, _, code := runDir(t, dir, "release", "--app", "myapp", "--service", "db")
	if code != 0 {
		t.Errorf("releasing permanent lease should exit 0, got %d", code)
	}
}

func TestReleaseMissingApp(t *testing.T) {
	_, _, code := run(t, "release")
	if code != 2 {
		t.Errorf("missing --app should exit 2, got %d", code)
	}
}

func TestReleaseAllServicesForApp(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "myapp", "--service", "web")
	runDir(t, dir, "lease", "--app", "myapp", "--service", "api")
	runDir(t, dir, "lease", "--app", "otherapp", "--service", "web")

	_, _, code := runDir(t, dir, "release", "--app", "myapp")
	if code != 0 {
		t.Errorf("expected exit 0, got %d", code)
	}

	stdout, _, _ := runDir(t, dir, "list", "--plain")
	if strings.Contains(stdout, "myapp") {
		t.Errorf("myapp leases should all be gone, got: %s", stdout)
	}
	if !strings.Contains(stdout, "otherapp") {
		t.Errorf("otherapp lease should still exist, got: %s", stdout)
	}
}
