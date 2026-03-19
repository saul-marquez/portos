# portos — Design Spec

**Date:** 2026-03-19
**Status:** Approved

## Overview

`portos` is a Go CLI tool that acts as a port lease manager for a local dev machine. It assigns stable, conflict-free ports to dev services, replacing the manual `~/src/PORTS.local.md` registry.

## Goals

- Apps request a port with `portos lease --app <name> --id <id>` and get a port number on stdout.
- Same `app+id` pair always gets the same port (sticky assignment), unless the port is in use.
- Leases expire after 24h by default; `--permanent` leases never expire.
- Checks the port is not in use (socket probe) before assigning.
- Fails immediately (no blocking) if the port range is exhausted.
- State stored in `~/.portos/` — a single source of truth replacing `PORTS.local.md`.

## Non-Goals

- Multi-machine or networked port coordination.
- Port forwarding or proxying.
- Process lifecycle management (starting/stopping services).

## Architecture

### State: JSON file + advisory file lock

- `~/.portos/leases.json` — all lease records.
- `~/.portos/leases.json.lock` — advisory lock file; held for the duration of any write operation.
- `~/.portos/config.toml` — user configuration.

The state directory is **auto-created** (`mkdir -p`) on first use if it does not exist. This applies to both `~/.portos/` and any `PORTOS_STATE_DIR` path.

File locking (via `golang.org/x/sys/unix.Flock`) prevents concurrent `portos` invocations from corrupting state. Lock acquisition times out after **5 seconds**; if the lock is not acquired within that window, portos exits with code `1` and a message on stderr. The lock is always released via `defer` on all exit paths, including errors. CGO-free. Human-readable and easy to inspect or back up.

**Supported platforms:** Linux and macOS. Windows is not supported (`unix.Flock` is unavailable on Windows).

### Data Model

```json
{
  "leases": [
    {
      "app": "doctor-boe",
      "id": "web",
      "port": 3003,
      "permanent": false,
      "created_at": "2026-03-19T10:00:00Z",
      "expires_at": "2026-03-20T10:00:00Z"
    },
    {
      "app": "doctor-boe",
      "id": "db",
      "port": 5434,
      "permanent": true,
      "created_at": "2026-03-19T10:00:00Z",
      "expires_at": null
    }
  ]
}
```

Fields:
- `app` — app name (e.g. `doctor-boe`)
- `id` — service identifier within the app (e.g. `web`, `db`, `api`)
- `port` — assigned port number
- `permanent` — if true, `expires_at` is ignored and the lease never auto-expires
- `created_at` — ISO 8601 UTC
- `expires_at` — ISO 8601 UTC for expiring leases; JSON `null` (field present, value null) for permanent leases

A lease is considered **expired** when `permanent` is false and the current time is past `expires_at`.

### Config

`~/.portos/config.toml` is loaded from the resolved state dir. If the file is absent, all values fall back silently to hardcoded defaults:

```toml
port_min = 3000
port_max = 9999
default_ttl = "24h"
```

Config validation at startup: if `port_min > port_max`, exit `1` with an error on stderr before any command runs.

### `PORTOS_STATE_DIR`

Setting `PORTOS_STATE_DIR` relocates **both** `leases.json` and `config.toml` to the specified directory. `~/.portos/config.toml` is not read when this env var is set. This allows full isolation in CI.

**State directory resolution (high → low):** `PORTOS_STATE_DIR` env var → `~/.portos/`

**Config value resolution:** config values (`port_min`, `port_max`, `default_ttl`) come only from `config.toml` in the resolved state dir; no flags override them (except `--ttl` on `portos lease`, which overrides `default_ttl` for a single call only).

## CLI Surface

### USAGE

```
portos [global flags] <subcommand> [flags]
```

### Global Flags

`--version` is only recognized at the root level (`portos --version`). It is not available on subcommands.

```
-h, --help        Show help
    --version     Print version to stdout, format: `portos 0.1.0`
                  Version injected at build time via:
                  `-ldflags "-X 'github.com/saul-marquez/portos/cmd/portos.version=0.1.0'"`
                  (package path matches wherever the `version` var is declared in main.go)
-q, --quiet       Suppress informational stderr output (errors still show)
    --no-color    Disable color (also: NO_COLOR env var, TERM=dumb)
```

### Subcommands

#### `portos lease`

```
portos lease --app <name> --id <id> [--permanent] [--ttl <duration>]
```

| Flag | Type | Required | Notes |
|---|---|---|---|
| `--app` | string | yes | App name. Pattern: `[a-zA-Z0-9_-]+`, max 64 chars |
| `--id` | string | yes | Service ID within app. Same pattern/limit as `--app` |
| `--permanent` | bool | no | No expiry. Overrides `--ttl` if both are given |
| `--ttl` | duration | no | Override `default_ttl` for this call (e.g. `--ttl 48h`). Must be > 0; `--ttl 0` or negative → exit `2`. Validated only when `--permanent` is absent — if `--permanent` is set, `--ttl` is silently ignored before validation. |

