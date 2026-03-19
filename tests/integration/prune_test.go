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
	runDir(t, dir, "lease", "--app", "myapp", "--service", "web")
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
