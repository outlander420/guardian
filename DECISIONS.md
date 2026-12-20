# DECISIONS.md — guardian (working name)

Append-only decision log. Newest entry first. Format: context, decision,
alternatives rejected, consequences, evidence.

## D-G-009

- Date: 2026-12-21
- Status: Accepted
- Context: g-006 launch material needs an honest free/Pro boundary. Earlier
  drafts of `docs/VISION.md` put Keep watching behind a Pro trial, but Keep
  watching, notifications and the outside probe are already shipped as part of
  the free core and are core to the product promise.
- Decision: Keep watching, notifications (desktop and optional
  ntfy/webhook) and the outside probe stay free forever, along with find,
  fix, verify, undo and manual re-scan. Pro later adds value on top (for
  example multiple networks, exportable history and priority fix recipes)
  without removing or restricting any shipped free feature. Pro is not built
  yet (g-007).
- Alternatives rejected: moving Keep watching behind a trial or paywall
  (breaks the "it stays closed" promise and the no-dark-patterns rule);
  leaving the earlier vision wording in place (contradicts what the app
  already ships free).
- Consequences: `docs/VISION.md` and `README.md` describe the same boundary;
  the landing page repeats it plainly; g-007 must only add new Pro value.
- Evidence: `docs/VISION.md` "Who pays"; `README.md` "Free and Pro";
  `site/index.html`; user instruction for g-006a (2026-12-21).

## D-G-008

- Date: 2026-12-21
- Status: Accepted
- Context: g-005e needs a per-user single-instance guard. Linux/macOS can use
  `flock`, but Windows needs `LockFileEx`. The project already depends on
  `golang.org/x/sys v0.15.0` indirectly through `fyne.io/systray`.
- Decision: Promote `golang.org/x/sys v0.15.0` to a direct dependency and use
  `x/sys/windows` for `LockFileEx` inside `internal/singleinstance`. Keep the
  version pinned and the API surface narrow (acquire/reject/release).
- Alternatives rejected: `exec`-based `reg.exe`/`tasklist` checks (fragile,
  slower, locale-dependent); shelling out to `powershell` (adds latency and
  failure modes); a TCP port lock (port squatting already handled elsewhere).
- Consequences: `go.mod` now lists `golang.org/x/sys` as direct; Linux/macOS
  still use `flock`; Windows build links the pinned syscall package.
- Evidence: `internal/singleinstance/lock_windows.go`;
  `internal/singleinstance/instance_test.go`; `docs/SPEC-g005e.md`;
  verifier attempt 1 PASS 2026-12-21.

## D-G-007

- Date: 2026-12-20
- Status: Accepted
- Context: g-005 needs a native window, tray icon and installers for Windows,
  macOS and Linux on a zero budget, while keeping Go stdlib-first and the
  embedded vanilla UI with no frontend build step. Upstream
  `webview/webview_go` is stale and hard-codes the removed WebKitGTK 4.0
  pkg-config; Wails v3 is a large new framework and its Linux default needs
  GTK4/WebKitGTK 6.0.
- Decision: Add two pinned dependencies for the desktop build only:
  `github.com/GopeedLab/webview_go v0.0.0-20261206135242-1426ed21a877` (MIT,
  maintained fork using `webkit2gtk-4.1` and exposing window events) and
  `fyne.io/systray v1.12.2` (Apache-2.0, D-Bus tray on Linux, Cocoa on macOS,
  native on Windows). Build behind the `desktop` Go build tag so normal
  `go test ./...` stays cgo-free; start-at-login uses a new stdlib-only
  `internal/autostart` package. Package with free GitHub-hosted runners
  (`ubuntu-22.04`, `ubuntu-22.04-arm`, `macos-15`, `macos-15-intel`,
  `windows-2025`; Windows arm64 cross-compiled with llvm-mingw), `nfpm
  v2.49.2` for deb/rpm, NSIS for Windows, `hdiutil` + ad-hoc `codesign` for
  macOS, and `--smoke` webview-load self-tests in CI. No paid signing.
- Alternatives rejected: upstream `webview/webview_go` (WebKitGTK 4.0
  removed on modern distros); Wails v2/v3 (maintenance mode or heavy new
  framework/GTK4 requirement); Electron/Tauri (extra toolchains, large
  binaries); AppImage (FUSE2 and host WebKitGTK dependencies); paid code
  signing/notarization (violates zero-budget constraint; documented manual
  approval instead).
- Consequences: desktop binaries are built only with `-tags desktop` and
  cgo; unsigned builds trigger Gatekeeper/SmartScreen once (documented);
  Linux builds target glibc 2.35+ (Ubuntu 22.04 baseline) and require
  WebKitGTK 4.1/GTK3; macOS minimum is 13.0 (Go 1.27 requirement); closing
  the window exits the app while the tray is present.
