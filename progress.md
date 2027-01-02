# Progress — guardian (working name)

## Current Verified State

- Slice `g-005i` passing (verifier attempt 2 PASS, 2027-01-02): Wi-Fi-only vs internet labels, quiet-device grouping, faster real scans (~9.91s -> ~4.5s on owner LAN, identical findings). Local `~/.local/bin/guardian` updated to `0.2.2` desktop build.

- Slice `g-006f` passing (verifier attempt 2 PASS, 2027-01-02): real demo MP4/GIF in README/site, 4 per-guide OG banners live in repo, permanent alias links live on `v0.2.1` release, `site/latest.json` release feed + Pages `release` trigger, WinGet manifests `1.28.0` and PR `microsoft/winget-pkgs#525039` opened (awaiting owner CLA). SignPath ruled out by its terms (no hacking/port-scanning tools).

- Interface: **Nordic Utility** (superseded Braun Functionalism in `6c0495d`).
  App + site rebuilt in `6c0495d`; `PRODUCT.md`, `DESIGN.md`, `README.md`
  and `AGENTS.md` interface references updated in `g-005h`.
- Free forever boundary: scan, plain results, Fix it for me, outside check,
  Undo, Keep watching and notifications are never paywalled (D-G-009).
  Pro (`g-007`) is `not_started`, awaiting real user tests and owner
  pricing/checkout choice.
- Latest published GitHub release: **`v0.2.1`** (commit `4d1738e`), built from
  `g-005h` — Nordic UI, guided close, token-fragment auth, verdict/UPnP/Undo
  hardening and packaging gates. Release run `53155227573` SUCCESS, CI run
  `53155189507` SUCCESS, Pages run `53154334632` SUCCESS; all 10 installers
  plus `SHA256SUMS` attached.
- Live services: Pages site at <https://outlander420.github.io/guardian/>
  (HTTP 200); probe Worker at `https://guardian-probe.yashv.workers.dev`
  (`/health` 200, CORS allowlist, nonce echo verified live; free plan, 0 paid
  subscriptions). Worker retry-on-timeout + reason codes added in `g-005h`
  source still need `npx wrangler deploy` to take effect live; clients are
  backwards-compatible with the deployed Worker.
- Owner environment note: `gh` CLI OAuth token expired (HTTP 401); `git push`
  over SSH works and unauthenticated GitHub REST reads work for run/release
  status. X daily cron runs in dry-run/no-ready mode until X API secrets are
  set. Reddit/X browser auto-posting intentionally not automated.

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

### Session 005 — 2026-12-20 — UI redesign (DESIGN.md) + g-002 verifier fixes

- Goal: Replace the first-pass UI (user feedback: looked like AI slop) with a
  directed interface using the frontend-design + antislop skills; fix all
  seven issues from g-002 verifier attempt 1.
- Completed (UI):
  - `DESIGN.md`: household safety notice direction, dials ENERGY 2 / RHYTHM 2
    / MOTION 1, palette, type choices, layout, signature findings ledger.
  - Bundled OFL fonts (Bitter 34 KB, Atkinson Hyperlegible Next 34 KB) served
    from `/fonts` via allow-list; CSP unchanged.
  - Rewrote `ui/index.html`, `ui/style.css`, `ui/app.js` in source: doorway
    mark, theme toggle with persistence, open editorial welcome, consent
    block, numbered explainer with honest probe privacy copy, 5-step scan
    screen with progress track, verdict header + ruled findings ledger +
    compact device rows, deduplicated technical details, custom line icons,
    AA-checked contrast in light and dark (contrast-check.py).
  - Removed em dashes from service plain titles ("AI server (Ollama)" etc.)
    and updated fixtures/tests.
- Completed (g-002 verifier attempt 1 fixes):
  - Audit: mapping ports prioritized under the 20-port probe cap; unprobed or
    missing-result mappings stay suspected (never silently dropped); tests
    added for >20 mappings and missing probe result.
  - D-G-004: probe is requester-IP-only + nonce echo (supersedes signed-token
    wording); Worker echoes nonce; client verifies it; tests for missing/wrong
    nonce; AGENTS/VISION/probe README/SPEC/feature text updated.
  - Initial scan progress total now 5; check.note appended in the not-checked
    branch; direct-exposure tech duplicates removed.
- Verification run: ./init.sh exit 0; go test ./... (59 Go tests: discover 23,
  server 9, audit 23, probe 3, cmd 1) + 7 python tool tests; go vet/gofmt/race
  clean; browser L3 light + dark (welcome, scanning, results, findings,
  devices, details, theme toggle, console clean); clean/not-configured fixture
  states verified in browser (all-clear panel; note with check.note appended).
- Verifier attempt 2: PASS (all 7 attempt-1 issues fixed; 59 tests, race
  clean, fixtures verified, /tmp reproduction of >20-mapping and
  missing-result cases now passes). Non-blocking nits fixed after PASS:
  SPEC-g001 JSON example refreshed, "four"→"five" fixture wording, privacy
  copy now says "port numbers and a random code".
