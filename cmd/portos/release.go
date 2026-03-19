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
	releaseApp     string
	releaseService string
)

func init() {
	releaseCmd.Flags().StringVarP(&releaseApp, "app", "a", "", "App name (required)")
	releaseCmd.Flags().StringVarP(&releaseService, "service", "s", "", "Service ID (optional; omit to release all services for the app)")
	rootCmd.AddCommand(releaseCmd)
}

type releasedEntry struct {
	id   string
	port int
}

func runRelease(_ *cobra.Command, _ []string) error {
	if releaseApp == "" {
		fmt.Fprintln(os.Stderr, "error: --app is required")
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

	store := lease.NewStore(cfg.StateDir)
	var released []releasedEntry

	err = store.WithLock(func() error {
		lf, err := store.Load()
		if err != nil {
			return err
		}
		updated := lf.Leases[:0]
		for _, l := range lf.Leases {
			match := l.App == releaseApp && (releaseService == "" || l.ID == releaseService)
			if match {
				released = append(released, releasedEntry{id: l.ID, port: l.Port})
				continue
			}
			updated = append(updated, l)
		}
		if len(released) == 0 {
			return nil // nothing to remove, idempotent
		}
		lf.Leases = updated
		return store.Save(lf)
	})
	if err != nil {
		errorf("%v", err)
		os.Exit(1)
	}

	for _, r := range released {
		logf("released %s/%s (port %d)", releaseApp, r.id, r.port)
	}
	fmt.Fprint(os.Stdout, "") // ensure stdout is empty
	return nil
}
