# Guardian (working name)

An autonomous security agent for your home and small-office network: it finds
what is exposed to the internet, fixes it, verifies the fix from outside, and
keeps watching.

**Status:** g-001..g-005 and audit-hardening slice g-005h implemented —
Nordic Utility interface (Schibsted Grotesk + IBM Plex Mono, daylight cards,
cobalt actions), exposure verdicts (UPnP IGD router mappings +
requester-IP-only outside probe, with partial/mismatch status that never
claims a blanket all-clear), **Fix it for me** (close on the originating
router only, router-table + outside re-check, Undo, router-agnostic steps),
**Keep watching** (scheduled re-checks, baseline-safe first pass, confirmed-only
auto-fix, in-app alerts, optional webhook/desktop notifications, persistent
Undo history), and native desktop builds with tray icon, start-at-login and
installers for Windows, macOS and Linux on
[GitHub Releases](https://github.com/outlander420/guardian/releases/latest).
A free browser-only outside check also runs on the
[landing page](https://outlander420.github.io/guardian/#quick-check-section).

![Guardian on demo data: find two openings, close one, then Undo](site/assets/screenshots/demo.gif)

- Product truth: [`PRODUCT.md`](PRODUCT.md)
- Product brief: [`docs/VISION.md`](docs/VISION.md)
- Interface direction: [`DESIGN.md`](DESIGN.md) (Nordic Utility)
- Release notes: [`docs/RELEASE-NOTES.md`](docs/RELEASE-NOTES.md)
- Landing page: [`site/index.html`](site/index.html) (plain static HTML/CSS, deployed to GitHub Pages by `.github/workflows/pages.yml` on push to master; live at <https://outlander420.github.io/guardian/>)
- 30-second demo script: [`docs/DEMO.md`](docs/DEMO.md); preview illustration [`site/assets/demo.svg`](site/assets/demo.svg)
- User-test kit: [`docs/USER-TEST-SCRIPT.md`](docs/USER-TEST-SCRIPT.md) and blank notes template [`docs/USER-TEST-NOTES.md`](docs/USER-TEST-NOTES.md) (10 non-technical participants; **no sessions have been run yet**)
- Tester recruitment plan: [`docs/TESTER-RECRUITMENT.md`](docs/TESTER-RECRUITMENT.md) (who to ask, what to send, what to track)
- Marketing playbook: [`docs/MARKETING.md`](docs/MARKETING.md) (channels, ready-to-post copy, 7-day plan)
- Slice contracts: [`docs/SPEC-g001.md`](docs/SPEC-g001.md), [`docs/SPEC-g002.md`](docs/SPEC-g002.md), [`docs/SPEC-g003.md`](docs/SPEC-g003.md), [`docs/SPEC-g004.md`](docs/SPEC-g004.md), [`docs/SPEC-g005.md`](docs/SPEC-g005.md), [`docs/SPEC-g005d.md`](docs/SPEC-g005d.md), [`docs/SPEC-g005e.md`](docs/SPEC-g005e.md), [`docs/SPEC-g005f.md`](docs/SPEC-g005f.md)
- External probe: [`probe/README.md`](probe/README.md)
- Decisions: [`DECISIONS.md`](DECISIONS.md)

## Free and Pro

Free forever (open source): full scan, plain-language results, Fix it for
me, external verification, undo, manual re-scan, **Keep watching**,
notifications (desktop and optional ntfy/webhook) and the outside probe.
None of these are moved behind a paywall (D-G-009).

Pro is not built yet. When it arrives it adds value on top, for example
multiple networks, exportable history and priority fix recipes, without
removing or restricting any shipped free feature.

## Spread the word

The fastest way to help is to share the landing page in one or two places you
already use.

- Ready-to-post copy: [`docs/MARKETING.md`](docs/MARKETING.md)
- Tester recruitment plan: [`docs/TESTER-RECRUITMENT.md`](docs/TESTER-RECRUITMENT.md)
- Tester queue: <https://github.com/outlander420/guardian/discussions/2>
- Feedback & ideas: <https://github.com/outlander420/guardian/discussions/3>
- Release updates: <https://github.com/outlander420/guardian/releases.atom>
- Landing page: <https://outlander420.github.io/guardian/>
- X/Twitter journal queue + cron setup: [`social/README.md`](social/README.md)
- Release checklist: [`docs/RELEASE-CHECKLIST.md`](docs/RELEASE-CHECKLIST.md)

The landing page also has one-click **Share on X / Reddit / Telegram /
LinkedIn** buttons in the footer.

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

The Keep watching panel remembers your choices in the config folder next to
the fix history (`<config dir>/guardian/settings.json`): how often to check
(every 15 minutes, every hour or daily), whether to send a desktop message when
something changes, and an optional webhook URL (`--notify-url` or
`GUARDIAN_NOTIFY_URL` still override it). Turning watching on or off is saved
too, so Guardian resumes watching on the next launch.

The app is local-only: the UI and API are bound to `127.0.0.1` and the API
requires a per-session token. The token is passed in the startup URL
fragment (`#token=...`, which browsers never send over HTTP), stripped from
the address bar immediately and kept in that tab's `sessionStorage`. If a probe URL is
configured, the agent sends only the candidate port numbers and a random nonce
to that probe service; files, device names and local addresses stay on the
machine. The probe only ever checks the requester's own public address.

## Desktop app and installers

Release builds wrap the same local UI in a native OS webview window with a
tray icon and a **Start Guardian when I sign in** option (in the Keep watching
panel when running the desktop build).

Closing the native window hides Guardian to the tray/menu bar so it keeps
watching; **Open Guardian** brings the window back and **Quit Guardian** stops
it. A second launch prints `Guardian is already running.` and exits without
starting another server or tray icon. Closing to tray uses each OS's native
window hook (GTK on Linux, `NSWindow` on macOS, Win32 on Windows), so it works
on all three; on Linux the tray needs a desktop with StatusNotifierItem
support (GNOME needs an extension), and close/tray clicks stay on the manual
checklist below because headless CI only checks that the UI loads.

The packaging pipeline in `.github/workflows/release.yml` builds and
CI-verifies packages for all six targets: Windows amd64/arm64, macOS
amd64/arm64 and Linux amd64/arm64. Download the newest tagged build from
**[Latest release](https://github.com/outlander420/guardian/releases/latest)**
(see [`docs/RELEASE-NOTES.md`](docs/RELEASE-NOTES.md) for release history). Each release contains:

- **Windows**: `Guardian-Setup-<version>-windows-amd64.exe` (or `arm64`)
- **macOS**: `Guardian-<version>-macos-arm64.dmg` (or `amd64`)
- **Linux**: `Guardian-<version>-linux-amd64.deb` / `.rpm` / `.tar.gz` (or
  `arm64`); `.deb`/`.rpm` need GTK 3 and WebKitGTK 4.1 (`libgtk-3-0`,
  `libwebkit2gtk-4.1-0` and `libnotify-bin` on Ubuntu 24.04+ / Debian 12+;
  `gtk3`, `webkit2gtk4.1`, `libnotify` on Fedora). The `.tar.gz` is a raw
  binary archive for manual use. Use the tray in environments with
  StatusNotifierItem/AppIndicator support.
- Windows installers need Microsoft's free WebView2 Runtime (preinstalled on
  most Windows 10/11 PCs; Guardian checks for it and links the official
  Microsoft download if missing). macOS DMGs require macOS 13+.

The builds are unsigned because the project has zero budget. On macOS,
approve Guardian in **System Settings > Privacy & Security > Open
Anyway**. On Windows, if SmartScreen appears choose **More info > Run
anyway**. Approval applies per downloaded unsigned release, so a new release
may ask again. Verify downloads against `SHA256SUMS` in the release/artifact.

To avoid leaving a login entry behind on Linux or macOS, open Guardian and
turn off **Start Guardian when I log in** before uninstalling (the Windows
uninstaller removes its own login entry automatically). On macOS move
`Guardian.app` into `/Applications` before enabling start at login; Guardian
refuses to register ephemeral DMG/translocation paths.

Build the desktop binary locally (needs a C compiler plus GTK 3/WebKitGTK 4.1
on Linux, or Xcode command line tools on macOS, or MinGW gcc on Windows):

```sh
CGO_ENABLED=1 go build -tags desktop -o dist/guardian ./cmd/guardian
./dist/guardian --fixture docs/fixtures/demo.json
```

`--smoke` opens the native window, waits for the embedded UI to load, and
exits 0 (used by CI). Release packaging lives in `packaging/` and
`.github/workflows/release.yml`; pushing a `v*` tag publishes all packages to
a GitHub Release.

### Fresh-machine smoke checklist

1. Use the installer artifact for your OS from the release (or a CI run) and
   check its SHA256 against `SHA256SUMS`.
2. Install and launch from the Start Menu / Applications / app launcher; no
   terminal opens and no localhost URL is shown.
3. Confirm the Guardian window loads the welcome screen and the tray/menu-bar
   icon is present (Open Guardian, Start Guardian when I sign in, Quit
   Guardian).
4. With the demo fixture or a real network: scan, open Show me how, Fix it
   for me, Undo, toggle Keep watching, and toggle Start Guardian when I sign
   in; sign out and back in to confirm Guardian starts at login.
5. Quit from the tray; confirm the process and tray icon are gone.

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
- `internal/notify/` — ntfy / JSON webhook push notifications and native desktop notifications
- `internal/settings/` — persisted keep-watch settings (cadence, desktop messages, webhook URL)
- `internal/autostart/` — start-at-login entries (Linux XDG, macOS LaunchAgent, Windows HKCU Run)
- `internal/desktop/` — native webview window + tray shell (built with `-tags desktop`)
- `ui/` — embedded vanilla HTML/CSS/JS interface (Braun Functionalism; bundled Schibsted Grotesk + IBM Plex Mono fonts, no external requests)
- `packaging/` — Linux nfpm/desktop entry, macOS app/DMG script, Windows NSIS installer
- `site/` — static landing page for GitHub Pages (plain HTML/CSS, bundled fonts, no build step)
- `probe/` — Cloudflare Worker source + deploy notes (free plan)
- `tools/` — build-time tooling (never shipped)
- `docs/` — vision, specs, demo fixture, demo script and user-test kit

> Working name only; final brand to be chosen before launch. Licensed under
> AGPL-3.0 (see `LICENSE`).
