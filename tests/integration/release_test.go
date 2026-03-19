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
