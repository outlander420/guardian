# AGENTS.md — guardian (working name)

Autonomous security agent for home and small-office networks: finds what is
exposed to the internet, fixes it, verifies the fix from outside, keeps
watching. Product brief: `docs/VISION.md`. Interface rule: the app window is
the product; users are non-technical and never touch a terminal.

## Tech Stack

- Agent: Go (single static binary, stdlib-first, cross-compiled releases)
- Local API: Go HTTP server bound to 127.0.0.1 with a per-session token
- UI: embedded vanilla HTML/CSS/JS (no build step); dev opens in a browser,
  release wraps it in a native window (OS webview)
- External reachability probe: Cloudflare Worker (free tier, `cloudflare:sockets`)
- Dev tooling: Python 3 stdlib only (`tools/muse.py`, build-time model client)
- Tests: `go test ./...` with fixtures/mocks (no real LAN or internet needed)

## Quick Start

Run from the project root:

- Baseline: `./init.sh` (harness checks, gofmt, go vet, go test, muse tool tests)
- Test: `go test ./...`
- Vet: `go vet ./...`
- Format check: `gofmt -l .` (must print nothing)
- Run app (dev): `go run ./cmd/guardian --no-open` then open the printed URL
- Run app (default): `go run ./cmd/guardian` (starts local UI, opens browser)
- Muse client check: `python3 tools/muse.py --check` (build-time only)

## Module Map

- `cmd/guardian/` — entry point; user-facing default starts the app UI
- `internal/server/` — local-only API + embedded UI handlers
- `internal/discover/` — neighbour table parsers, service fingerprints, scan orchestration
- `internal/audit/` — exposure audit (UPnP IGD, NAT-PMP), verdicts, pipeline
- `internal/fix/` — auto-fix actions, verification, undo log
- `internal/watch/` — keep-watch scheduler, auto-fix, alerts
- `internal/notify/` — ntfy / JSON webhook notifications
- `internal/probe/` — external reachability probe client (requester-IP-only Worker)
- `ui/` — embedded vanilla HTML/CSS/JS app (plain-language screens)
- `probe/` — Cloudflare Worker source + deploy notes (free plan)
- `tools/` — build-time tooling (Muse client), never shipped in the binary
- `docs/` — product vision, specs and design notes

## Hard Constraints

1. Local-first: no telemetry, no cloud account required, no paid runtime
   service. Nothing in the shipped product may call the Muse endpoint.
2. Only scan networks the user owns or is explicitly authorised to test.
   The external probe Worker only connects to the requester's own public
   address (CF-Connecting-IP) and accepts no target address; the agent sends a
   random per-request nonce that the Worker echoes and the client verifies.
   Never scan third-party IPs.
3. Every auto-fix must be logged, reversible (undo), and limited to risky or
   user-approved items.
4. UI-first: every user-facing capability is reachable in the app window with
   plain-language labels and mouse-only operation. The CLI is developer-only.
5. No terminal steps in any user flow; no jargon on screen; technical details
   only behind "Show technical details".
6. The free core (find, fix, verify, undo, manual re-scan) is never paywalled.
7. Go stdlib-first; new dependencies need a recorded reason in `DECISIONS.md`.
8. Tests must pass offline using fixtures/mocks; no real network dependency.
9. `gofmt`, `go vet`, and tests clean before any task is done; user-visible
   behavior needs a recorded end-to-end run.
10. Never commit secrets, tokens, or real network captures of other people.

## Docs

- `PRODUCT.md` — product truth (audience, behavior, constraints)
- `DESIGN.md` — interface direction (Nordic Utility; supersedes earlier Braun D-G-005/006 tokens), tokens, components
- `docs/VISION.md` — product brief, experience principles, wedge, MVP scope
- `docs/SPEC-g001.md` … `docs/SPEC-g006b.md` — slice contracts (later polish/hardening slices recorded in `feature_list.json`)
- `docs/RELEASE-CHECKLIST.md` — step-by-step release procedure
- `DECISIONS.md` — append-only, hard-to-reverse decisions
- `feature_list.json` — feature states, verification, evidence
- `progress.md` — current verified state + session log

## Definition of Done

`./init.sh` exits 0; feature verification commands ran with evidence recorded
in `feature_list.json`; independent verifier passed for Tier 2 / cross-file
behavior changes; work committed in the project repo.
