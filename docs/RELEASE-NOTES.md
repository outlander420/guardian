# Guardian release notes

## v0.2.2 — 2027-01-02

Usability and speed pass focused on real-home confusion ("FTP needs attention" that is only local, and "Unknown device" that is just a phone using a private Wi-Fi MAC) plus scan-time bottlenecks.

### Clearer, less alarming results
- LAN-only services are no longer tagged "Needs attention". A service is labelled **Open from internet** (orange warning) only when an exposure card matches it; otherwise FTP/other risky services are **Wi-Fi only** and AI services **AI service** with a plain line stating whether the outside check reached it or it only answers inside Wi-Fi. Router-local risky services (like FTP) include an optional "Open router settings" button.
- Nameless devices with no detected services are grouped into a calm disclosure ("N other Wi-Fi devices: nothing open on them") explaining that phones/tablets/smart plugs do this for privacy, rather than showing a standalone "Unknown device" card. Named unknown vendors render as `<Vendor> device`.
- Partial outside check with zero answering ports now says **"None of the tested ports answered from outside."** instead of an alarming warning headline, and explains what partial means.
- Added footer **Send feedback** link (opens GitHub Discussion via allowlisted `/api/open-link` in the system browser without navigating away from the app).

### Faster scans (measured on a real Wi-Fi LAN)
- ARP warm-up UDP send burst is now write-deadline bounded and stops on backpressure instead of blocking in `WriteToUDP` for ~3.5s (step 1 warm time measured **3.55s -> 0.59s** on this network).
- Port probing runs in **one combined pass** (AI specs first on shared ports so priority is unchanged and port 8080 isn't probed in two waves) at default concurrency **32** (was 8), with per-device port dedup.
- SSDP gateway discovery runs **concurrently** with local device probing (`Pipeline.Scan`), uses `MX: 1`, and exits after a 450ms quiet window once gateways answer (1.3s cap instead of 2s).
- Worker `probe/worker.js` no longer blocks failed/timed-out results awaiting `socket.close()` (up to ~1s saved per timed-out port attempt once Worker is deployed). App and site remain compatible with the previously deployed Worker.
- Measured full real scan on test Wi-Fi: **9.91s -> 4.48–4.50s** with identical devices, services, exposures and outside-check status.


## v0.2.1 — 2027-01-01

Nordic Utility catch-up release plus a full senior code/security/UX/packaging audit (`g-005h`).
`v0.2.0` installers predated the Nordic interface and several router/Undo/security fixes; `v0.2.1` ships all of them.

### What changed for users
- **Nordic Utility interface** on app and landing page; primary landing action is the free no-install online check, with OS-specific install cards linking `/releases/latest` and clearer amd64/arm64 filenames.
- **Honest outside-check verdicts**: zero-port checks never show green All clear; VPN/public-IP mismatch, unreadable router port-forward lists and over-cap checks show `Partial check` with an explanation. Probe timeouts are retried once in the Worker and described as "did not answer from outside", never "closed". Fix verification re-reads the router mapping table and checks from outside; unverified fixes never produce the green All clear state.
- **Safer auto-fix and watch lifecycle**: background auto-fix only touches outside-confirmed findings; restarting Guardian with watching enabled establishes a baseline first (never auto-closes pre-existing rules); transient router/SSDP misses do not emit false "No longer open" alerts; `auto_fix` choice is persisted.
- **Fix and Undo reliability**: findings carry a gateway-specific ID and delete only on their originating router; Undo never restores onto a differently named sibling router; double-Undo serialized; Undo offered on deleted-but-failed actions and directly from the welcome screen; corrupt `history.json` is quarantined rather than switching history to memory-only.
- **Security hardening**: local API token delivered in URL fragment (never embedded in HTML) and cross-site/cross-port browser requests rejected; UPnP production requests block loopback/link-local/non-canonical IP addresses and bind ControlURL to the description IP; manual steps for direct vs UPnP findings corrected.

### Packaging and CI
- Windows: WebView2 pre-check with plain-language download link and native fatal-error dialog (no silent vanish under `-H=windowsgui`); NSIS arch guard, running-process kill via `taskkill` before install/uninstall, WebView2 prompt; silent install/uninstall smoke-tested in release CI. Release CI also runs silent install/uninstall on Windows amd64.
- macOS: `MACOSX_DEPLOYMENT_TARGET=13.0` enforced (Mach-O `minos` checked in CI); Dock-icon reopen after close-to-tray; refuses start-at-login from DMG/App Translocation paths.
- Linux: `libnotify-bin`/`libnotify` dependency added; `LICENSE` and font OFL license texts shipped in every package and embedded in the binary; `THIRD-PARTY-NOTICES.md` corrected (webview/WebView2 attributions).
- CI: `-tags desktop` vet/test/build job added; `release.yml` runs tests/race/site checks and requires `GUARDIAN_PROBE_URL` before building; least-privilege release permissions; `tester-reminders.yml` points to `releases/latest` with real newlines; `social-post.yml` always saves rotated X refresh tokens and rebases before push.

### Still manual / known limitations
- Builds are unsigned (Windows SmartScreen / macOS Privacy & Security approval per release). macOS needs Gatekeeper approval manually (official Homebrew cask not eligible until notarized).
- Probe Worker updates in `probe/worker.js` require `npx wrangler deploy` by the owner; desktop and site clients work with both current and updated Worker.
- Real hardware Windows/macOS tray/autostart cycles and 10 non-technical user tests remain open (`g-006`).

## v0.2.0 — 2026-12-24

### Hardening and reliability

- Discovery: cross-platform command execution (Windows/other OS), OUI vendor
  hints, warm ARP before scans, and clearer device identification.
- UPnP: stricter gateway/control URL validation, XML parsing via streaming
  decoder, IPv4-only SSDP, and safer SOAP escaping.
- Fix/Keep watching: UDP mappings are never marked verified by a TCP-only
  check; outside-check availability is handled honestly; auto-fix policy is
  limited to safe UPnP mappings, and the watcher stays in sync after fixes.
- Desktop: single-instance IPC with focus/open-router handling, improved
  close-to-tray behavior, and notification command handling on Windows/other
  OSes.
- Outside check: configurable in settings, with the deployed probe Worker
  baked in as the default for release builds:
  `https://guardian-probe.yashv.workers.dev`.

## v0.1.5 — 2026-12-23

### First-run clarity and simpler settings

- The welcome screen now has a short **What happens during a check** section
  in plain words, with a clear note that nothing changes until you press a
  button.
- The optional webhook field moved behind an **Advanced** disclosure so the
  main Keep watching panel stays simple.
- No dashboards, charts or theme toggles were added.

## v0.1.4 — 2026-12-23

> Supersedes the unpublished `v0.1.2` tag, whose macOS arm64 build job was
> cancelled by a runner hiccup. No `v0.1.2` release was published.

### Guided close is now router-agnostic

- Removed brand names and brand-specific menu paths from guided close.
- The steps still match the service: FTP, Telnet, a camera, SMB, an admin
  page or a generic case.
- They now use wording that works across routers: the router settings page,
  DMZ Host, and Port Forwarding or Virtual Servers.
- **Open router settings** and **I closed it, check again** are unchanged.
- This fixes the `v0.1.1` wording so it does not imply a menu path that may
  not exist on a particular router.

### Build fix

- The macOS arm64 package is now cross-compiled on the reliable
  `macos-15-intel` runner instead of waiting on the flaky `macos-15` arm64
  hosted runner. The binary is still native arm64, and the package checks
  its architecture; only the on-CI GUI smoke test is skipped for that one
  cross-compiled target and stays on the manual checklist.

## v0.1.1 — 2026-12-22

> Note: v0.1.1 shipped guided close with brand hints. v0.1.2 removes those
> hints and keeps only router-agnostic wording.

A small follow-up to `v0.1.0` focused on the openings Guardian cannot close
automatically.

### Guided close for direct exposures

- Findings that are not UPnP mappings (router services, DMZ hosts, manual
  port forwards) now show plain steps for closing them yourself.
- The steps match the service: FTP, Telnet, a camera, SMB, an admin page or a
  generic case.
- Router steps stay generic and router-agnostic: no brand names and no
  brand-specific menu paths, because routers and menus differ between
  models. They point to the router's settings page, DMZ Host, and Port
  Forwarding or Virtual Servers.
- **Open router settings** opens the router's admin page in a new tab when
  the router address is a private address.
- **I closed it, check again** starts a fresh check from the card so you can
  see whether the opening is gone.
- Automatic closing is still limited to UPnP mappings. Guardian does not log
  in to the router or change router settings itself.

### Already included in these desktop builds (first shipped in v0.1.0)

- UX polish: bulk close key, focus restoration, plain-language copy sweep,
  clearer unknown-device wording, a next step on the all-clear screen, and
  tidier progress and log presentation.
- Saved Keep watching settings: check cadence, desktop messages, optional
  webhook address and whether watching is on; watching resumes on the next
  launch.
- Desktop notifications, plus optional ntfy/webhook alerts.
- Closing the window hides Guardian to the tray/menu bar while it keeps
  watching; the tray menu has **Open Guardian**, **Start Guardian when I sign
  in** and **Quit Guardian**.
- A second launch exits with `Guardian is already running.` instead of
  starting another server.

### Landing page and docs

- The landing page and README now point to the latest release, and the
  landing page links a public feedback discussion.
- `docs/MARKETING.md` adds a launch playbook with ready-to-post copy.

### Still honest about the limits

- Builds are unsigned (zero-budget project). On macOS approve Guardian once
  in **System Settings > Privacy & Security > Open Anyway**; on Windows
  choose **More info > Run anyway** if SmartScreen appears. Check downloads
  against `SHA256SUMS`.
- The 10-participant non-technical user test has not been run yet; the script
  and blank notes are in `docs/USER-TEST-SCRIPT.md` and
  `docs/USER-TEST-NOTES.md`.
- Real tray clicks, sign-out/start-at-login and fresh-machine installs remain
  manual checklist items in `README.md`.
