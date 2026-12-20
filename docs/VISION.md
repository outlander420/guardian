# Guardian (working name) — Product Vision

**One line:** an autonomous security agent for your home and small-office
network. It finds what is exposed to the internet, fixes it, verifies the fix
from outside, and keeps watching.

## The bet

Every home and small office in 2026 has 20–50 internet-connected things:
cameras, NAS boxes, smart TVs, printers, routers — and now local AI services
(Ollama, Open WebUI, LiteLLM, OpenClaw gateways) that hold files, accounts and
payment access. Routers quietly open them to the internet through UPnP
port-forwarding, IPv6, DMZ hosts and weak admin defaults. Owners have no idea.

Existing answers are dashboards, scanners, checklists, or $100+ hardware
appliances. **People do not want another report. They want the hole closed.**

## What the user gets (outcome, not information)

1. Install on any always-on device (laptop, Raspberry Pi, old Android via
   Termux later) — one command, no account.
2. In 60 seconds: "3 devices found. 2 problems. I closed 1. The other needs
   your router login — here is the exact button."
3. The agent closes what it can (UPnP/NAT-PMP port mappings first; router
   UPnP/DMZ/WAN-admin when credentials are supplied), then verifies from
   outside the network that it is really closed and shows before/after proof.
4. It keeps running: a new exposure appears, it is auto-closed per policy and
   the owner gets a one-line notification. Every action is logged and
   undoable.
5. Local-first, open source, no telemetry, no cloud dependency.

## Launch wedge (why now)

**"Your AI is on the internet and you do not know it."** Exposed OpenClaw
gateways (42k–135k reported in 2026), Ollama/Open WebUI servers, Jupyter and
ComfyUI on home LANs, plus the decade-old UPnP camera/NAS problem. A free
one-command "AI exposure check" for the OpenClaw / LocalLLaMA / selfhosted
crowd gives an immediate, technical, shareable entry point; the same engine
then covers every home and small office.

## Who pays

- Free core agent (open source) — discovery, audit, basic fixes, local UI.
- **Pro** (~$4–6/mo or one-time $39): continuous guardian mode, auto-fix
  policies, multiple networks, alerts, history.
- **Small office** (~$19–29/mo): more devices/networks, priority fix recipes,
  exportable evidence for cyber-insurance/compliance.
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
  agent. Exposed-OpenClaw counts (42,665 at `clawctl.com`; 135,000+ at
  `myopenclaw.cloud`) are secondary reports, treated as directional.
- No one owns "autonomous home exposure agent".

## MVP (first shippable slice)

| ID | Feature | Outcome |
|---|---|---|
| g-001 | `guardian scan` — LAN discovery + device inventory + AI/risky service detection | Know what is on your network |
| g-002 | Exposure audit — UPnP IGD/NAT-PMP mappings, risky services, external reachability via signed probe | Know what the internet can reach |
| g-003 | Auto-fix — close risky mappings, guided router fixes, external re-verify, undo log | The hole is actually closed |
| g-004 | Continuous guardian — scheduled re-scan, diff, policy auto-fix, notifications | It stays closed |
| g-005 | Local web dashboard (embedded, no build step) | Before/after proof a normal person understands |
| g-006 | Launch kit — installer, release binaries, README/demo, AI-exposure wedge, 10 user interviews | Real users and feedback |
| g-007 | Pro licensing (offline signed keys) + checkout | Revenue without infra |
| g-008 | Roadmap: CleanExit module — accounts & data erasure agent | Same umbrella: personal exposure, fixed for you |

## Non-goals for v1

No internet-wide scanning; no cloud account requirement; no packet capture or
DPI; no antivirus; no native mobile apps; no paid infrastructure.

## Success metrics

- Time from install to first fix: under 5 minutes.
- Share of findings auto-fixed vs guided: track and raise.
- Re-exposure caught and re-fixed by guardian mode.
- GitHub stars → installs → weekly active agents → Pro conversion.
- 10 user interviews completed before the Pro tier is built.

## Risks and mitigations

- **Router/UPnP heterogeneity** → start with IGD v1/v2 (the common case),
  fixture-based tests, guided-fix fallback with exact steps.
- **Auto-fix could break something** (e.g., a console needs a port) → only
  auto-close mappings that are risky or user-approved; every action logged and
  undoable; policy modes.
- **Non-technical users will not use a CLI** → one-line installer, packaged
  binaries, local web UI; Raspberry Pi image later.
- **Legal/ethical** → onboarding consent that the network is the user's;
  external probe requires a one-time token issued by the agent; never scan
  third-party IPs.
- **Open-core boundary** → core agent stays useful and open; Pro features are
  clearly separated, no dark patterns.

## Zero-cost stack

- **Agent:** Go single static binary (linux/darwin/windows, amd64/arm64),
  stdlib-first, embedded vanilla HTML/JS UI, `go test` + `go vet` + `gofmt`.
- **External probe:** Cloudflare Worker free tier (TCP connect via
  `cloudflare:sockets`), HMAC-signed one-time tokens.
- **Docs/site:** GitHub Pages / README; releases via GitHub Actions.
- **Payments:** Gumroad/Lemon Squeezy/Razorpay pay-per-sale; offline keys.
- **Build-time AI:** Muse Glimmer 30B via `tools/muse.py` — temporary and
  build-time only; the shipped product never calls it.

## How we build (orchestration)

Orchestrator writes specs, contracts, tests and reviews; Muse produces bulk
implementation, fix-recipe data, docs and test scaffolding; every feature is
verified with tests plus an independent verifier before it is marked passing.