Missing or invalid `--app`/`--id` → exit `2` with usage message on stderr.

**Algorithm:**
1. Resolve state dir; auto-create if missing. Load and validate config.
2. Acquire file lock (timeout 5s).
3. Load leases. **Before pruning**, capture the previous port of the `app+id` pair if it exists (needed for reclaim in step 5). Then prune all expired leases from **all** `app+id` pairs (their ports re-enter the available pool immediately). If any leases were pruned, write state to disk.
4. If `app+id` has a live lease (was not pruned in step 3):
   - If `--permanent` is set and lease is not yet permanent → upgrade: set `permanent=true`, `expires_at=null`. Write state.
   - If `--permanent` is absent and lease is already permanent → no-op; **skip write**.
   - If `--permanent` is absent and `--ttl` is set → renew `expires_at` to `now + ttl_flag`.  Write state.
   - Otherwise → renew `expires_at` to `now + default_ttl` (always resets the window, regardless of remaining time). Write state. This means repeated calls always produce a disk write; this is intentional.
   - Print port to stdout. Release lock. Exit `0`.
5. If `app+id` had an expired lease (captured previous port in step 3) → attempt to reclaim that port:
   - Reclaim succeeds if: (a) no other **active** lease (any `app+id`) holds that port number, **and** (b) `port.IsInUse(p)` returns false.
   - If reclaim succeeds → assign, write state, release lock. Print port and exit `0`.
   - If reclaim fails → fall through to scan.
6. Scan `[port_min, port_max]` in ascending order; for each candidate, skip if any active lease holds it **or** `port.IsInUse(p)` is true (`net.Listen("tcp", ":p")`, immediately closes on success).
7. Assign first available port; write state; release lock.
   **Note:** There is an inherent TOCTOU window between the socket probe and the lease write; another process could bind the probed port in that gap. This is acceptable for local dev use.
8. **stdout:** bare integer port number: `3002`
9. **stderr:** `leased doctor-boe/web → 3002 (expires 2026-03-20 14:32)` or `(permanent)` (suppressed with `-q`).

**Errors:**
- No ports available in `[port_min, port_max]` → stderr: `error: no available ports in range 3000–9999` + exit `1`.
- IO error → stderr: descriptive message + exit `1`.

#### `portos release`

```
portos release --app <name> --id <id>
```

Removes the lease for `app+id` immediately, regardless of whether it is permanent or expiring. No extra flag required for permanent leases. Idempotent — no error if lease not found. **Does not prune other expired leases** — that is the job of `prune` or `lease`.

Missing `--app` or `--id` → exit `2` with usage message on stderr. IO error → exit `1`.

Acquires the file lock (same as `lease`).

- **stdout:** nothing
- **stderr:** `released doctor-boe/web (port 3002)` (suppressed with `-q`; silent if lease was not found)

#### `portos list`

```
portos list [--json] [--plain] [--expired]
```

By default, **expired leases are hidden**. Use `--expired` to include them. `--expired` applies to all output formats (`--json`, `--plain`, and default table).

All output (table, `--plain`, `--json`) goes to **stdout**. `portos list` never writes to stderr in normal operation; `-q` has no effect on it.

`portos list` acquires a **shared read lock** (`LOCK_SH`) before reading `leases.json` to avoid observing a partial write from a concurrent `portos lease`.

Rows are sorted by `app` ascending, then `id` ascending. This order is stable and guaranteed across all output formats.

| Flag | Notes |
|---|---|
| `--json` | Structured JSON to stdout |
| `--plain` | Tab-separated stable output for scripting |
| `--expired` | Include expired leases in output (combines with all formats) |

**Default human output (TTY, active leases only):**
```
APP           ID        PORT   EXPIRES
doctor-boe    web       3003   2026-03-20 14:32
doctor-boe    db        5434   permanent
```

**`--expired` example:**
```
APP           ID        PORT   EXPIRES
doctor-boe    web       3003   2026-03-20 14:32
doctor-boe    db        5434   permanent
secondbrain   web       3000   2026-03-20 09:11 (EXPIRED)
```

**`--plain`** (tab-separated; columns always in this order: `app`, `id`, `port`, `expires_at`; order is guaranteed stable; for expired leases the `expires_at` column shows the raw ISO 8601 timestamp with no additional marker — use `--json` if you need to detect expiry programmatically; the character set restriction on `--app`/`--id` ensures values are always safe as tab-separated columns):
```
doctor-boe	web	3003	2026-03-20T14:32:00Z
doctor-boe	db	5434	permanent
```

