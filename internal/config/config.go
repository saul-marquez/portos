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
