# Guardian (working name)

An autonomous security agent for your home and small-office network: it finds
what is exposed to the internet, fixes it, verifies the fix from outside, and
keeps watching.

**Status:** g-001..g-004 passing, g-005 desktop packaging implemented and
CI-verified — Braun Functionalism interface (split readout results header,
Schibsted Grotesk + IBM Plex Mono), exposure verdicts (UPnP IGD router
mappings + requester-IP-only probe), **Fix it for me** (one-click close,
outside re-check, Undo, guided steps), **Keep watching** (scheduled
re-checks, automatic fixes for new openings, in-app alerts, optional ntfy /
webhook push, persistent history), and native desktop builds with tray icon,
start-at-login and installers for Windows, macOS and Linux.

- Product truth: [`PRODUCT.md`](PRODUCT.md)
- Product brief: [`docs/VISION.md`](docs/VISION.md)
- Interface direction: [`DESIGN.md`](DESIGN.md) (Braun Functionalism)
- Slice contracts: [`docs/SPEC-g001.md`](docs/SPEC-g001.md), [`docs/SPEC-g002.md`](docs/SPEC-g002.md), [`docs/SPEC-g003.md`](docs/SPEC-g003.md), [`docs/SPEC-g004.md`](docs/SPEC-g004.md), [`docs/SPEC-g005.md`](docs/SPEC-g005.md)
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

## Desktop app and installers

Release builds wrap the same local UI in a native OS webview window with a
tray icon and a **Start Guardian when I sign in** option (in the Keep watching
panel when running the desktop build).

Download from [GitHub Releases](https://github.com/outlander420/guardian/releases):

- **Windows**: `Guardian-Setup-<version>-windows-amd64.exe` (or `arm64`)
- **macOS**: `Guardian-<version>-macos-arm64.dmg` (or `amd64`)
- **Linux**: `Guardian-<version>-linux-amd64.deb` / `.rpm` / `.tar.gz` (or
  `arm64`); needs GTK 3 and WebKitGTK 4.1 (`libgtk-3-0`,
  `libwebkit2gtk-4.1-0` on Debian/Ubuntu; `gtk3`, `webkit2gtk4.1` on Fedora).

The builds are unsigned because the project has zero budget. On macOS,
approve Guardian once in **System Settings > Privacy & Security > Open
Anyway**. On Windows, if SmartScreen appears choose **More info > Run
anyway**. Verify downloads against `SHA256SUMS` on the release page.

If you enabled **Start Guardian when I sign in**, the per-user login entry is
removed by the Windows uninstaller; on Linux remove
`~/.config/autostart/guardian.desktop` and on macOS remove
`~/Library/LaunchAgents/com.guardian.desktop.plist` (or turn the option off
before uninstalling).

Build the desktop binary locally (needs a C compiler plus GTK 3/WebKitGTK 4.1
on Linux, or Xcode command line tools on macOS, or MinGW gcc on Windows):

```sh
CGO_ENABLED=1 go build -tags desktop -o dist/guardian ./cmd/guardian
./dist/guardian --fixture docs/fixtures/demo.json
```

`--smoke` opens the native window, waits for the embedded UI to load, and
exits 0 (used by CI). Release packaging lives in `packaging/` and
`.github/workflows/release.yml`; pushing a `v*` tag publishes all packages.

### Fresh-machine smoke checklist

1. Download the installer for your OS from the release page and check its
   SHA256 against `SHA256SUMS`.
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
- `internal/notify/` — ntfy / JSON webhook push notifications
- `internal/autostart/` — start-at-login entries (Linux XDG, macOS LaunchAgent, Windows HKCU Run)
- `internal/desktop/` — native webview window + tray shell (built with `-tags desktop`)
- `ui/` — embedded vanilla HTML/CSS/JS interface (Braun Functionalism; bundled Schibsted Grotesk + IBM Plex Mono fonts, no external requests)
- `packaging/` — Linux nfpm/desktop entry, macOS app/DMG script, Windows NSIS installer
- `probe/` — Cloudflare Worker source + deploy notes (free plan)
- `tools/` — build-time tooling (never shipped)
- `docs/` — vision, specs, demo fixture

> Working name only; final brand to be chosen before launch. Licensed under
> AGPL-3.0 (see `LICENSE`).
