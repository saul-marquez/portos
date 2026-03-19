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
	runDir(t, dir, "lease", "--app", "myapp", "--service", "web")
	runDir(t, dir, "lease", "--app", "myapp", "--service", "db")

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
	runDir(t, dir, "lease", "--app", "myapp", "--service", "web")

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
	runDir(t, dir, "lease", "--app", "zapp", "--service", "web")
	runDir(t, dir, "lease", "--app", "aapp", "--service", "web")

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