- Evidence captured: feature_list.json g-002 (passing).
- Next best step: g-003 (Fix it for me: one-click fix, proof, undo, guided
  router steps).

### Session 006 — 2026-12-20 — g-003 Fix it for me + UI direction v2

- Goal: Build g-003 (one-click fix, outside proof, undo, guided steps) and
  move the UI to a mainstream consumer-app look after user feedback that the
  editorial direction still felt AI-generated ("more generic and authentic").
- Completed:
  - `internal/fix`: Manager (delete exact UPnP mapping → re-verify via probe →
    action status fixed/unverified/failed; Undo restores mapping), Simulated
    for fixture mode, JSON Store (0600 atomic writes).
  - `internal/audit`: Gateway DeleteMapping/AddMapping (+ AddPortMapping
    SOAP), manual Steps on every exposure, exported SortExposures.
  - `internal/server`: POST /api/fix, POST /api/undo, GET /api/history;
    token checks; result removal/restore + summary recalc.
  - `cmd/guardian`: --state-file; fixture mode uses Simulated; real mode
    wires Manager with gateway finder + probe.
  - UI v2 per DESIGN.md: system fonts, cool-grey canvas, white cards, blue
    accent, status card, finding cards with Fix it for me / Show me how,
    steps panel, Technical details, What I did history with Undo, banner,
    all-clear panel; bundled fonts and /fonts route removed.
  - Docs: docs/SPEC-g003.md; SPEC-g001/g002 copy updated; README updated.
- Verification run: ./init.sh exit 0; 73 Go tests (discover 23, server 12,
  audit 24, probe 3, fix 10, cmd 1) + 7 tool tests; vet/gofmt/race clean;
  browser L3 fixture: welcome → scan → results → Show me how → Fix it for me
  (banner + 1 problem found + What I did) → Undo (2 problems found, Put back
  row); dark theme; console clean.
- Evidence captured: feature_list.json g-003 (verifier pending).
- Verifier attempt 1: FAIL — data race in fix/undo handlers, missing amber
  banner CSS for unverified fixes, NAT-PMP fix overclaim in feature/docs.
  Fixes: deep-copy snapshot + non-in-place mutation + cloned response under
  lock (TestConcurrentFixRequestsAreSafe under -race; 75 Go tests now,
  server 14; race clean), .banner.tone-warning
  rule + warning icon + error banner in catch, UPnP-only wording in
  feature/SPEC/progress, Store.List ordered by At, TestUndoRouterErrorReturns502,
  README --state-file, stderr warning on unreadable history, DESIGN button
  sizes.
- Known risks: real router Add/Delete SOAP only tested against httptest fake
  router; NAT-PMP client exists (external address/delete) but is not part of
  discovery or the fix/undo flow (UPnP IGD only); direct exposures remain
  manual steps; mobile visual check still CSS-only.
- Verifier attempt 2: PASS (all 3 attempt-1 issues fixed; 75 Go tests, race
  clean; /tmp concurrent fix+undo race repro passes; fixture fix/undo/history
  lifecycle verified). g-003 marked passing.
- Next best step: g-004 Keep watch (background guardian, plain notifications,
  history).

### Session 007 — 2026-12-20 — g-004 Keep watch + Braun Functionalism UI

- Goal: Implement g-004 (keep-watch scheduler, auto-fix, alerts, history
  polling) and replace the UI with the owner-pinned Braun Functionalism
  catalog style after the previous consumer-app look was rejected as still
  AI-made.
- Completed:
  - internal/watch: Watcher (Start/Stop/Status/RunOnce, seed baseline,
    ticker, diff, auto-fix via fixer, alerts, resolved/scan-error alerts,
    newest-20 notifications, onResult callback); internal/notify Webhook
    (ntfy + JSON); server GET /api/watch, POST /api/watch/start|stop; cmd
    --watch-interval, --notify-url; fixture filter scanner so demo ticks do
    not re-fix the same exposures.
  - UI v3 Braun Functionalism (D-G-005): DESIGN.md + PRODUCT.md written;
    index.html/style.css/app.js rewritten (pale housing, recessed dark
    display, round keys, orange signal, lamps, numbered blocks, Keep
    watching switch, Alerts, What I did, devices); theme toggle removed
    (single scheme).
  - Docs: docs/SPEC-g004.md; SPEC-g001..g003 copy notes; README; AGENTS map.
- Verification run: ./init.sh exit 0; 91 Go tests (discover 23, server 16,
  audit 24, probe 3, fix 10, watch 10, notify 4, cmd 1) + 7 tool tests;
  vet/gofmt/race clean; contrast pairs AA; browser L3 fixture: welcome,
  scanning, results (orange 2 problems found), watch toggle, fix+undo,
  fresh-server watch auto-fix tick with 2 alerts, green 0 all-clear, no
  repeat alerts, console clean.
