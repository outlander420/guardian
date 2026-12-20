# Guardian (working name)

An autonomous security agent for your home and small-office network: it finds
what is exposed to the internet, fixes it, verifies the fix from outside, and
keeps watching.

**Status:** g-001 vertical slice — the guided app window: welcome → consent →
plain-language scan → results cards for devices, AI services and risky
services. Exposure verification and one-click fixing are next (`g-002`,
`g-003`).

- Product brief: [`docs/VISION.md`](docs/VISION.md)
- First slice contract: [`docs/SPEC-g001.md`](docs/SPEC-g001.md)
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
`--openclaw-ports 18789,18790` (ports checked for an OpenClaw gateway).

The app is local-only: the UI and API are bound to `127.0.0.1` and the API
requires a per-session token embedded in the page. Nothing is uploaded.

## Verify

```sh
./init.sh            # gofmt, go vet, go test, build-time tool tests
```

## Layout

- `cmd/guardian/` — entry point (starts the local UI + API)
- `internal/discover/` — neighbour table parsers, service fingerprints, scan orchestration
- `internal/server/` — local-only HTTP API and UI handlers
- `internal/model/` — shared JSON contract
- `ui/` — embedded vanilla HTML/CSS/JS interface
- `tools/` — build-time tooling (never shipped)
- `docs/` — vision, specs, demo fixture

> Working name only; final brand to be chosen before launch. Licensed under
> AGPL-3.0 (see `LICENSE`).
