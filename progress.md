# Progress — guardian (working name)

## Current Verified State

- Stage: pre-MVP (init phase complete). Direction locked in `DECISIONS.md`
  D-G-001 and `docs/VISION.md`.
- Active project: yes — Guardian is the current workspace project.
- Current highest-priority unfinished feature: `g-001` LAN discovery and
  device inventory (not started).
- Current blocker: none.
- Baseline (2026-12-20): `./init.sh` exits 0 — harness files present,
  `feature_list.json` valid, Muse client unit tests pass; no Go module yet
  (init phase, Go 1.27.5 toolchain installed at `~/.local/go1.27.5`).
- Build-time model: Muse at `http://192.168.224.245:8080/v1`, model
  `muse-glimmer-1.5-30b-uncensored` (temporary, build-time only). Client:
  `tools/muse.py`; smoke: `python3 tools/muse.py --check`.

## Session Log

### Session 001 — 2026-12-20 — Project onboarding + direction

- Goal: Turn the user's feedback (round-1 ideas rejected as not ambitious;
  liked CleanExit + LeakCheck; wants an outcome-delivering product; zero cash;
  Muse build-time only) into one locked direction, project harness, product
  brief and build-time Muse client.
- Sprint contract (Tier 2 onboarding):
  - Scope: `guardian/` docs + harness + Muse client + workspace registration.
  - Verification standard: `./init.sh guardian` exits 0; Muse client unit
    tests pass offline; live `tools/muse.py --check` passes; workspace
    `./init.sh` exits 0; independent verifier pass.
  - Exclusions: no product feature code yet (g-001 starts next).
- Completed:
  - `docs/VISION.md` — product brief: autonomous network-exposure agent;
    wedge = AI services on the LAN + UPnP/IPv6 exposure; outcome = find, fix,
    verify from outside, keep watching; zero-cost stack; MVP table g-001..g-007
    + roadmap module g-008 (CleanExit).
  - `DECISIONS.md` D-G-001 — direction, stack (Go agent + embedded UI +
    Cloudflare Worker probe), rejected alternatives.
  - Harness: `AGENTS.md`, `init.sh`, `feature_list.json`, `progress.md`,
    `README.md`, `.gitignore`.
  - `tools/muse.py` + `tools/test_muse.py` — stdlib client for the build-time
    Muse endpoint (models, chat, reasoning handling, retries) with offline
    stub-server tests.
  - Go 1.27.5 installed to `~/.local/go1.27.5` (free official tarball),
    symlinked into `~/.local/bin`.
- Verification run: `./init.sh guardian` (7 muse tests pass); live
  `python3 tools/muse.py --check` -> `MUSE_OK`; workspace `./init.sh` exits 0.
  Independent verifier: attempt 1 FAIL (status/pending contradiction, missing
  workspace-init evidence bullet, CLI test only happy path, unrelated UTF-8
  re-encoding in features.json) -> fixed -> attempt 2 PASS (2026-12-20).
- Known risks / unresolved:
  - Product name is a working title.
  - Auto-fix scope (UPnP/NAT-PMP first) needs router-compatibility testing on
    real hardware later; tests stay fixture-based until then.
  - CleanExit remains a future module (g-008), not in the MVP.
- Next best step: activate `g-001` — design the network-layer interface,
    write fixtures, implement `guardian scan` with discovery + AI/risky
    service detection; delegate bulk code to Muse, verify with tests.
