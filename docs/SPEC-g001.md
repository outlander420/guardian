# SPEC g-001 — Guided app: window shell, consent, scan flow, plain-language results

Status: active (g-001). Scope: vertical slice from launch to a plain-language
results screen covering LAN discovery + AI/risky service detection. Exposure
verification (internet reachability) is g-002 and is **not** claimed here.

## User flow (copy as of the DESIGN.md redesign)

1. **Welcome** — brand "Guardian" with doorway mark and a "Dark mode" /
   "Light mode" theme toggle; h1 "See what your home shows the internet.";
   lead "Guardian checks the devices on your Wi-Fi and the router they use.
   If something inside can be reached from outside, it tells you in plain
   words."; checkbox "I own this network or have permission to check it."
   (primary button disabled until ticked); primary button **Check my
   network**; "What happens when you press the button" numbered list:
   1. "Guardian looks at your Wi-Fi. It finds the devices connected to it and
   checks what is running on them, including AI servers."
   2. "It checks your router. Some routers quietly share ports with the
   internet. Guardian reads the list of shared ports."
   3. "It looks in from outside. A small probe service tells Guardian whether
   any of those ports answer from the internet. Only port numbers and a random
   code are sent, never files or device names."
2. **Scanning** — h2 "Checking your network"; live progress line
   ("Looking at your Wi-Fi…", "Found 5 devices…", …), a five-segment progress
   track, and five steps ("Looking at your Wi-Fi", "Finding devices",
   "Checking what's running on them", "Checking for AI servers", "Checking
   what the internet can see") with done/active states.
3. **Results** — verdict heading and subline (see SPEC-g002), "What the
   internet can see" findings (g-002), then "Devices on your Wi-Fi" rows with
   friendly names ("This computer", "Router", "Camera", "Unknown device"), a
   "This device" tag, per-service plain title, why, category label ("AI
   service", "Needs attention", "Info") and technical details (address, port,
   evidence, banner, path, extra fields) behind a collapsed **Show technical
   details** disclosure; **Check again** button.
4. **Empty / error states** — "We couldn't find other devices. Make sure
   you're connected to Wi-Fi." / "The check did not finish" + "Something
   stopped Guardian before it could finish. Nothing was changed on your
   network. Try the check again." + **Try again**. Footer: "Guardian runs on
   this computer. The outside check sends only port numbers and a random code
   to a small probe service. Files and device names stay here."

Visual rules live in DESIGN.md: bundled fonts (Bitter display, Atkinson
Hyperlegible Next body), sage/paper/pine light theme with brick signal colour,
working light/dark toggle, ruled findings ledger instead of cards and pills,
no em dashes in UI copy, AA contrast, visible focus states.

## Dev-only launch

```
go run ./cmd/guardian [--no-open] [--port 8787] [--fixture path.json]
```

- Default: serve local UI on `127.0.0.1:<port>` (pick next free port if busy),
  print the URL, open the default browser (skip with `--no-open`).
- `--port 0` picks a free port and prints it.
- `--fixture` skips live discovery and returns the fixture result after
  simulated progress (used by tests and L3 demo).
- Per-session random token is embedded in the served page (`<meta
  name="guardian-token">`); every `POST` API call must send
  `X-Guardian-Token`. Same-origin page can read it; other websites cannot.
- Release packaging (g-005) wraps the same UI in a native window; dev runs use
  the browser.

## Local API

- `GET /` → app HTML
- `GET /api/health` → `{"ok": true, "version": "..."}`
- `POST /api/scan` (token) → `202 {"scan_id": "..."}`; returns the running id
  if a scan is already in progress
- `GET /api/scan/{id}` → `{"status": "running|done|error",
  "progress": {"step": 2, "total": 5, "label": "Found 9 devices…"},
  "result": {...} | null, "error": "..." }`
- `GET /api/last` → last completed result or `null`

### Result JSON

```json
{
  "scanned_at": "2026-12-20T12:00:00Z",
  "duration_ms": 1234,
  "network": {"interface": "wlan0", "local_ip": "192.168.1.10",
              "gateway": "192.168.1.1", "public_ip": ""},
  "devices": [
    {"id": "dev-1", "name": "This computer", "kind": "computer",
     "ip": "192.168.1.10", "mac": "", "vendor": "", "is_self": true,
     "services": [
       {"port": 11434, "protocol": "tcp", "name": "Ollama",
        "plain_title": "AI server (Ollama)", "category": "ai",
        "why": "This computer is running an AI service that can answer questions and use your files.",
        "risk": "high", "evidence": "GET /api/tags returned a model list",
        "tech": {"banner": "HTTP 200", "path": "/api/tags"}}
     ]}
  ],
  "exposures": [],
  "external_check": {"status": "not_configured"},
  "summary": {"device_count": 9, "ai_count": 1, "risky_count": 1,
              "info_count": 3, "exposure_count": 0}
}
```

Categories: `ai`, `risky`, `info`. `risk`: `high`, `medium`, `low`.
In g-001 titles describe what is running (never "seen from the internet" —
that claim belongs to g-002).

## Discovery engine scope

- Testable interfaces: `NeighborSource` (parse `ip neigh` Linux, `arp -an`
  macOS, `arp -a` Windows), `PortProbe` (TCP dial + optional HTTP GET with
  short timeout), optional mDNS/SSDP sources, `SelfInfo` (interfaces, gateway).
- Safety: probe only private/link-local addresses inside the active
  interface's subnet (neighbours on other private subnets, e.g. VPN or a
  second NIC, are ignored); never probe public IPs; bounded concurrency and
  timeouts; a cancelled scan returns an error instead of partial results.
