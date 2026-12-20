# Progress — guardian (working name)

## Current Verified State

- Stage: g-001 passing (verifier PASS 2026-12-20); g-002 implemented,
  awaiting independent verifier. Direction locked in `DECISIONS.md` D-G-001
  and `docs/VISION.md`; non-technical-first interface locked in D-G-002;
  license AGPL-3.0 (D-G-003). GitHub repo live at
  https://github.com/outlander420/guardian (master pushed).
- Active project: yes — Guardian is the current workspace project.
- Current active feature: `g-002` Exposure audit and external verification
  with plain-language problem cards, in_progress. Spec: `docs/SPEC-g002.md`.
- Current blocker: none.
- Baseline (2026-12-20): `./init.sh` exits 0 — gofmt clean, go vet clean,
  55 Go tests pass (discover 22, server 8, audit 20, probe 5; race clean),
  7 python tool tests pass. Go 1.27.5 at `~/.local/go1.27.5` (symlinked in
  `~/.local/bin`).
- GitHub: local repo has remote `origin git@github.com:outlander420/guardian.git`
  (SSH auth works as outlander420); repo not created yet — `gh` is not logged
  in, so creation needs `gh auth login` or a repo created on github.com.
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

### Session 002 — 2026-12-20 — Non-technical-first interface pivot (D-G-002)

- Goal: Apply user feedback that most people are non-technical and need a
  simple, easy-to-manoeuvre interface — make the UI the product and define the
  first vertical slice.
- Completed:
  - `DECISIONS.md` D-G-002 (UI-first constraint; vertical slices; CLI
    developer-only; free core never paywalled).
  - `docs/VISION.md` rewritten: "What the user experiences", experience
    principles, reordered UI-first MVP table (g-001..g-008), stack note on
    native window shell + embedded UI.
  - `AGENTS.md`: UI-first constraints 4-6, module map (`internal/server`,
    `ui/`), dev run command.
  - `feature_list.json`: g-001 marked in_progress (guided app vertical
    slice); g-002..g-005 reordered as UI-first slices (exposure cards, Fix it
    for me, Keep watch, native packaging); g-006 launch, g-007 Pro, g-008
    CleanExit.
  - `docs/SPEC-g001.md`: exact screen copy, dev flags, local API, result JSON
    schema, discovery scope + fingerprints, acceptance tests, Muse build split.
- Verification run: ./init.sh (harness + muse tool tests) — see evidence in
  next session commit.
- Next best step: implement g-001 (Go module, discovery + fingerprints, local
  API + embedded UI, fixtures, tests), delegating bulk code to Muse.

### Session 003 — 2026-12-20 — g-001 guided app vertical slice

- Goal: Ship the first user-visible slice: launch → consent → plain-language
  scan → device/AI/risky service cards, with the UI as the product.
- Completed:
  - Go module `guardian` (stdlib only). `internal/model` (shared JSON
    contract + Normalize/Summarize).
  - `internal/discover`: neighbour parsers (Linux/macOS/Windows), NetProber
    (HTTP/TCP with short timeouts), fingerprints for Ollama, Open WebUI,
    LiteLLM, Jupyter, ComfyUI, OpenClaw (port 18789 default) + risky RTSP,
    telnet, FTP, SMB, admin HTTP + SSH info; Scanner orchestration with four
    plain-language steps, private-IP-only safety, friendly names, fixture mode.
  - `internal/server`: local-only API (`/api/health`, `POST /api/scan`,
    `GET /api/scan/{id}`, `GET /api/last`), per-session token on POST,
    CSP/security headers, embedded UI serving.
  - `ui/`: index.html, style.css, app.js. First draft generated by Muse via
    `tools/muse.py` (build-time only), then reviewed and fixed by the
    orchestrator: per-service technical details, `tech.extra` rows, polling
    with setTimeout, favicon, heading focus outline, empty-state summary.
  - `cmd/guardian`: `--no-open`, `--port` (0 = free port, busy port → next),
    `--fixture`, `--openclaw-ports`, `--version`; opens browser by default.
  - `docs/fixtures/demo.json`, README, LICENSE (AGPL-3.0, D-G-003).
  - Tests: 30 Go tests (parsers, fingerprints, prober, scanner, fixture,
    server API/token/CSP/jargon check) + 7 python tool tests.
