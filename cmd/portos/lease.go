// cmd/portos/lease.go
package main

import (
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/saul-marquez/portos/internal/config"
	"github.com/saul-marquez/portos/internal/lease"
	"github.com/saul-marquez/portos/internal/port"
	"github.com/spf13/cobra"
)

var namePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

var leaseCmd = &cobra.Command{
	Use:   "lease",
	Short: "Acquire or renew a port lease",
	RunE:  runLease,
}

var (
	leaseApp       string
	leaseService   string
	leasePermanent bool
	leaseTTL       time.Duration
)

func init() {
	leaseCmd.Flags().StringVarP(&leaseApp, "app", "a", "", "App name [a-zA-Z0-9_-], max 64 chars (required)")
	leaseCmd.Flags().StringVarP(&leaseService, "service", "s", "", "Service ID [a-zA-Z0-9_-], max 64 chars (required)")
	leaseCmd.Flags().BoolVar(&leasePermanent, "permanent", false, "No expiry")
	leaseCmd.Flags().DurationVar(&leaseTTL, "ttl", 0, "Override default TTL for this call (e.g. 48h)")
	rootCmd.AddCommand(leaseCmd)
}

func runLease(cmd *cobra.Command, _ []string) error {
	if leaseApp == "" {
		fmt.Fprintln(os.Stderr, "error: --app is required")
		os.Exit(2)
	}
	if leaseService == "" {
		fmt.Fprintln(os.Stderr, "error: --service is required")
		os.Exit(2)
	}
	if !namePattern.MatchString(leaseApp) {
		fmt.Fprintf(os.Stderr, "error: --app %q: must match [a-zA-Z0-9_-], max 64 chars\n", leaseApp)
		os.Exit(2)
	}
	if !namePattern.MatchString(leaseService) {
		fmt.Fprintf(os.Stderr, "error: --service %q: must match [a-zA-Z0-9_-], max 64 chars\n", leaseService)
		os.Exit(2)
	}
	if !leasePermanent && cmd.Flags().Changed("ttl") && leaseTTL <= 0 {
		fmt.Fprintln(os.Stderr, "error: --ttl must be > 0")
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

	ttl := cfg.DefaultTTL
	if !leasePermanent && cmd.Flags().Changed("ttl") {
		ttl = leaseTTL
	}

	store := lease.NewStore(cfg.StateDir)
	var assignedPort int
	var assignedExpiresAt time.Time

	err = store.WithLock(func() error {
		lf, err := store.Load()
		if err != nil {
			return err
		}

		// Capture previous port of this app+service before pruning.
		var prevPort int
		for _, l := range lf.Leases {
			if l.App == leaseApp && l.ID == leaseService {
				if l.IsExpired() {
					prevPort = l.Port
				}
				break
			}
		}

		if pruned := lease.Prune(lf); pruned > 0 {
			if err := store.Save(lf); err != nil {
				return err
			}
		}

		// Check for live lease.
		for _, l := range lf.Leases {
			if l.App == leaseApp && l.ID == leaseService {
				if leasePermanent && !l.Permanent {
					l.Permanent = true
					l.ExpiresAt = nil
					if err := store.Save(lf); err != nil {
						return err
					}
				} else if !leasePermanent && !l.Permanent {
					exp := time.Now().UTC().Add(ttl)
					l.ExpiresAt = &exp
					assignedExpiresAt = exp
					if err := store.Save(lf); err != nil {
						return err
					}
				}
				// permanent→permanent: skip write (no-op)
				assignedPort = l.Port
				if !leasePermanent && l.ExpiresAt != nil {
					assignedExpiresAt = *l.ExpiresAt
				}
				return nil
			}
		}

		// Try to reclaim the previous port.
		if prevPort != 0 {
			held := false
			for _, l := range lf.Leases {
				if l.Port == prevPort {
					held = true
					break
				}
			}
			if !held && !port.IsInUse(prevPort) {
				assignedPort = prevPort
				if !leasePermanent {
					assignedExpiresAt = time.Now().UTC().Add(ttl)
				}
				lf.Leases = append(lf.Leases, newLease(leaseApp, leaseService, prevPort, leasePermanent, ttl))
				return store.Save(lf)
			}
		}

		// Scan for a new port.
		p, err := port.Next(cfg.PortMin, cfg.PortMax, lf.Leases)
		if err != nil {
			return fmt.Errorf("no available ports in range %d–%d", cfg.PortMin, cfg.PortMax)
		}
		assignedPort = p
		if !leasePermanent {
			assignedExpiresAt = time.Now().UTC().Add(ttl)
		}
		lf.Leases = append(lf.Leases, newLease(leaseApp, leaseService, p, leasePermanent, ttl))
		return store.Save(lf)
	})
	if err != nil {
		errorf("%v", err)
		os.Exit(1)
	}

	fmt.Println(assignedPort)
	if leasePermanent {
		logf("leased %s/%s → %d (permanent)", leaseApp, leaseService, assignedPort)
	} else {
		logf("leased %s/%s → %d (expires %s)", leaseApp, leaseService, assignedPort, assignedExpiresAt.Local().Format("2006-01-02 15:04"))
	}
	return nil
}

func newLease(app, id string, p int, permanent bool, ttl time.Duration) *lease.Lease {
	now := time.Now().UTC()
	l := &lease.Lease{
		App:       app,
		ID:        id,
		Port:      p,
		Permanent: permanent,
		CreatedAt: now,
	}
	if !permanent {
		exp := now.Add(ttl)
		l.ExpiresAt = &exp
	}
	return l
}
