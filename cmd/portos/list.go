// cmd/portos/list.go
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"text/tabwriter"
	"time"

	"github.com/saul-marquez/portos/internal/config"
	"github.com/saul-marquez/portos/internal/lease"
	"github.com/spf13/cobra"
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List port leases",
	RunE:  runList,
}

var (
	listJSON    bool
	listPlain   bool
	listExpired bool
)

func init() {
	listCmd.Flags().BoolVar(&listJSON, "json", false, "JSON output")
	listCmd.Flags().BoolVar(&listPlain, "plain", false, "Tab-separated output")
	listCmd.Flags().BoolVar(&listExpired, "expired", false, "Include expired leases")
	rootCmd.AddCommand(listCmd)
}

func runList(_ *cobra.Command, _ []string) error {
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
	var leases []*lease.Lease

	if err := store.WithReadLock(func() error {
		lf, err := store.Load()
		if err != nil {
			return err
		}
		leases = lf.Leases
		return nil
	}); err != nil {
		errorf("%v", err)
		os.Exit(1)
	}

	// Filter.
	filtered := leases[:0]
	for _, l := range leases {
		if !listExpired && l.IsExpired() {
			continue
		}
		filtered = append(filtered, l)
	}
	leases = filtered

	// Sort: app asc, then id asc.
	sort.Slice(leases, func(i, j int) bool {
		if leases[i].App != leases[j].App {
			return leases[i].App < leases[j].App
		}
		return leases[i].ID < leases[j].ID
	})

	switch {
	case listJSON:
		return printJSON(leases)
	case listPlain:
		return printPlain(leases)
	default:
		return printTable(leases)
	}
}

func printJSON(leases []*lease.Lease) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(leases)
}

func printPlain(leases []*lease.Lease) error {
	for _, l := range leases {
		exp := "permanent"
		if !l.Permanent && l.ExpiresAt != nil {
			exp = l.ExpiresAt.UTC().Format(time.RFC3339)
		}
		fmt.Fprintf(os.Stdout, "%s\t%s\t%d\t%s\n", l.App, l.ID, l.Port, exp)
	}
	return nil
}

func printTable(leases []*lease.Lease) error {
	if len(leases) == 0 {
		return nil
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "APP\tID\tPORT\tEXPIRES")
	for _, l := range leases {
		exp := "permanent"
		if !l.Permanent && l.ExpiresAt != nil {
			exp = l.ExpiresAt.Local().Format("2006-01-02 15:04")
			if l.IsExpired() {
				exp += " (EXPIRED)"
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\n", l.App, l.ID, l.Port, exp)
	}
	return w.Flush()
}
