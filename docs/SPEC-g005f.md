# SPEC-g005f — Guided close for direct exposures

Status: implemented (g-005f). Builds on g-003 (guided router steps and Fix
it for me) and g-004 (keep watching). Interface direction: `DESIGN.md`
(Braun Functionalism).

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
   The remaining steps open the router settings, turn off DMZ Host and remove
   any forwarding rule for the port (with the service name where known), then
   ask the user to re-check.
3. When the router/gateway IP is known, the card shows a plain HTML anchor
   **Open router settings** that opens `http://<router-ip>` in a new tab with
   `rel="noopener noreferrer"`. The address must be a private, link-local or
   loopback IPv4 address; anything else is not turned into a link. There is
   no scripting navigation and no automatic login.
4. Every non-fixable finding also shows **I closed it, check again**, which
   runs the existing scan/check-again flow from that card context. It does not
   assume the finding is fixed until the scan confirms it.
5. Buttons and the anchor use the existing Braun Functionalism secondary key
   style (44px minimum height, visible focus, sentence-case label). The
   action row wraps on narrow screens.

## Router brand hint

- The router brand is detected only from the UPnP device description's
  friendly name and model name, matching a small fixed list:
  - TP-Link: `tp-link`, `tplink`, `archer`
  - Netgear: `netgear`, `nighthawk`, `orbi`
  - Asus: `asus`, `zenwifi`
  - Linksys: `linksys`, `velop`
  - Xfinity: `xfinity`, `xfi gateway`, `comcast gateway`
- A confident match adds brand wording to the guided router steps (for
  example TP-Link's Advanced > NAT Forwarding or Asus's WAN > Virtual Server /
  Port Forwarding), adds an optional `router_brand` field to the exposure,
  and shows a small line in the steps panel: "Guided steps for TP-Link
  routers."
- Unknown or ambiguous brands fall back to the generic router steps with no
  brand name. Brand detection is only a hint; the generic steps remain
  accurate.
- Limits: Guardian does not probe or scrape the router's HTTP admin page to
  guess a brand, does not read banners from login pages, and does not treat a
  device vendor on the LAN as the router brand. Fixtures and gateways without
  UPnP names stay generic.

## What is not automatic

- Guardian does not log into the router, submit credentials, click router UI
  controls, or change DMZ/port-forwarding/admin settings for direct
  exposures.
- Guardian does not auto-fix direct exposures in keep-watch mode.
- Opening the router settings page and choosing **I closed it, check again**
  are both user-initiated. The re-check is a normal scan and only reports all
  clear if the outside probe can no longer reach the port.

## Backend

- `internal/audit/brand.go`: `DetectBrand`, `UPnPGateway.Brand`,
  `gatewayBrand`/`firstGatewayBrand`.
- `internal/audit/audit.go`: direct exposures now call `directSteps` with the
  service, port and optional brand; mapping steps also accept the brand.
  `Fixable` remains `false` for direct exposures. Exposures carry optional
  `router_brand`.
- `internal/model`: `Exposure.RouterBrand` (`router_brand`, omitted when
  empty).
- `ui/app.js`: non-fixable findings render the two keys; `routerHost` accepts
  only private/link-local/loopback IPv4 gateways; steps panel shows the brand
  hint when present. `ui/style.css` adds anchor key text decoration reset and
  `.steps-hint`.

## Acceptance tests

- `internal/audit`: service-aware steps for FTP, Telnet, camera, SMB, admin
  page and generic risky fallback; brand detection cases and UPnP brand;
  brand-specific direct and mapping steps; generic fallback for unknown
  brands; direct exposures keep `Fixable: false` and carry `RouterBrand`.
- `internal/server`: served `app.js` contains the two key labels, the router
  settings anchor with `noopener noreferrer`, the brand hint copy and the
  gateway helper; it does not use `window.open`; CSS contains `.steps-hint`.
- L3: fixture mode serves the page, a direct-exposure fixture shows
  service-aware steps, the Open router settings anchor points at
  `http://192.168.1.1` in a new tab, and I closed it, check again starts a new
  scan.