- Fingerprints:
  - Ollama — 11434; `GET /api/tags` returns JSON with a `models` array.
  - Open WebUI — 3000/8080; `GET /api/config` or HTML title.
  - LiteLLM — 4000; `GET /health/liveliness` returns a body containing `alive`.
  - Jupyter — 8888; `GET /api` returns JSON with a `version` field.
  - ComfyUI — 8188; `GET /system_stats` returns JSON.
  - OpenClaw gateway — default port 18789 (source: docs.openclaw.ai/web and
    docs2.openclaw.ai gateway FAQ, Dec 2026: gateway default port 18789,
    override with `--openclaw-ports`) + HTML/JSON signature mentioning
    OpenClaw.
  - Risky: RTSP 554, telnet 23, FTP 21, SMB 445, admin HTTP (router/camera/NAS
    login pages / basic auth realm).
- Friendly names: self IP → "This computer"; gateway → "Router"; camera
  signals → "Camera"; otherwise "Unknown device" (hostname lookup is out of
  g-001 scope). mDNS/SSDP discovery is optional and not implemented in g-001.

## Acceptance tests

- Neighbor parser tests for Linux/macOS/Windows sample outputs.
- Fingerprint tests against `httptest` servers: positive, negative and
  timeout cases; port probes against closed ports fail fast.
- Fixture loader + server tests: health, token required on POST, scan id
  lifecycle, polling to done, `/api/last`.
- UI copy test: served HTML contains the welcome copy and no primary-screen
  jargon (`UPnP`, `NAT-PMP`, `port mapping`, `TCP` absent from primary copy).
- L3: `go run ./cmd/guardian --no-open --port 8787 --fixture docs/fixtures/demo.json`,
  fetch `/`, `/api/health`, POST `/api/scan`, poll to done, check plain cards.

## Build split (orchestrator + Muse)

- Orchestrator: interfaces/types, API contract, tests, UI copy, review, L3,
  verifier.
- Muse: neighbor parsers, fingerprint probes, HTTP handlers, HTML/CSS/JS UI,
  demo fixture, supporting docs.
