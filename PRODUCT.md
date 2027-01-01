# PRODUCT.md — Guardian

Guardian is an autonomous security agent for home and small-office networks.
It finds what is exposed to the internet, fixes what it safely can, proves the
fix from outside, and keeps watching.

## Who it is for

Non-technical people who run a home or small-office Wi-Fi network and do not
know what a port, an IP address or a terminal is. They want a plain answer and
a closed hole, not a dashboard to interpret.

## What it does

- Scans the local network (devices, AI services such as Ollama, Open WebUI,
  LiteLLM, Jupyter, ComfyUI and OpenClaw, and classic risky services).
- Reads the router's UPnP port-forward list and asks a small probe service
  (which only ever checks the requester's own public address) whether any port
  answers from the internet.
- Shows plain-language findings, lets the user close risky router mappings
  with one button, re-checks from outside, and offers Undo.
- Keeps watching on a schedule: new openings are auto-closed where possible
  and reported in plain words.

## Surfaces

- Native desktop app with tray/menu-bar icon and start-at-login option
  (embedded web UI served on 127.0.0.1 with a per-session token), shipped
  with installers for Windows, macOS and Linux (g-005; built and CI-verified,
  unsigned).

## Constraints

- Local-first: no telemetry, no account, no paid runtime service. Network
  calls are limited to the local LAN/UPnP check, the requester-IP-only outside
  probe, and optional alert messages to a user-configured webhook or ntfy URL.
- Free core: find, fix, verify, undo and manual re-scan are never paywalled.
- Built with zero cash; Muse (local 30B model) is build-time only and never a
  runtime dependency.
- All user-facing copy is plain language, honest about what leaves the
  machine, and free of jargon on the main screen.

## Interface direction

Current interface: **Nordic Utility** (single daylight scheme; superseded
Braun Functionalism in commit `6c0495d` — see `DESIGN.md` and `git log`).
Soft cool daylight canvas (`#F8F9FF`), pure white hairline cards, cobalt
primary actions (`#00288E`), warm amber-ochre for exposures and safe teal for
verified-clear / watching states, Schibsted Grotesk with IBM Plex Mono for
technical details, native controls and reduced-motion support.
