# Guardian (working name) — Product Vision

**One line:** an autonomous security agent for your home and small-office
network. It finds what is exposed to the internet, fixes it, verifies the fix
from outside, and keeps watching.

**Who it is for:** people who do not know what a port, an IP address or a
terminal is. If a step needs a command line, it is not finished.

## The bet

Every home and small office in 2026 has 20–50 internet-connected things:
cameras, NAS boxes, smart TVs, printers, routers — and now local AI services
(Ollama, Open WebUI, LiteLLM, OpenClaw gateways) that hold files, accounts and
payment access. Routers quietly open them to the internet through UPnP
port-forwarding, IPv6, DMZ hosts and weak admin defaults. Owners have no idea.

Existing answers are dashboards, scanners, checklists, or $100+ hardware
appliances. **People do not want another report. They want the hole closed.**

## What the user experiences (outcome, not information)

1. Download one installer, double-click. A window opens. No terminal, no
   account, no email.
2. One big button: **Check my network**. One plain consent line: "I own this
   network or have permission to check it."
3. A short scan with live progress in everyday words ("Found 9 devices…
   checking your router… checking for AI servers…").
4. A single verdict: **All clear**, or a few problem cards such as "A camera
   on your Wi-Fi can be seen from the internet." Each card has one primary
   button — **Fix it for me**, or **Show me how** with exact clicks — and a
   collapsed "Show technical details" link for the curious.
5. After fixing: **"Closed ✓ Checked from the internet ✓"** with before/after
   proof. Every action appears in "What I did" with an Undo button.
6. A **Keep watching** switch: the app stays in the system tray/menu bar and
   sends plain-language notifications ("I closed a new opening on your
   camera"). No jargon anywhere.

Interface direction lives in `DESIGN.md` (Braun Functionalism; tokens,
typography, components and motion are defined there).

## Experience principles (non-technical first)

- The app window is the product. The CLI exists only for developers.
- One screen, one job, one obvious next action.
- No jargon on screen: say "can be seen from the internet", not "UPnP port
  mapping". Technical details live behind a disclosure.
- Every outcome is verified and reversible (undo).
- Mouse-only must work; keyboard accessible; readable at default zoom.
- No dead ends: every problem card has a next action or a walk-through.
- The free core finds, fixes, verifies and undoes — never paywalled.

## Launch wedge (why now)

**"Your AI is on the internet and you do not know it."** Exposed OpenClaw
gateways (42,665 reported at `clawctl.com`; 135,000+ at `myopenclaw.cloud` —
secondary, directional), Ollama/Open WebUI servers, Jupyter and ComfyUI on
home LANs, plus the decade-old UPnP camera/NAS problem. A free one-command
"AI exposure check" gives the OpenClaw / LocalLLaMA / selfhosted crowd an
immediate, shareable entry point; the same app then covers every home and
small office.

## Who pays

- **Free forever (open source):** full scan, plain-language results, Fix it
  for me, external verification, undo, manual re-scan, **Keep watching**,
  notifications (desktop and optional ntfy/webhook) and the outside probe.
  None of these are ever moved behind a paywall (D-G-009).
- **Pro (later, not built yet):** adds value on top without removing or
  restricting anything shipped free — for example multiple networks,
  exportable history and priority fix recipes (~$4–6/mo or one-time $39).
- **Small office (later):** more devices/networks, priority fix recipes,
  exportable evidence for cyber-insurance/compliance (~$19–29/mo).
- Later: ISP/router partnerships, B2B2C bundles.
- Offline signed license keys (Ed25519) verified in the binary → no licensing
  server, no monthly infra cost.

## Why we can win

- **Outcome-first:** auto-fix + external verification, not another dashboard.
- **Zero-cost runtime:** runs on the user's device; one free-tier Cloudflare
  Worker performs the external reachability probe; static docs; GitHub Actions
  for CI and cross-platform releases.
- **Trust:** open source, local-first, explicit consent, no telemetry, every
  action logged and reversible.
- **Timing:** the 2026 AI-on-LAN wave meets a router/UPnP attack surface that
  has not changed in a decade.
- **Founder edge:** networking and security research — packet-level debugging,
  NAT/VPN, measurement methodology.

## Competition (Dec 2026 snapshot)

- Fing / router apps: device inventory, not external exposure fixing.
- Firewalla / Eero Plus: hardware or ecosystem-locked subscriptions.
- Shodan / Censys: raw internet scans, not personal and not fixable.
- Scattered OSS: lastpatch (`github.com/Enigmacker/lastpatch`), wanhound
  (`github.com/playwjj/wanhound`), internet-monitor
  (`github.com/qmmughal/internet-monitor`), netcheck
  (`github.com/R167/netcheck`) — scripts and partial checks, not an outcome
  agent.
- No one owns "autonomous home exposure agent".

## MVP (first shippable slices, UI-first)

| ID | Feature | Outcome |
|---|---|---|
| g-001 | Guided app: window shell, consent, scan flow, plain-language results (discovery + AI/risky service detection) | Double-click → scan → understand what is on your network |
| g-002 | Exposure audit + external verification → plain-language problem cards | Know what the internet can reach |
| g-003 | Fix it for me: one-click fix, proof, undo, guided router steps | The hole is actually closed |
| g-004 | Keep watch: background guardian, plain notifications, "What I did" history | It stays closed |
| g-005 | Native desktop packaging + installers (Windows/macOS/Linux) | A real app, no terminal, no browser URL |
| g-006 | Launch kit: landing page, demo, releases, 10 non-technical user tests | Real users and feedback |
| g-007 | Pro license (offline signed keys) + checkout | Revenue without infra |
| g-008 | Roadmap: CleanExit module — accounts and data erasure agent | Same umbrella: personal exposure, fixed for you |

## Non-goals for v1

No command-line steps for users; no internet-wide scanning; no cloud account
requirement; no packet capture or DPI; no antivirus; no native mobile apps; no
paid infrastructure.

## Success metrics

- Time from install to first fix: under 5 minutes, with zero terminal use.
- A non-technical person completes the scan and understands the verdict
  unaided (tested with 10 users).
- Share of findings auto-fixed vs guided: track and raise.
- Re-exposure caught and re-fixed by guardian mode.
- GitHub stars → installs → weekly active agents → Pro conversion.

## Risks and mitigations

- **Router/UPnP heterogeneity** → start with IGD v1/v2 (the common case),
  fixture-based tests, guided-fix fallback with exact steps.
- **Auto-fix could break something** (e.g., a console needs a port) → only
  auto-close mappings that are risky or user-approved; every action logged and
  undoable; policy modes.
- **Non-technical users** → desktop window, plain copy, one primary action per
  screen, user tests with non-technical people before launch.
- **Legal/ethical** → onboarding consent that the network is the user's; the
  probe Worker only connects to the requester's own address and never scans
  third-party IPs; the agent sends a nonce the Worker echoes.
- **Open-core boundary** → core agent stays useful and open; Keep watching,
  notifications and the outside probe stay free forever (D-G-009); Pro later
  adds value on top without removing shipped free features; clearly
  separated, no dark patterns.

## Zero-cost stack

- **Agent:** Go single static binary (linux/darwin/windows, amd64/arm64),
  stdlib-first; local-only API on 127.0.0.1 with a per-session token.
- **UI:** embedded vanilla HTML/CSS/JS (no build step); dev runs open the same
  UI in a browser, release packaging wraps it in a native window (OS webview)
  so users never see a browser address or terminal.
- **External probe:** Cloudflare Worker free tier (TCP connect via
  `cloudflare:sockets`); probes only the requester's own address
  (`CF-Connecting-IP`) and echoes a per-request nonce (D-G-004; no shared
  secret in an open-source binary).
- **Docs/site:** GitHub Pages / README; releases via GitHub Actions.
- **Payments:** Gumroad/Lemon Squeezy/Razorpay pay-per-sale; offline keys.
- **Build-time AI:** Muse Glimmer 30B via `tools/muse.py` — temporary and
  build-time only; the shipped product never calls it.

## How we build (orchestration)

Orchestrator writes specs, contracts, tests and reviews; Muse produces bulk
implementation, fix-recipe data, docs and test scaffolding; every feature is
verified with tests plus an independent verifier before it is marked passing.
