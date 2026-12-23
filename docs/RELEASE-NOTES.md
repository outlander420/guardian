# Guardian release notes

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