- Verification run: `./init.sh` exit 0; gofmt/go vet clean; L3 via browser
  tool on fixture demo (welcome → consent → scanning steps → results cards,
  details disclosure, rescan, clean console); live scan on sandbox wlan0
  (3 devices, 363ms, found FTP on 192.168.1.1:21).
- Evidence captured: `feature_list.json` g-001 evidence.
- Verifier: attempt 1 PASS (non-blocking notes only). Post-PASS fixes:
  subnet-scoped neighbour probing (inLocalSubnet), ctx cancellation returns
  error instead of partial results, SPEC aligned (LiteLLM liveliness, OpenClaw
  18789 with docs.openclaw.ai source, hostname out of scope, mDNS/SSDP
  optional), server timeouts, dead code removed, safe icon lookup. 31 Go tests.
- Known risks: auto-fix/exposure not yet implemented (g-002/g-003); macOS and
  Windows paths are unit-tested parsers only (no real OS runtime test yet;
  Windows gateway detection returns empty so Router naming is untested there);
  mDNS/SSDP discovery not implemented (optional in spec); UI visually checked
  in dark theme only; live-scan evidence is implementer-run on the sandbox LAN.
- Next best step: activate g-002 (exposure audit + external verification +
  plain-language problem cards).

### Session 004 — 2026-12-20 — g-002 exposure audit + external verification

- Goal: Show what the internet can see on the local network as plain-language
  problem cards; create and push the GitHub repo.
- Completed:
  - GitHub: created public repo https://github.com/outlander420/guardian
    (topics: golang, home-network, network-security, privacy, security-tools,
    selfhosted) and pushed master.
  - `internal/audit`: UPnP IGD SSDP discovery + description parsing (prefers
    WANIPConnection over WANPPPConnection), SOAP ExternalIP / mapping
    enumeration (ends on error 713/714) / DeletePortMapping; NAT-PMP external
    address + delete mapping; `Audit()` verdict builder (confirmed only when
    the outside probe reached the port; suspected when only a router mapping
    exists; direct/DMZ-style confirmed cards; public-IP mismatch note);
    `Pipeline` wrapper emitting the 5th progress step.
  - `internal/probe`: HTTP client for the Worker contract (port validation,
    dedupe, cap 20, nonce, response mapping).
  - `probe/worker.js` + `wrangler.toml` + `probe/README.md`: free-plan
    Cloudflare Worker that only probes CF-Connecting-IP (requester's own
    address), 20-port cap, 2s connect timeout.
  - Model/UI: Exposure + ExternalCheck + Summary.ExposureCount; "What the
    internet can see" block with cards, chips, status lines, technical
    details; all-clear and not-configured states; 5th scan step; summary line
    logic; AI service "why" copy cleaned up.
  - Flags: `--probe-url` / `GUARDIAN_PROBE_URL` (empty skips outside check).
  - Tests: 55 Go tests + 7 tool tests; race clean.
- Verification run: ./init.sh exit 0; L3 fixture browser (2 confirmed
  exposures, clean state, not-configured state); L3 live pipeline with mock
  probe found and confirmed FTP on 192.168.1.1:21 as a direct exposure.
- Evidence captured: feature_list.json g-002 (verifier pending).
- Known risks: real Cloudflare Worker not deployed/tested (no account); real
  router UPnP only covered by httptest fake router (no physical router test
  yet); Windows gateway detection still empty; g-003 fix flow not built yet.
- Next best step: verifier review of g-002, then g-003 (Fix it for me).