- Evidence captured: feature_list.json g-004 (verifier pending).
- Verifier attempt 1: FAIL — nil slices after watch/fix (JSON null), false
  "Check did not finish" alert when Stop() cancels an in-flight scan, display
  focus ring / key border contrast below 3:1, DESIGN.md token drift, Start
  while running ignoring new settings. Fixes: non-nil cloneResult + raw JSON
  test; cancel-safe RunOnce + scan-error push + tests; screen-ink focus and
  --screen-muted key border + --orange-text selection; DESIGN.md updated;
  Start-while-running reconfigures + test; errors.Is(io.EOF). 95 Go tests
  (server 17, watch 13), race clean.
- Known risks: watch runs only while the server process is open (tray app is
  g-005); watch toggle not persisted across restarts; push notifications not
  live-tested against ntfy.sh (httptest only); real router still fake-tested;
  mobile CSS-only.
- Verifier attempt 2: FAIL — (1) Stop() during auto-fix still recorded a
  false alert/check; (2) concurrent Start calls could leave two loops and hang
  Stop. Fixes: ctx checks around fixer.Fix and before recording; lifeMu
  serializes Start/Stop including wg.Wait (w.mu stays state-only); tests
  TestStopDuringAutoFixDoesNotAlert + TestConcurrentLifecycleDoesNotHang.
  97 Go tests (watch 15), race clean.
- Verifier attempt 3: PASS (both lifecycle/cancellation fixes independently
  reproduced clean; 97 Go tests, race clean; fixture L3 re-run). g-004 marked
  passing.
- Next best step: g-005 Native desktop packaging and installers
  (Windows/macOS/Linux); then g-006 launch kit, g-007 Pro licensing.

### Session 008 — 2026-12-20 — UI refresh v4 (Braun Functionalism in Operate mode)

- Goal: Owner still found the UI not good enough; rebuild it with the
  impeccable skill as a working product first, with Braun lending type,
  palette, density and one signature move.
- Completed:
  - DESIGN.md rewritten for the v4 direction; PRODUCT.md interface line
    updated.
  - Bundled Barlow (400/500/600/700) + Barlow Semi Condensed (500/600/700)
    OFL fonts (~158 KB) in ui/fonts; /fonts/{name} allow-listed route with
    tests; CSP unchanged.
  - ui/index.html, ui/style.css, ui/app.js rewritten: top bar with 2x2 tile
    mark + Watching chip; asymmetric welcome (copy + consent + checks list
    left, graphite reading display right); results with reading display band
    (big tabular figure, heading, subline, Devices/Outside check/Watching
    stats, Check again key) and 2-column grid (findings left; Keep watching,
    Alerts, What I did right; devices below); finding cards with relevant
    icons (camera/chip/router/alert), orange primary keys, steps well,
    technical details; custom checkbox/switch; 24h time readouts; entrance
    stagger + press feedback (reduced-motion aware).
  - Disabled primary button neutral; banner dismiss icon sized.
- Verification run: ./init.sh exit 0; 97 Go tests + 7 tool tests; go vet /
  gofmt / race clean; contrast pairs AA (lowest white on accent 4.80,
  accent-strong on ground 5.12, border-strong 3.05+); browser L3: welcome,
  scanning, results (orange 2 problems found), watch on (green switch,
  Watching chip, stat On), fix (banner + 1 problem found + What I did), watch
  auto-fix tick (green 0, all-clear, Alerts, no repeat alerts), console clean.
- Known risks: unchanged (real ntfy/router/worker untested; mobile CSS-only;
  browser checks implementer-run).
- Next best step: g-005 native packaging + installers.

### Session 009 — 2026-12-20 — UI v4 verifier fixes (accessibility)

- Verifier attempt 4 FAIL: primary button gradient/hover dropped white text
  to 4.17-4.49:1; primary touch targets under 44px (btn-sm 34px, rescan 42px,
  switch 28px, consent 20px); on-display key border #4C554F 1.82-2.16:1;
  DESIGN.md screen tokens didn't match rendered display gradient.
- Fixed: solid var(--accent) primary (4.80:1) with darkening hover
  var(--accent-strong) (6.36:1); .btn and .btn-sm min-height 44px;
  .check/.switch 44px hit rows with 44px native inputs; .btn-on-dark border
  #727E77 (3.32:1 on --screen-2, 3.77:1 on --screen) hover #8A9690 (5.20:1);
  .display gradient uses var(--screen-2)/var(--screen); DESIGN.md documents
  both stops' ratios and 44px controls; README font line and SPEC-g004 labels
  refreshed.
- Browser recheck: start 50px, rescan/fix/show/undo/dismiss 44px, consent
  label 44px (input 44x44), switch label 44px (input 46x44), display gradient
  rgb(39,45,41)->rgb(30,35,32), rescan border rgb(114,126,119), fix flow and
  watch toggle still work, console clean.

