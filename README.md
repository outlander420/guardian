# Guardian (working name)

An autonomous security agent for your home and small-office network: it finds
what is exposed to the internet, fixes it, verifies the fix from outside, and
keeps watching.

**Status:** g-004 — Braun Functionalism interface, exposure verdicts (UPnP IGD
router mappings + requester-IP-only probe), **Fix it for me** (one-click close,
outside re-check, Undo, guided steps), and **Keep watching** (scheduled
re-checks, automatic fixes for new openings, in-app alerts, optional ntfy /
webhook push, persistent history).

- Product truth: [`PRODUCT.md`](PRODUCT.md)
- Product brief: [`docs/VISION.md`](docs/VISION.md)
- Interface direction: [`DESIGN.md`](DESIGN.md) (Braun Functionalism)
- Slice contracts: [`docs/SPEC-g001.md`](docs/SPEC-g001.md), [`docs/SPEC-g002.md`](docs/SPEC-g002.md), [`docs/SPEC-g003.md`](docs/SPEC-g003.md), [`docs/SPEC-g004.md`](docs/SPEC-g004.md)
- External probe: [`probe/README.md`](probe/README.md)
- Decisions: [`DECISIONS.md`](DECISIONS.md)

## Try it (developers)

Requires Go 1.27+.

```sh
# Demo with sample data (no network scan):
go run ./cmd/guardian --fixture docs/fixtures/demo.json

# Real scan of the local network:
go run ./cmd/guardian --no-open      # then open the printed http://127.0.0.1:8787 URL
```

Flags: `--no-open` (do not launch a browser), `--port N` (default 8787; `0`
picks a free port), `--fixture path.json` (replay a saved result),
`--openclaw-ports 18789,18790` (ports checked for an OpenClaw gateway),
`--probe-url URL` (external probe Worker; or `GUARDIAN_PROBE_URL`; empty skips
the outside check), `--state-file path` (fix history file; default user config
dir; fixture mode keeps history in memory unless given), `--watch-interval 15m`
(keep-watch cadence), `--notify-url URL` (ntfy topic or JSON webhook; or
`GUARDIAN_NOTIFY_URL`).

The app is local-only: the UI and API are bound to `127.0.0.1` and the API
requires a per-session token embedded in the page. If a probe URL is
configured, the agent sends only the candidate port numbers and a random nonce
to that probe service; files, device names and local addresses stay on the
machine. The probe only ever checks the requester's own public address.

## Verify

```sh
./init.sh            # gofmt, go vet, go test, build-time tool tests
```

## Layout

- `cmd/guardian/` — entry point (starts the local UI + API)
- `internal/discover/` — neighbour table parsers, service fingerprints, scan orchestration
- `internal/audit/` — UPnP IGD / NAT-PMP clients, exposure verdicts, pipeline
- `internal/probe/` — external reachability probe client
- `internal/server/` — local-only HTTP API and UI handlers
- `internal/model/` — shared JSON contract
- `internal/fix/` — one-click fixes, outside verification, undo history
- `internal/watch/` — keep-watch scheduler, auto-fix, alerts
- `internal/notify/` — ntfy / JSON webhook push notifications
- `ui/` — embedded vanilla HTML/CSS/JS interface (Braun Functionalism; bundled Schibsted Grotesk + IBM Plex Mono fonts, no external requests)
- `probe/` — Cloudflare Worker source + deploy notes (free plan)
- `tools/` — build-time tooling (never shipped)
- `docs/` — vision, specs, demo fixture

> Working name only; final brand to be chosen before launch. Licensed under
> AGPL-3.0 (see `LICENSE`).
