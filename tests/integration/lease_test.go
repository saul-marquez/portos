// tests/integration/lease_test.go
package integration_test

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestLeaseBasic(t *testing.T) {
	stdout, _, code := run(t, "lease", "--app", "myapp", "--service", "web")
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
	stdout1, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--service", "web")
	stdout2, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--service", "web")
	if stdout1 != stdout2 {
		t.Errorf("second call returned %s, want %s", stdout2, stdout1)
	}
}

func TestLeaseDifferentIDs(t *testing.T) {
	dir := t.TempDir()
	s1, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--service", "web")
	s2, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--service", "db")
	if s1 == s2 {
		t.Errorf("different IDs should get different ports, both got %s", s1)
	}
}

func TestLeasePermanent(t *testing.T) {
	dir := t.TempDir()
	runDir(t, dir, "lease", "--app", "myapp", "--service", "web", "--permanent")
	// List should show permanent
	stdout, _, _ := runDir(t, dir, "list", "--plain")
	if !strings.Contains(stdout, "permanent") {
		t.Errorf("expected 'permanent' in list output, got: %s", stdout)
	}
}

func TestLeaseUpgradeToPermanent(t *testing.T) {
	dir := t.TempDir()
	p1, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--service", "web")
	p2, _, _ := runDir(t, dir, "lease", "--app", "myapp", "--service", "web", "--permanent")
	if p1 != p2 {
		t.Errorf("upgrade should return same port: %s vs %s", p1, p2)
	}
	stdout, _, _ := runDir(t, dir, "list", "--plain")
	if !strings.Contains(stdout, "permanent") {
		t.Errorf("expected permanent in list after upgrade, got: %s", stdout)
	}
}

func TestLeaseCustomTTL(t *testing.T) {
	_, _, code := run(t, "lease", "--app", "myapp", "--service", "web", "--ttl", "48h")
	if code != 0 {
		t.Errorf("expected exit 0, got %d", code)
	}
}

func TestLeaseInvalidTTL(t *testing.T) {
	_, _, code := run(t, "lease", "--app", "myapp", "--service", "web", "--ttl", "0")
	if code != 2 {
		t.Errorf("expected exit 2 for --ttl 0, got %d", code)
	}
}

func TestLeaseMissingApp(t *testing.T) {
	_, _, code := run(t, "lease", "--service", "web")
	if code != 2 {
		t.Errorf("expected exit 2 for missing --app, got %d", code)
	}
}

func TestLeaseInvalidAppName(t *testing.T) {
	_, _, code := run(t, "lease", "--app", "my app!", "--service", "web")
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

	stdout, _, code := runDir(t, dir, "lease", "--app", "myapp", "--service", "web")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	if stdout != "3777" {
		t.Errorf("expected reclaimed port 3777, got %s", stdout)
	}
}