### Session 010 — 2026-12-20 — UI v4 verified PASS

- Independent verifier attempt 5: PASS. All four attempt-4 accessibility
  issues fixed and reproduced in Chromium desktop + mobile; functional
  lifecycle, fonts, CSP, contrast, docs and repo state pass.
- HEAD d68850f pushed; g-004 remains passing; g-005 not started (awaiting
  owner acceptance of UI v4).

### Session 011 — 2026-12-20 — UI v5 typography + motion refresh (less AI-made)

- Goal: owner said the UI still looked AI-made and asked for typography and
  motion work (Muse is now offline; all work done directly).
- Completed: self-hosted Schibsted Grotesk (variable 400-900) + IBM Plex Mono
  (400/500/600) replacing Barlow; cool pale grey-green flat housing ground
  (#E7E8E2) with neutral panels (#F6F6F2) and no gradients/shadows; flat
  graphite display; findings as ruled rows on the ground with inline severity
  tags; +/− technical details marker; themed selection/caret/scrollbar;
  readout motion (display clip-path reveal, one-shot 760ms orange beam per
  scan step, step-title swap, figure tick, finding stagger, panel arrival,
  banner drop, 1px key press, switch thumb slide, breathing Watching lamp),
  all reduced-motion aware; DESIGN.md, PRODUCT.md, README updated.
- Verification: 97 Go tests + 7 tool tests, race/vet/gofmt clean, ./init.sh
  exit 0; contrast AA; browser L3 welcome/scan/results/steps/fix/undo/watch/
  all-clear/alerts console clean; impeccable detect: type [] and only
  cramped-padding heuristic warnings left.
- Next: verifier attempt 6, then g-005 after owner acceptance.

### Session 012 — 2026-12-20 — UI v5 verified PASS

- Independent verifier attempt 6: PASS. Typography (Schibsted Grotesk
  variable + IBM Plex Mono, old Barlow gone), flat matte palette/layout,
  readout motion + reduced-motion path, desktop 1280x900 and mobile 390x844
  L3, detector (type [], only cramped-padding heuristics), contrast ratios,
  97 Go + 7 tool tests, race/vet/gofmt, docs/repo all pass.
- Non-blocking notes left as-is: --screen-2 documented but unused, heading
  programmatic focus has no visible outline (controls keep rings), unused
  plex-mono-600, detector padding heuristics.
- Next: owner review of UI v5; on acceptance start g-005 native packaging +
  installers.

### Session 013 — 2026-12-20 — UI v6 (Subframe-assisted) + g-005 autostart foundation

- Subframe: created project 9c6a3254975d (Guardian, empty template), imported
  the v5 tokens as theme tokens (colors/typography/corners), built
  "Results — split readout" page on canvas "Guardian UI" and captured
  screenshot_page. The split header (compact dark readout tile left +
  oversized editorial verdict right) was a clear improvement and is now
  implemented in ui/index.html, ui/style.css, ui/app.js:
  dynamic verdict sentences ("Two things are open to the internet."), readout
  caption, summary line, Check again key in the header footer; figure rolls
  from its previous value; hover styles gated to @media (hover: hover).
- g-005 foundation: internal/autostart (Linux .desktop, macOS LaunchAgent,
  Windows HKCU Run; injectable runner; 4 tests); server /api/desktop +
  /api/autostart (token-protected, 501 in browser dev) + 2 tests; UI
  "Start Guardian when I log in" checkbox hidden unless desktop shell reports
  autostart available.
- Verification: 101 Go tests + 7 tool tests, race/vet/gofmt clean,
  ./init.sh exit 0; browser L3 results split header, fix, undo, watch clean.
- Next: g-005 native shell (webview + tray), release CI, installers, smoke.

### Session 014 — 2026-12-20 — Subframe UI v6 + g-005 native shell/installers

- Subframe: project 9c6a3254975d (Guardian, empty), imported UI tokens as
  theme tokens, built "Results — split readout" page; screenshot compared and
  split results header adopted in vanilla UI (compact graphite readout tile +
  oversized editorial verdict, dynamic caption/heading/summary, figure roll
  from previous value, hover gated to @media (hover: hover)); DESIGN/PRODUCT
  updated; browser L3 clean.
- g-005: internal/autostart (Linux/macOS/Windows + tests), server
  /api/desktop + /api/autostart + tests, hidden UI start-at-login row;
  internal/desktop native shell (GopeedLab/webview_go pinned + fyne systray,
  tray menu, per-OS focus helper, --smoke page-load self-test); cmd/guardian
  build-tagged desktop present path; packaging for Linux (nfpm deb/rpm +
  tar.gz), macOS (.app + ad-hoc codesign + dmg), Windows (NSIS per-user);
  release.yml 6-target matrix + smoke + artifacts; ci.yml baseline.
- CI: release run 50658649574 SUCCESS (linux amd64/arm64, macos arm64/amd64,
  windows amd64/arm64; smoke passed linux/macos/windows x64; arm64 PE
  verified; 10 artifacts); ci run 50659255126 triggered. Artifacts downloaded
  and inspected locally. DECISIONS D-G-006/D-G-007, SPEC-g005, README manual
  smoke checklist.
- Local: 103 Go tests + 7 tool tests, race/vet/gofmt clean, ./init.sh exit 0.
- Next: independent verifier for g-005 + UI v6; fix anything flagged; mark
  g-005 passing; then owner review / g-006 launch kit.

### Session 015 — 2026-12-20 — g-005 verifier attempt 1 fixes

- Verifier attempt 1 FAIL findings fixed: refreshed Current Verified State
  (this block); DESIGN.md adds the results verdict heading role and clarifies
  readout caption/display heading; SPEC-g005 moves race out of ./init.sh
  into separate/ci.yml wording; NSIS uninstaller now deletes the HKCU Run
  Guardian value; README documents Linux/macOS per-user autostart cleanup and
  updates the status line; removed unused AutostartLaunch field wiring (flag
  still accepted for login entry compatibility).
- Re-verification: baseline ./init.sh exit 0; release workflow run
  50661592059 SUCCESS on HEAD a6cfb73 (all six targets, smoke on Linux/macOS/
  Windows x64, NSIS rebuild with HKCU Run cleanup); ci.yml run 50660694834
  SUCCESS. Verifier re-check pending.

### Session 016 — 2026-12-20 — g-005 verified PASS

- Independent verifier attempt 2: PASS. All four attempt-1 findings fixed and
  verified; release CI run 50661592059 SUCCESS on a6cfb73; ci.yml run
  50660694834 SUCCESS; 103 Go + 7 tool tests, race/vet/gofmt clean; UI v6
  desktop/mobile L3 and desktop API simulation clean; artifacts inspected.
- feature_list g-005 marked passing; notes record manual-only items (tray
  clicks, sign-out cycle, tag release publish, Windows arm64 GUI smoke,
  signed installers, fresh-machine checklist).
- Next best step: owner review; then g-006 launch kit.

### Session 017 — 2026-12-21 — g-005a trust/correctness hardening

- Goal: Harden local API trust boundaries, exposure verdict correctness,
  UPnP/undo safety, probe Worker limits, and CI supply chain (feature g-005a).
- Completed:
  - server: Host allowlist (127.0.0.1, localhost, [::1]; port must match
    bound listener when present) with 403 before mux; token gate on
    GET /api/last, /api/history, /api/watch, /api/scan/{id} (401); health
    stays open; new tests for host allowlist and read auth.
  - audit: UDP mappings stay suspected regardless of TCP-only probe
    (closed/open/unprobed tests); LOCATION URL validation (plain http,
    private/link-local/loopback IPv4 resolved) in DiscoverSSDP/OpenGateway;
    redirects refused when opening gateway; RemoteHost parsed and passed
    through Add/Delete SOAP; tests.
  - fix/model: Action.RemoteHost preserved and restored on Undo; Undo refuses
    when recorded router is missing with "That router isn't reachable any
    more."; tests.
  - probe: Worker rejects Content-Length/body over 4KB (413) and rate-limits
    each CF-Connecting-IP to 60/min in memory (429); README updated;
    probe/worker_test.js added (Node unavailable here, not run).
  - CI: action pins via GitHub API SHAs in ci.yml/release.yml; llvm-mingw
    sha256 checksum verification; ci.yml permissions contents: read.
- Verification: ./init.sh exit 0; 111 Go tests + 7 tool tests; race/vet/gofmt
  clean; fixture smoke on port 18937 proved 401/403/token flows and fix/undo.
  Worker JS tests documented but not executed (no Node runtime).
- Known risks: Worker JS tests unrun locally; UDP verdict reasoning relies on
  probe being TCP-only; verifier review pending. UI/desktop untouched.
- Next best step: independent verifier for g-005a, then mark passing and start
  g-006 launch kit.

### Session 018 — 2026-12-21 — g-005b docs sweep + g-005c UX polish merged

- Worker model deepseek-v4.1-flash delivered g-005b (docs sweep + notices) and
  g-005c (UX polish) in worktree branches; orchestrator cherry-picked both
  onto master as 6fea105 and 143e4db.
- Verification: ./init.sh exit 0; go test -race clean; fixture browser L3 for
  g-005c (bulk key, focus restoration, device addresses, all-clear copy,
  jargon sweep, no overflow).
- Next: verifier review for g-005a/b/c, then g-005d watch/settings/background
  slice (persist watch state, UI interval/notification settings, close-to-tray,
  native OS notifications), then g-006 launch kit.

### Session 019 — 2026-12-21 — g-005d watch/settings + native notifications

- Worker model deepseek-v4.1-flash implemented g-005d on worktree branch
  g005d-settings (ba359a7) and it was fast-forward merged into master.
- Verification: ./init.sh exit 0; go test -race clean; fixture L3 for settings
  endpoints, watch persistence/restart, desktop notification path; browser L3
  controls/persistence/keyboard/no overflow.
- Next: verifier review for g-005a/b/c/d, then g-006 launch kit.

### Session 020 — 2026-12-21 — g-005a verifier PASS + CI/font follow-ups

- Independent verifier attempt 1 for g-005a: PASS; feature marked passing.
- Follow-ups from verifier findings: ci.yml runs on ubuntu-latest with pinned
  actions/setup-node (SHA 8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce, v7) and
  Node 20.x running `node --test probe/worker_test.js`; THIRD-PARTY-NOTICES.md
  gains a Fonts section for Schibsted Grotesk and IBM Plex Mono (SIL OFL 1.1)
  referencing ui/fonts/OFL-SchibstedGrotesk.txt and
  ui/fonts/OFL-IBMPlexMono.txt; SPEC titles normalized to `# SPEC-g001` …
  `# SPEC-g005d`.
- Verification: ./init.sh exit 0 (gofmt/vet clean, 129 Go tests + 7 tool
  tests); `go test -race ./... -count=1` clean; ci.yml YAML parsed. Node
  unavailable locally, so Worker JS tests run via CI only. Session 019 was
  already used by the g-005d merge; g-005d worktree untouched.

### Session 022 — 2026-12-21 — g-005d verified PASS

- Independent verifier attempt 1: PASS on g-005d. Settings endpoints,
  persistence, watch auto-resume and desktop notifications verified; UI
  controls and no new dependencies confirmed; stale baseline block and
  workspace AGENTS.md flagged for cleanup.
- Next: g-005e close-to-tray + single-instance handling, then g-006 launch
  kit.

### Session 023 — 2026-12-21 — g-005e close-to-tray + single-instance

- Worker model deepseek-v4.1-flash implemented g-005e on worktree branch
  g005e-tray (63cbc8f) and it was fast-forward merged into master.
- Verification: ./init.sh exit 0; go test -race clean; fixture second launch
  exits cleanly with 'Guardian is already running.' while first instance keeps
  running; lock file/dir modes verified; cross-compile smoke for Windows
  amd64/arm64 and macOS arm64.
- Next: verifier review for g-005e, then g-006 launch kit.

### Session 024 — 2026-12-21 — g-005e verified PASS

- Independent verifier attempt 1: PASS. Two-instance L3, lock file/dir modes,
  stale-lock recovery, fail-open behavior and webview Quit interplay all
  verified; close-to-tray remains manual-only on real hardware.
- Next: g-006 launch kit.

### Session 025 — 2026-12-21 — g-006a launch kit part 1

- Worker model deepseek-v4.1-flash implemented g-006a on worktree branch
  g006a-kit (cdf0bf5) and it was fast-forward merged into master.
- Verification: ./init.sh exit 0; HTML/CSS/SVG sanity PASS; pages.yml parsed
  with SHA-pinned actions; 10 participant slots; no new runtime deps.
- Next: exercise the tagged release publish path, then real user tests
  (g-006b).

### Session 026 — 2026-12-21 — release and landing page live

- v0.1.0 release path exercised and successful; GitHub Pages deployment
  successful. Release job needed GH_REPO because it runs without a checkout;
  Pages needed one-time API enablement plus workflow enablement.
- Next: real user tests (g-006b) and feedback loop.

### Session 027 — 2026-12-21 — g-006a verified PASS + minor polish

- Independent verifier attempt 1: PASS on g-006a. Non-blocking polish applied:
  workspace Current Verified State refreshed, DEMO wording updated to the
  published v0.1.0 release, README Pages wording changed to live URL, site
  link hover contrast raised to AA, VISION em dash removed.
- Next: g-006b real user tests.

### Session 028 — 2026-12-22 — g-005f guided close for direct exposures

- Real-user feedback: a router-side FTP service was reported with no close
  path. Worker model deepseek-v4.1-flash implemented g-005f on worktree branch
  g005f-guided-close (f0ec464), fast-forward merged into master.
- Verification: ./init.sh exit 0; go test -race clean; 133 Go tests pass;
  fixture L3 for direct FTP exposure with guided steps/brand hint/keys.
- Next: verifier review, then user feedback loop on the guided close path.

### Session 029 — 2026-12-22 — g-005f verified PASS

- Independent verifier attempt 1: PASS on g-005f. Guided close for direct
  exposures verified; spec wording narrowed to private/link-local router hosts
  to match code. feature_list marked passing.
- Next: user feedback on guided close, then v0.1.1 release including g-005f.

### Session 030 — 2026-12-23 — g-005g router-agnostic guided close

- Owner feedback: guided close must be generic, not brand-specific. Worker
  model deepseek-v4.1-flash removed brand detection/wording on worktree branch
  g005g-generic-guided (dd225e7), fast-forward merged into master.
- Verification: ./init.sh exit 0; go test -race clean; 132 Go tests pass;
  fixture L3 for direct FTP exposure with generic service-aware steps and no
  brand copy.
- Next: verifier review, then v0.1.2 release carrying router-agnostic guided
  close.

### Session 031 — 2026-12-23 — g-005g verified PASS + release copy

- Independent verifier attempt 1: PASS on g-005g. Release notes now carry a
  v0.1.2 section for router-agnostic guided close and annotate the v0.1.1
  brand-hint wording; README/site/marketing copy updated to v0.1.2.
- Next: v0.1.2 release, then g-006b real user tests.

### Session 032 — 2026-12-23 — g-006b first-run clarity pass

- Added a three-step onboarding disclosure to the welcome screen and moved
  the optional webhook field behind an Advanced disclosure.
- Browser L3 verified both disclosures, no overflow and clean console.
- Next: verifier review, then tag v0.1.5 and focus on the 10 real testers.

### Session 033 — 2026-12-23 — g-006b verified PASS

- Independent verifier attempt 1: PASS. First-run onboarding and Advanced
  settings cleanup verified on fresh instances; keyboard, contrast and layout
  checks clean. Release notes gained a v0.1.5 section and version copy was
  bumped.
- v0.1.5 release published:
  https://github.com/outlander420/guardian/releases/tag/v0.1.5
- Next: focus solely on recruiting and running the 10 real testers.

### Session 034 — 2026-12-23 — v0.1.5 published

- Release run 51391101251 succeeded and published 10 installers plus
  SHA256SUMS for v0.1.5. Release notes and copy are current.
- Next: recruit and run the 10 real testers.

### Session 035 — 2026-12-23 — g-006c automated tester funnel

- Added the four requested pieces:
  1) landing-page opt-in to the tester queue,
  2) GitHub Discussion #2 as the tester queue,
  3) scheduled cron reminder,
  4) Telegram push to the owner.
