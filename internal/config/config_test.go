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