- Evidence: `.github/workflows/release.yml`; `internal/desktop`;
  `internal/autostart`; `packaging/`; research report 2026-12-20 (GopeedLab
  fork, fyne systray, runner labels and package versions); CI run to be
  recorded in feature_list.json g-005.

## D-G-006

- Date: 2026-12-20
- Status: Accepted
- Context: D-G-005 pinned the Braun Functionalism world with an initial
  palette/type set; the owner still found the UI AI-made and asked for
  typography and motion work. Subframe was added as the design source of
  truth and used to explore a split results header.
- Decision: Keep the Braun Functionalism world but supersede D-G-005's
  tokens and type: cool pale grey-green flat matte ground (#E7E8E2), neutral
  panels (#F6F6F2), flat graphite reading tile (#171815), Schibsted Grotesk
  variable + IBM Plex Mono (bundled OFL), ruled report layout, and
  readout-style motion (clip-path reveal, one-shot scan beam per step, figure
  roll from previous value, finding stagger, breathing watch lamp) with a
  reduced-motion path. Results use a split header: compact readout tile beside
  an oversized editorial verdict sentence. Hover styles are gated to
  `@media (hover: hover)`.
- Alternatives rejected: keeping the warm cream palette (flagged as an
  AI-default surface); dashboard hero card with floating shadowed cards;
  generic fade-up on every section.
- Consequences: DESIGN.md, PRODUCT.md and ui tokens updated; contrast ratios
  recomputed; single colour scheme retained; Subframe project
  9c6a3254975d holds the imported tokens and exploration page.
- Evidence: DESIGN.md; PRODUCT.md; guardian commits cf89854, 1b4bcf1;
  Subframe project 9c6a3254975d ("Results — split readout"); verifier
  attempt 6 PASS for v5.

## D-G-005

> Superseded (tokens and type): see D-G-006.

- Date: 2026-12-20
- Status: Accepted
- Context: The owner rejected two earlier interface directions (editorial
  "household notice" and mainstream blue/white consumer-app) as still feeling
  AI-generated, and pinned a catalog style from the Interfaces collection
  instead: Braun Functionalism (style 14).
- Decision: Adopt Braun Functionalism as the interface direction: pale enamel
  housing (#EAEAE3), raised panels (#F1F1EB), dark recessed display (#292E2D,
  ink #F0F0DF) for readings, round tactile keys for actions, orange (#CE4D20)
  as the single signal colour, green (#597651) lamp, Helvetica Neue stack,
  numbered section labels, single colour scheme (no dark-mode toggle). Written
  into DESIGN.md and PRODUCT.md.
- Alternatives rejected: keeping the blue/white consumer-app v2 (rejected by
  owner); adding a dark variant to Braun (the style guide prescribes a single
  scheme and the dark display carries the contrast); other catalog candidates
  (Swiss Style, Ulm, Instrumentation, Domestic Futurism) were considered and
  Braun best matched a domestic instrument for non-technical households.
- Consequences: theme toggle and bundled/system dark variables removed;
  interface tests assert single-scheme CSS; future UI work inherits Braun.
- Evidence: DESIGN.md, PRODUCT.md, user message 2026-12-20 with the Interfaces
  collection URL; built UI screenshots (welcome, scanning, results, watch).

## D-G-004

- Date: 2026-12-20
- Status: Accepted
- Context: D-G-001, VISION.md and AGENTS.md originally described
  "HMAC-signed one-time tokens" for the external probe. A shared secret inside
  an open-source client binary is public and adds no protection; the real
  safety property is that the probe Worker only ever connects to the
  requester's own public address (CF-Connecting-IP) and accepts no target
  address. Verifier attempt 1 on g-002 flagged the docs/code mismatch.
- Decision: The probe Worker probes only CF-Connecting-IP (never a
  client-supplied address), caps ports at 20 and uses a 2s connect timeout.
  The agent sends a random per-request nonce; the Worker echoes it and the
  client rejects responses whose nonce does not match (request/response
  binding, not a security boundary). This supersedes the signed-token wording
  in D-G-001, VISION.md and AGENTS.md.
- Alternatives rejected: shared HMAC secret in the open-source binary (not
  secret); server-issued tokens (anyone can request one; no stronger than IP
  binding); accounts (breaks the zero-cost, no-account promise).
- Consequences: AGENTS.md constraint 2, VISION.md stack/risks, probe/README.md,
  SPEC-g002 and feature_list g-002 wording updated to requester-IP-only plus
  nonce echo; probe client rejects missing/wrong nonce echoes.
- Evidence: internal/probe/probe.go, probe/worker.js, probe_test.go,
  verifier g-002 attempt 1 issue 2.

## D-G-003

- Date: 2026-12-20
- Status: Accepted
- Context: The project needs a public open-source license before the first
  GitHub push (open-core model; free core must stay open, competitors should
  not be able to ship closed hosted forks).
- Decision: License the project AGPL-3.0 (`LICENSE` fetched from the GitHub
  license API, SPDX `AGPL-3.0`). Revisit only before the first public launch
  if a permissive license is preferred; after launch it needs contributor
  consent.
- Alternatives rejected: MIT/Apache-2.0 (allows closed hosted forks of the
  free core); no license (not open source).
- Consequences: Every distributed modified version must stay AGPL; the
  offline Pro license keys (g-007) live in clearly separated Pro features
  while the core stays free.
- Evidence: `guardian/LICENSE`; `docs/VISION.md` "Who pays"; user request to
  create a public GitHub repo (2026-12-20).

## D-G-002

- Date: 2026-12-20
- Status: Accepted
- Context: User feedback: most people are non-technical and naive; they do
  not understand a CLI and need a simple, easy-to-manoeuvre interface for
  everything. The earlier MVP put the UI at g-005 (late) and the CLI first.
- Decision: Make the app window the product and the UI a first-class
  constraint: every feature ships as a vertical slice with plain-language
  screens (g-001 guided app + discovery; g-002 exposure cards; g-003 Fix it
  for me; g-004 Keep watch; g-005 native desktop packaging/installers). The
  CLI is developer-only; no terminal steps or jargon in any user flow; the
  free core (find, fix, verify, undo, manual re-scan) is never paywalled.
  Release packaging wraps the local UI in a native OS-webview window;
  development runs the same UI in a browser.
- Alternatives rejected: CLI-first MVP with a late web UI (fails the
  non-technical audience); separate late dashboard feature (UI would be
  bolted on); Electron/Tauri (extra toolchains; Go + embedded vanilla UI keeps
  one binary and zero build step); paywalling the fix action (breaks trust).
- Consequences: Feature list restructured g-001..g-008 (g-001 in progress);
  docs/VISION.md rewritten with experience principles; docs/SPEC-g001.md
  defines the UI/API contract; every future feature's verification must
  include a plain-language UI path.
- Evidence: User message 2026-12-20 ("most people are non technical and
  naive... simple and easy to manuaver interface for everything");
  docs/VISION.md "Experience principles"; guardian/AGENTS.md constraints 4-6.

## D-G-001

- Date: 2026-12-20
- Status: Accepted
- Context: The user wants an ambitious, outcome-delivering product (it does
  the job for the user, not just hands over a report or tool), zero cash
  budget, global shippable, solving a problem millions face with thin
  competition. Round-2 ideas CleanExit and LeakCheck were both liked; round 1
  was rejected as not ambitious enough. The build-time model (Muse) is
  temporary and cannot be a runtime dependency.
- Decision: Build Guardian — an autonomous security agent for home and
  small-office networks that finds internet-exposed devices/services (launch
  wedge: AI services on the LAN + UPnP/IPv6 exposure), fixes what it can
  itself, verifies the fix from outside, and keeps watching. Go single-binary
  agent with embedded local web UI; Cloudflare Worker free tier for the
  external reachability probe with HMAC one-time tokens; open-core; no runtime
  cloud dependency or paid API; Muse used only at build time.
- Alternatives rejected: CleanExit as first product (crowded adjacent market,
  third-party response latency, email OAuth/deliverability friction; kept as
  future module g-008); report-only scanner (not outcome-first); Python MVP
  then Go rewrite (wasteful; Go gives a cross-platform single binary and fits
  networking); Firewalla-style hardware (needs capital).
- Consequences: Go toolchain required for development (installed to
  `~/.local/go1.27.5`, symlinked in `~/.local/bin`); the agent needs an
  always-on host (laptop, Raspberry Pi); auto-fix limited to UPnP/NAT-PMP
  first with guided fixes otherwise; external probe bounded by free-tier
  Worker limits; product name is a working title.
- Evidence: `docs/VISION.md`; Dec 2026 search-level landscape research —
  exposed OpenClaw instances reported as 42,665 (`clawctl.com`) and 135,000+
  (`myopenclaw.cloud`), secondary sources; OSS pieces
  `github.com/Enigmacker/lastpatch`, `github.com/playwjj/wanhound`,
  `github.com/qmmughal/internet-monitor`, `github.com/R167/netcheck`; no
  consumer outcome agent found; user message 2026-12-20.