- Telegram bot token and chat id stored as GitHub secrets; no token in code.
- Workflow dispatch run 51411615796 succeeded and Telegram message delivered.
- Next: recruit and run the 10 real testers.

### Session 036 — 2026-12-24 — authentic outreach copy + X journal queue

- Rewrote docs/MARKETING.md and docs/TESTER-RECRUITMENT.md in a plain
  first-person voice; removed ad-style copy and journal-style X drafts added.
- Added social/queue.json (drafts ready:false by default), social/post.py
  (OAuth2 refresh, X API v2 post, UTF-16 280 check, dry-run/list, atomic
  queue update), social/x_auth.py (OAuth2 PKCE local login), social/README.md,
  tools/test_social.py, .github/workflows/social-post.yml (daily cron at 17:00
  UTC + safe dry-run dispatch; commits posted state; optional GH_PAT for
  rotated refresh tokens).
- Verification: ./init.sh exit 0 (12 tool tests), race clean, queue valid.
- Verified social-post.yml via dry-run dispatch run 51419644604 SUCCESS
  ("No ready posts ... Mark one as ready: true first."). Next: owner creates
  X developer app, runs social/x_auth.py, adds X_CLIENT_ID/X_CLIENT_SECRET/
  X_REFRESH_TOKEN secrets; mark a draft ready to post.

