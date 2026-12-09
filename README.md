# yggsync

Generic two-way sync quietly corrupts a live Markdown vault on a network share. Rename a folder on
your phone while your laptop sleeps and you wake up to `.conflict2` duplicates, or notes that
simply vanished. One of these setups once failed silently every three hours for ten weeks before
anyone noticed.

yggsync is a single-binary sync engine in Go (no `rclone` underneath) that refuses that model.
Plain media copies and live working copies are different jobs, and the working-copy job reconciles
every path three ways against a ledger that lives on the hub itself:

```mermaid
flowchart LR
    L[(.yggsync ledger<br/>on hub)] --- A
    L --- C
    A[Local worktree] -->|per-path 3-way| E{changed<br/>where?}
    C[Central hub] -->|per-path 3-way| E
    E -->|one side| F[copy / delete]
    E -->|both, mergeable| G[diff3 merge -> both]
    E -->|both, conflict| H[.mergefail sidecar<br/>+ CONFLICTS.md]
```

- A rename is matched by content: a delete plus an add, never a conflict.
- Edits on both sides get a line-based `diff3` merge.
- A genuine conflict keeps the hub version live and saves yours beside it as
  `<name>.mergefail.<UTC-timestamp>`, writes `CONFLICTS.md` and exits non-zero. One bad file
  never blocks the rest of the vault, and nothing is silently overwritten.
- A run that would delete a large share of the hub (an emptied or misconfigured local tree) aborts
  unless you pass `-allow-mass-delete`.

The ledger, its blob store, tombstones and per-client cursors live under `<remote>/.yggsync/`, so
history travels with the vault and survives a client being wiped. The design and the outage that
forced it are in [ADR-001](docs/adr-001-hub-authoritative-ledger.md).

## Start using it

Build it (or fetch a release through [yggclient](https://github.com/yggdrasilhq/yggclient)):

```bash
go build ./cmd/yggsync
```

Copy [ygg_sync.example.toml](ygg_sync.example.toml) to `~/.config/ygg_sync.toml`, then take the
first run slowly:

```bash
export SAMBA_PASSWORD='your-password'
yggsync -config ~/.config/ygg_sync.toml -list                      # what jobs exist
yggsync -config ~/.config/ygg_sync.toml -jobs screenshots -dry-run # a small file job
yggsync obsidian -config ~/.config/ygg_sync.toml -dry-run          # the planned pulls and pushes
```

A worktree job needs no initialisation: on first contact with an empty hub it seeds the ledger,
an empty local side pulls everything, and a reset client re-pulls instead of proposing to delete
hub files.

## What it syncs

| Job type | What it does |
|---|---|
| `copy` | Copy local files to the destination |
| `sync` | Mirror local files and delete remote files missing locally |
| `retained_copy` | Copy, then prune local files only after the remote confirms them |
| `worktree` | A local working copy against a central hub, as above (`bisync` is a legacy alias) |

Targets are SMB shares (`type = "smb"`) or plain local paths (`type = "local"`), named or given as
an absolute path.

## Where to go next

- [docs/operator-manual.md](docs/operator-manual.md): every field you edit, config patterns,
  filters, troubleshooting, the CLI reference and cross-builds.
- [docs/adr-001-hub-authoritative-ledger.md](docs/adr-001-hub-authoritative-ledger.md) and
  [docs/migration-ledger-cutover.md](docs/migration-ledger-cutover.md): the worktree design and
  moving onto it.
- [yggclient](https://github.com/yggdrasilhq/yggclient) installs and schedules yggsync on laptops
  and Android phones.

## License

GPL-3.0-or-later; documentation is CC BY-SA 4.0. Names and logos are covered by `TRADEMARKS.md`;
read `CONTRIBUTING.md` before sending a change.
