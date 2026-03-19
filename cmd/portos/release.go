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
	rootCmd.AddCommand(releaseCmd)
}

func runRelease(_ *cobra.Command, _ []string) error {
	if releaseApp == "" {
		fmt.Fprintln(os.Stderr, "error: --app is required")
		os.Exit(2)
	}
	if releaseID == "" {
		fmt.Fprintln(os.Stderr, "error: --id is required")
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