### Session 037 — 2027-01-01 — senior audit hardening (`g-005h`) and v0.2.1 release prep

- Ran 4 parallel audits (backend/networking, security-reviewer, UI/UX + site
  Quick Check, desktop packaging/CI) plus independent product/policy checks.
  Fixed confirmed bugs across probe verdicts, VPN mismatch/empty-port false
  all-clear, UPnP SSRF (loopback/link-local/non-canonical, ControlURL binding),
  gateway-bound Fix/Undo, atomic Store + quarantine, watch baseline/lifecycle
  safety, token-in-fragment auth + origin checks, settings queue/UI races,
  welcome Undo history, direct vs UPnP steps, Windows WebView2 crash pre-check,
  NSIS process-kill/arch/WebView2 guards, macOS 13.0 deployment target & Dock
  reopen, bundled licenses/notices, CI `-tags desktop` and release gates,
  and stale reminder/social workflow bugs.
- Added `SECURITY.md`, `tools/check_site.py` + `test_site.py`, real Nordic
  fixture screenshots in `site/assets/screenshots/` (linked in README), and
  refreshed `PRODUCT.md`/`DESIGN.md`/`README.md`/`AGENTS.md` interface state
  from stale Braun text to Nordic Utility.
- Verification: `./init.sh` exit 0, `go vet` (normal and `-tags desktop`),
  `go test -race ./... -count=1` all ok, `go test -tags desktop ./...` ok,
  8/8 Node Worker tests, Playwright L3 (11/11 twice + welcome history/undo
  scripts), makensis amd64/arm64 0 warnings, Wine silent install/uninstall
  with running-process kill and arch guard, nfpm deb+rpm builds with LICENSE
  and OFL files.