**`--json`** (field names match the data model; `expires_at` is `null` for permanent leases):
```json
[
  {"app":"doctor-boe","id":"web","port":3003,"permanent":false,"created_at":"2026-03-19T10:00:00Z","expires_at":"2026-03-20T14:32:00Z"},
  {"app":"doctor-boe","id":"db","port":5434,"permanent":true,"created_at":"2026-03-19T10:00:00Z","expires_at":null}
]
```

#### `portos prune`

Remove all expired leases. `gc` accepted as alias. Acquires the exclusive file lock (same as `lease`/`release`).

- **stdout:** nothing.
- **stderr:** `pruned 2 expired leases` (silent if 0, suppressed with `-q`).
- No `--json` or structured output. Use `portos list --expired --json` before pruning if a programmatic count is needed.
- Idempotent. Always exits `0`, even when no leases are pruned.

#### `portos completion`

```
portos completion <shell>   # bash | zsh | fish
```

Prints shell completion script to stdout. Unsupported shell name → exit `2` with usage message on stderr.

```bash
portos completion zsh > ~/.zsh/completions/_portos
```

### Exit Codes

| Code | Meaning |
|---|---|
| `0` | Success |
| `1` | Runtime error (no port available, IO error, lock timeout after 5s, config invalid) |
| `2` | Invalid usage (missing required flag, bad value, unsupported shell) |

### Environment Variables

| Var | Purpose |
|---|---|
| `PORTOS_STATE_DIR` | Override `~/.portos/` — relocates both `leases.json` and `config.toml` |
| `NO_COLOR` | Disable color output |
| `TERM` | `TERM=dumb` disables color output (same effect as `--no-color`) |

## Example Invocations

```bash
# Typical Makefile usage — PORT is the only thing on stdout
PORT=$(portos lease --app doctor-boe --id web)

# Permanent lease
PORT=$(portos lease --app secondbrain --id postgres --permanent)

# Idempotent: same port returned on repeated calls
portos lease --app checkin --id api   # → 3002
portos lease --app checkin --id api   # → 3002 (renewed)

# Upgrade an existing lease to permanent
portos lease --app checkin --id api --permanent   # → 3002 (now permanent)

# Custom TTL for this call only
PORT=$(portos lease --app myapp --id worker --ttl 48h)

# Script-friendly: quiet + plain
portos list --plain --quiet | awk '{print $1, $3}'

# JSON + jq (includes permanent leases, expires_at is null for those)
portos list --json | jq '.[] | select(.app == "doctor-boe")'

# Show all leases including expired, as JSON
portos list --expired --json

# Release on teardown (works for permanent leases too, no extra flag)
portos release --app checkin --id api

# CI: fully isolated state
PORTOS_STATE_DIR=/tmp/ci-ports portos lease --app myapp --id web

# Install zsh completion
portos completion zsh > ~/.zsh/completions/_portos

# Clean up stale leases
portos prune
```

## File Layout

```
~/src/portos/
  cmd/portos/
    main.go          # entry point
    lease.go         # portos lease subcommand
    release.go       # portos release subcommand
    list.go          # portos list subcommand
    prune.go         # portos prune / gc subcommand
    completion.go    # portos completion subcommand
  internal/
    lease/
      store.go       # read/write leases.json with file lock
      model.go       # Lease struct, JSON marshaling
      gc.go          # prune expired leases
    port/
      probe.go       # IsInUse(port int) bool — net.Listen probe
      scan.go        # find next available port in range
    config/
      config.go      # load config.toml, apply defaults, resolve state dir, validate
  go.mod
  go.sum
  Makefile
```

## Dependencies

- `github.com/spf13/cobra` — subcommand routing, flag parsing, completion generation
- `github.com/BurntSushi/toml` — config parsing
- `golang.org/x/sys/unix` — `Flock` for file locking
- Standard library only for everything else (`encoding/json`, `net`, `time`, `os`)

All CGO-free. Single static binary.

## Testing Strategy

- Unit tests for `store.go` (read/write/prune, lock timeout, expired-lease reclaim ordering), `scan.go` (port selection logic, range exhaustion), `config.go` (defaults when file absent, `port_min > port_max` validation, `PORTOS_STATE_DIR` resolution).
- Integration tests using `PORTOS_STATE_DIR` pointed at a temp dir — no mocking of the file system.
- Port probe tests (`probe.go`): bind a random port with `net.Listen`, verify `IsInUse` returns true; close it, verify false.
- Concurrency test: launch two separate `exec.Command("portos", "lease", ...)` processes simultaneously; verify no duplicate port assignment and both exit `0` with different ports.
