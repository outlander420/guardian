# SPEC-g005f — Guided close for direct exposures

Status: implemented (g-005f); revised in g-005g to keep guided close
router-agnostic. Builds on g-003 (guided router steps and Fix it for me) and
g-004 (keep watching). Interface direction: `DESIGN.md` (Braun Functionalism).

## Problem

Some findings are not created by UPnP port-forwarding entries: a DMZ host, a
manual forward, or a service the router itself exposes. The outside probe can
confirm these, but g-003 only gave them generic manual steps and no close
action. A router-side FTP service was reported with no clear path to turn it
off.

## User-visible behavior

1. Direct exposures (no matching removable UPnP mapping) stay
   `Fixable: false`. Guardian does not claim it can close them through UPnP,
   and **Fix it for me** is not offered for them.
2. Each direct exposure still has **Show me how** with four plain-language
   guided steps. The first step is service-aware for the common risky
   services:
   - **FTP (port 21):** turn off FTP file sharing / FTP Server / File Sharing
     in the device's settings.
   - **Telnet (port 23):** turn off remote login / Remote Management /
     Telnet.
   - **Camera stream / RTSP (port 554):** turn off stream sharing / RTSP /
     Live Stream in the camera app or settings.
   - **SMB (port 445):** turn off SMB file sharing (Windows Advanced sharing
     settings or NAS File Services).
   - **Device admin page (80/8000/8080):** turn off remote admin access /
     Remote Management / Web Access.
   - **Other risky services (and AI services found as direct exposures):**
     stop the service or set it to answer only on this computer.
   The remaining steps are router-agnostic: open the router settings page in
   a browser, turn off DMZ Host and remove any forwarding rule for the port
   under Port Forwarding or Virtual Servers (with the service name where
   known), then ask the user to re-check.
3. When the router/gateway IP is known, the card shows a plain HTML anchor
   **Open router settings** that opens `http://<router-ip>` in a new tab with
   `rel="noopener noreferrer"`. The address must be a private or link-local
   IPv4 address; anything else is not turned into a link. There is
   no scripting navigation and no automatic login.
4. Every non-fixable finding also shows **I closed it, check again**, which
   runs the existing scan/check-again flow from that card context. It does not
   assume the finding is fixed until the scan confirms it.
5. Buttons and the anchor use the existing Braun Functionalism secondary key
   style (44px minimum height, visible focus, sentence-case label). The
   action row wraps on narrow screens.

## Router-agnostic guidance

- Guided steps never name router brands or brand-specific menu paths.
  Different people use different routers, and menus differ between models, so
  brand wording can mislead.
- Guardian does not detect, guess or report a router brand. Exposures carry no
  brand field, and the steps panel shows no brand hint.
- Wording stays generic: open your router's settings page, turn off DMZ Host,
  and look under Port Forwarding or Virtual Servers for a rule matching the
  port. The service-aware first step still names the service's own settings.
- Limits: Guardian does not probe or scrape the router's HTTP admin page, does
  not read banners from login pages, and does not treat a device vendor on the
  LAN as the router brand. Fixtures and gateways stay generic.

## What is not automatic

- Guardian does not log into the router, submit credentials, click router UI
  controls, or change DMZ/port-forwarding/admin settings for direct
  exposures.
- Guardian does not auto-fix direct exposures in keep-watch mode.
- Opening the router settings page and choosing **I closed it, check again**
  are both user-initiated. The re-check is a normal scan and only reports all
  clear if the outside probe can no longer reach the port.

## Backend

- `internal/audit/audit.go`: direct exposures call `directSteps` with the
  service, port and subject; mapping steps use `manualSteps` with the subject
  and port. Both produce router-agnostic wording. `Fixable` remains `false`
  for direct exposures. There is no brand detection or brand field.
- `internal/model`: `Exposure` has no router-brand field (`router_brand` is
  not part of the JSON contract).
- `ui/app.js`: non-fixable findings render the two keys; `routerHost` accepts
  only private/link-local IPv4 gateways; the steps panel lists the generic
  steps with no brand hint. `ui/style.css` adds the anchor key text
  decoration reset.

## Acceptance tests

- `internal/audit`: service-aware steps for FTP, Telnet, camera, SMB, admin
  page and generic risky fallback; direct and mapping steps are
  router-agnostic and contain no brand-specific wording or menu paths even
  when the gateway name includes a brand; direct exposures keep
  `Fixable: false` and their JSON contains no `router_brand`.
- `internal/server`: served `app.js` contains the two key labels, the router
  settings anchor with `noopener noreferrer` and the gateway helper; it does
  not use `window.open` and does not render brand-specific guided copy.
- L3: fixture mode serves the page, a direct-exposure fixture shows
  service-aware generic steps, the Open router settings anchor points at
  `http://192.168.1.1` in a new tab, and I closed it, check again starts a new
  scan.