- Independent verifier: attempt 1 FAIL (4 concrete blockers) -> all fixed;
  attempt 2 **PASS** (2027-01-01). Feature entry `g-005h` = `passing`.
- Known remaining manual items: deploy updated Worker (`cd probe && npx
  wrangler deploy`) for timeout-retry live behavior; owner `gh auth login`
  (current `gh` token returns 401); real Windows/macOS hardware smoke and
  10 user tests (`g-006` still `in_progress`).

- Release follow-through (2027-01-01): fixed missing VERSION env in new NSIS CI smoke step (commit `4d1738e`); release run `53155227573` PASS and published `v0.2.1` with all 11 assets. Local `~/.local/bin/guardian` updated to `0.2.1`.

### Session 038 — 2027-01-01 — social banner, direct OS downloads, feedback link and WinGet manifests (`g-006e`)

- Replaced opengraph.githubassets.com repo card with custom 1200x630 Nordic
  banner (`site/assets/og-image.png`) across index and all 4 guides, added
  Twitter large-image meta and manifest/apple-touch icons. Site validator
  enforces the new OG URL and PNG size.
- Added `site/download.js` direct OS download resolution on hover/focus/touch
  only (zero third-party requests on page load; fallback `/releases/latest`),
  direct per-arch buttons on install cards and stable alias assets in future
  releases (`release.yml`).
