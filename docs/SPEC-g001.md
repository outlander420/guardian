# SPEC g-001 — Guided app: window shell, consent, scan flow, plain-language results

Status: active (g-001). Scope: vertical slice from launch to a plain-language
results screen covering LAN discovery + AI/risky service detection. Exposure
verification (internet reachability) is g-002 and is **not** claimed here.

## User flow (exact copy)

1. **Welcome** — title "Guardian"; line "Check your home network for anything
   that shouldn't be open."; primary button **Check my network**; checkbox
   "I own this network or have permission to check it." (button disabled until
   ticked); small link "How this works".
2. **Scanning** — spinner + live plain progress lines: "Looking at your
   Wi-Fi…", "Found 9 devices…", "Checking what's running on them…",
   "Checking for AI servers…".
3. **Results** — header "Here's what's on your network"; summary "9 devices ·
   1 AI service · 1 thing to look at"; device cards with friendly names
   ("This computer", "Router", "Camera", "Unknown device") and service cards
   with a plain title, one-sentence why, and a chip ("AI", "Needs attention",
   "Info"). Technical details (IP, port, protocol, evidence, banner) live
   behind a collapsed **Show technical details** disclosure.
4. **Empty / error states** — "We couldn't find other devices. Make sure
   you're connected to Wi-Fi." / "Something went wrong. Try again."

Rules: no terminal, no jargon on screen, no raw JSON in primary UI, one
obvious next action per screen, mouse-only must work.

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
  "progress": {"step": 2, "total": 4, "label": "Found 9 devices…"},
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
        "plain_title": "AI server — Ollama", "category": "ai",
        "why": "This computer is running an AI service. Next we'll check whether the internet can reach it.",
        "risk": "high", "evidence": "GET /api/tags returned a model list",
        "tech": {"banner": "HTTP 200", "path": "/api/tags"}}
     ]}
  ],
  "summary": {"device_count": 9, "ai_count": 1, "risky_count": 1, "info_count": 3}
}
```

Categories: `ai`, `risky`, `info`. `risk`: `high`, `medium`, `low`.
In g-001 titles describe what is running (never "seen from the internet" —
that claim belongs to g-002).

## Discovery engine scope

- Testable interfaces: `NeighborSource` (parse `ip neigh` Linux, `arp -an`
  macOS, `arp -a` Windows), `PortProbe` (TCP dial + optional HTTP GET with
  short timeout), optional mDNS/SSDP sources, `SelfInfo` (interfaces, gateway).
- Safety: probe only private/link-local addresses in local subnets; never
  probe public IPs; bounded concurrency and timeouts.
- Fingerprints:
  - Ollama — 11434; `GET /api/tags` returns JSON with a `models` array.
  - Open WebUI — 3000/8080; `GET /api/config` or HTML title.
  - LiteLLM — 4000; `GET /health` or `GET /v1/models`.
  - Jupyter — 8888; `GET /api` returns JSON with a `version` field.
  - ComfyUI — 8188; `GET /system_stats` returns JSON.
  - OpenClaw gateway — configurable port list + HTML/JSON signature (do not
    hardcode a single unverified default).
  - Risky: RTSP 554, telnet 23, FTP 21, SMB 445, admin HTTP (router/camera/NAS
    login pages / basic auth realm).
- Friendly names: self IP → "This computer"; gateway → "Router"; camera
  signals → "Camera"; hostname if available; otherwise "Unknown device".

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
