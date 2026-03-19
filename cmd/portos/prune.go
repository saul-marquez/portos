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

func plural(n int, singular, pluralForm string) string {
	if n == 1 {
		return singular
	}
	return pluralForm
}