- Added app footer Send feedback link via allowlisted `/api/open-link`.
- Added `tools/gen_winget.py` and schema-validated v0.2.1 WinGet manifests in
  `packaging/winget/0.2.1/` plus submission README (browser-only PR guide).
- Verification: `./init.sh`, race tests, vet, 8 Node tests, Playwright L3 8/8
  all passed; independent verifier **PASS** attempt 1.

### Session 039 — 2027-01-02 — demo video/GIF, guide OG cards, permanent aliases and latest.json feed (`g-006f`)

- gh CLI re-authenticated by owner; used gh API for release uploads and WinGet PR.
- Uploaded 4 stable download aliases to `v0.2.1` (verified identical GitHub asset
  digests; permanent `/releases/latest/download/...` links return 302). Added
  release notes section for them.
- Built real demo video from fixture run with cursor overlay and Undo loop
  (MP4 529KB + GIF 915KB), embedded GIF in README and MP4 in site `#demo` with
  reduced-motion pause and offscreen pause. Replaced stale CSS demo text.
- Built 4 per-guide OG banners and wired guide `og:image`/`twitter:image`.
- Added `latest.json` static release feed generated by `pages.yml` on site push
  and `release` events; `download.js` resolves from same-origin `latest.json`
  in ~54ms without `api.github.com` latency.
- WinGet manifests moved to `1.28.0` (validated via ajv against official 1.28.0
  schemas); opened PR `https://github.com/microsoft/winget-pkgs/pull/525039`
  (Needs-CLA; owner to sign CLA or authorize posting agree comment).
- Checked SignPath terms: free OSS certificates exclude tools that scan for
  unprotected ports — NOT applied. Reported honestly.
- Verification: `./init.sh` direct rc=0 (23 Python tests), race tests rc=0,
  8/8 Node tests, Playwright L3 all pass. Independent verifier attempt 2 PASS.
- 2027-01-02 owner decision: leave WinGet PR `microsoft/winget-pkgs#525039` and its CLA untouched. Do not auto-sign, post CLA replies, or prompt the owner about it.


### Session 040 — 2027-01-02 — real-machine UX & speed fix (`g-005i`)

- Reproduced owner's confusion on their real Wi-Fi: ISP router runs LAN FTP
  (`Earth-2022`) which did NOT answer from outside, yet UI tagged it "Needs
  attention"; neighbor `.40` had 0 services and private random MAC but showed
  as standalone "Unknown device". WarmARP blocked 3.45s on UDP writes.
- Fixed ARP send burst deadline, single 32-wide probe pass, concurrent SSDP
  gateway discovery with MX:1 and MX-floor quiet deadline, non-blocking failed
  socket close in Worker source (needs `wrangler deploy` for live Worker).
- Fixed service tags to require confirmed exposure for "Open from internet"
  (suspected -> Unconfirmed, tested non-answering -> Wi-Fi only, untested -> On
  Wi-Fi), grouped quiet unknown neighbors with friendly privacy explanation,
  and clarified partial-check hero text. Added `/api/open-link` feedback link
  earlier (now included in 0.2.2 desktop build).
- Verified: `./init.sh` rc=0, race/vet clean, Node tests 8/8, Playwright L3
  (real LAN, exposed fixture, suspected fixture, 390px) all pass. Verifier
  attempt 2 PASS. Local desktop binary installed; tagged v0.2.2 to ship
  installers with feedback link and these improvements.
