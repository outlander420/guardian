# SPEC-g005 — Native desktop packaging and installers

Status: passing (g-005).

## User-visible behavior

Users download one installer per OS (Windows, macOS, Linux; amd64 and arm64
where hosted runners allow), double-click it, and Guardian opens in a native
window with its tray/menu-bar icon and a start-at-login option. There is no
terminal, no visible localhost URL, and no account.

## Scope

### Native shell (`-tags desktop`)

- `internal/desktop` (compiled only with the `desktop` build tag) wraps the
  existing local server and embedded UI in a native OS webview using
  `github.com/GopeedLab/webview_go` (maintained fork with WebKitGTK 4.1
  support; pinned `v0.0.0-20261206135242-1426ed21a877`) and
  `fyne.io/systray v1.12.2` (Linux D-Bus StatusNotifierItem, Windows native,
  macOS Cocoa).
- `cmd/guardian` keeps the browser flow for development (`!desktop`). With
  `-tags desktop` it creates `internal/autostart.Manager`, sets
  `server.Config{Desktop: true, Autostart: manager}`, starts the same
  `127.0.0.1` server on a free port (`--port 0` in packaged smoke; default
  8787 with next-free-port fallback), and opens the native window at that
  URL. The window title is "Guardian"; default size 1120x820.
- Tray menu: **Open Guardian** (focuses the window), **Start Guardian when I
  sign in** (checkable, syncs `internal/autostart`), **Quit Guardian**. The
  tray is initialized with the app icon (`tray.png`/`tray-template.png` on
  macOS, `tray.ico` on Windows). Closing the window hides it to the tray so
  Guardian keeps running; Quit Guardian exits (close-to-tray and the
  single-instance guard are specified in `docs/SPEC-g005e.md`).
- `--autostart` is accepted by the login entry; `--smoke` is the CI
  self-test: it binds a JS callback, waits for the real page `load` event in
  the webview, fails on native `load-error` or a 20s timeout, and exits 0
  only after the local UI loaded.

### Start at login

- `internal/autostart` (stdlib only):
  - Linux: `$XDG_CONFIG_HOME/autostart/guardian.desktop` (or
    `~/.config/autostart/guardian.desktop`) with
    `Exec="<binary>" --autostart`, `Terminal=false`.
  - macOS: `~/Library/LaunchAgents/com.guardian.desktop.plist` with
    `ProgramArguments = [binary, --autostart]`, `RunAtLoad=true`,
    `KeepAlive=false`.
  - Windows: `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` value
    `Guardian = "<binary>" --autostart` via `reg.exe`.
  - `Enabled()`/`Set(bool)` are idempotent; paths and the Windows runner are
    injectable for tests.
- Server: `GET /api/desktop` (token) returns `{desktop,
  autostart_available, autostart_enabled}`; `POST /api/autostart`
  (token, `{enabled: bool}`) updates the login entry, returns the new state,
  501 when no controller is configured (browser dev), 400 on invalid body,
  500 on OS failure.
- UI: the Keep watching panel shows **Start Guardian when I log in** only
  when `/api/desktop` reports `autostart_available`; toggling posts to
  `/api/autostart` and reverts with a banner on failure.

### Packaging

- Linux (built on `ubuntu-22.04` and `ubuntu-22.04-arm` for glibc 2.35
  baseline; deps `libgtk-3-dev`, `libwebkit2gtk-4.1-dev`, `xvfb`,
  `dbus-x11`): `Guardian-<version>-linux-<arch>.tar.gz` (binary, LICENSE,
  README), `.deb` and `.rpm` via `nfpm v2.49.2` with `/usr/bin/guardian`,
  `.desktop` entry, hicolor icons 16-512px; deb depends on `libgtk-3-0` and
  `libwebkit2gtk-4.1-0`, rpm on `gtk3` and `webkit2gtk4.1`.
- macOS (built on `macos-15` arm64 and `macos-15-intel` amd64): `Guardian.app`
  bundle with `Info.plist` (bundle id `com.guardian.desktop`, minimum macOS
  13.0, `icon.icns`), ad-hoc signed with `codesign --force --deep --sign -`,
  packaged into `Guardian-<version>-macos-<arch>.dmg` with an Applications
  link via `hdiutil`.
- Windows (built on `windows-2025` amd64; arm64 cross-compiled on
  `windows-2025` with llvm-mingw 20261215 `aarch64-w64-mingw32-gcc`):
  per-user NSIS installer `Guardian-Setup-<version>-windows-<arch>.exe`
  installing to `%LOCALAPPDATA%\Programs\Guardian`, Start Menu and Desktop
  shortcuts, uninstaller, and HKCU Add/Remove Programs entry. GUI binaries
  build with `-ldflags "-H=windowsgui"` so no console appears.
- Signing: zero-budget builds are unsigned/un-notarized. macOS users approve
  once in System Settings > Privacy & Security > Open Anyway; Windows
  SmartScreen shows More info > Run anyway. This is documented, not hidden.

### CI (`.github/workflows/release.yml`)

- Trigger: tags `v*` (publishes GitHub Release with all artifacts and
  `SHA256SUMS`) and `workflow_dispatch` with a version input (artifacts only).
- Matrix: Linux amd64/arm64, macOS arm64/amd64, Windows amd64/arm64.
- CI smoke: Linux amd64/arm64 under `dbus-run-session -- xvfb-run` with
  `--smoke`; Windows amd64 via `--smoke` in a real desktop session; macOS
  arm64/amd64 via `--smoke`. Windows arm64 is build-only (arm64 hosted
  runners are non-interactive); DMG contents and `codesign --verify` are
  checked on macOS. A manual fresh-machine checklist lives in `README.md`.

## Out of scope

Paid code signing/notarization, auto-update, AppImage (FUSE2 + host WebKitGTK
dependency), MSI/MSIX, Windows arm64 GUI smoke, and installer signing.

## Verification

- `./init.sh` (103 Go tests incl. `internal/autostart` and server desktop
  endpoints, 7 Python tool tests, gofmt, vet); `go test -race ./... -count=1`
  is run separately and by `.github/workflows/ci.yml`.
- GitHub Actions run of `release.yml` (workflow_dispatch) builds all six
  targets, runs smoke on Linux/macOS/Windows x64, verifies DMG signature and
  uploads all packages; tag run publishes a GitHub Release.
- Manual fresh-machine checklist in `README.md` for signed-out user install
  per OS.
