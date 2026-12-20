# SPEC g-002 — Exposure audit and external verification with plain-language problem cards

Status: active (g-002). Builds on g-001 (`docs/SPEC-g001.md`). Scope: find
what the internet can reach on the local network and show it as plain-language
problem cards. Fixing them is g-003.

## User flow additions

1. **Scanning** gains a fifth step: "Checking what the internet can see"
   (progress total = 5: steps 1-4 come from discovery, step 5 from the audit
   pipeline).
2. **Results** gain a "What the internet can see" block above the device list:
   - Problem cards (worst first): plain title, one-sentence why, chip
     ("Needs attention" = high, "Worth a look" = medium, "Info" = low), status
     line ("Checked from the internet ✓" when confirmed, "Not double-checked
     from outside" when suspected), and a collapsed **Show technical details**
     disclosure (external port, inside address, device, service, evidence,
     banner/path/extra).
   - Titles: confirmed → "<subject> can be seen from the internet"; suspected
     → "<subject> may be seen from the internet". Subjects: "Camera stream",
     "AI server (Ollama)", "AI chat server (Open WebUI)", "AI gateway
     (LiteLLM)", "Notebook server (Jupyter)", "AI image server (ComfyUI)",
     "AI agent gateway (OpenClaw)", "Device control page", other services use
     their plain title; unknown mappings → "Something on <device>" or
     "Something on your network".
   - Nothing found and the outside check ran → all-clear line "Nothing on your
     network can be seen from the internet."
   - No outside check → muted note "We couldn't check from the internet this
     time." (plus the check note when present, e.g. shared-address warning).
3. **Summary line**:
   - confirmed > 0 → "{n} problem(s) found · {d} device(s)"
   - else suspected > 0 → "{n} thing(s) to double-check · {d} device(s)"
   - else outside check ran → "{d} device(s) · Nothing can be seen from the internet"
   - else the g-001 summary (AI services / things to look at).

## How exposure is decided

- **Router port-forwards (UPnP IGD)**: enumerate `GetGenericPortMappingEntry`
  until the router returns error 713/714. Enabled mappings only.
- **Outside check**: probe the caller's own public address on candidate ports
  = mapped external ports ∪ risky/AI service ports found on the LAN (sorted,
  deduped, capped at 20).
- **Verdicts**:
  - Mapping + outside port answers → `confirmed` card ("can be seen").
  - Mapping + outside check ran and port did not answer → no card.
  - Mapping + outside check not configured or failed → `suspected` card
    ("may be seen").
  - Risky/AI service port answers from outside with no mapping (DMZ host,
    manual forward) → `confirmed` direct card, `fixable=false`.
  - If the router's WAN address differs from the address the probe saw, the
    external check note explains that the provider shares the address (CGNAT)
    or a VPN is on.
- **NAT-PMP** (RFC 6886): the protocol cannot enumerate mappings, so it is
  implemented for the external address and for deleting a known mapping
  (used by g-003), not for discovery.
- **Safety**: probe candidates include only ports of services found on the
  local subnet; the Worker only probes the requester's own address.

## Data model additions (`internal/model`)

- `Exposure{id, title, why, severity, status, device_name, device_ip,
  service_name, plain_service, internal_port, external_port, protocol,
  evidence, tech, fixable}` (`status`: `confirmed` | `suspected`).
- `ExternalCheck{status, public_ip, checked_ports, checked_at, note}`
  (`status`: `checked` | `not_configured` | `error`).
- `Result.Exposures`, `Result.ExternalCheck`, `Summary.ExposureCount`.
- `Network.PublicIP` filled from the probe's observed client address.

## Packages

- `internal/audit` — UPnP IGD discovery + SOAP client (`upnp.go`), NAT-PMP
  client (`natpmp.go`), `Audit()` verdict builder (`audit.go`), `Pipeline`
  wrapper that runs discovery then emits step 5 and audits (`pipeline.go`).
- `internal/probe` — probe HTTP client (`Check(ctx, ports)`) with port
  validation/cap, nonce, and response mapping.
- `probe/worker.js` — Cloudflare Worker (free plan) implementing `POST /check`
  and `GET /health`; probes only `CF-Connecting-IP`.
- `cmd/guardian` — `--probe-url` flag / `GUARDIAN_PROBE_URL` env; empty skips
  the outside check.

## Acceptance tests

- UPnP: description parsing (nested WANIPConnection preferred over WANPPP),
  external IP, mapping enumeration ending on error 713, disabled/fields
  parsing, DeletePortMapping request body, SOAP fault handling, bounded
  timeouts, SSDP reply parsing/filtering.
- NAT-PMP: external address (request/response bytes), error codes, delete
  mapping (opcode, ports, lifetime 0), invalid input.
- Audit: confirmed mapping cards, suspected without probe, closed port skipped,
  direct (DMZ-style) confirmed cards, mapping precedence over direct, probe
  error → suspected, public-IP mismatch note, unknown mapping, disabled
  mapping ignored, empty non-nil slices, subject mapping, sort order.
- Pipeline: 5 progress steps with step 5 "Checking what the internet can see…",
  confirmed exposure from a fake router + fake probe, error propagation.
- Probe client: request shape (ports sorted/deduped/capped, nonce), response
  mapping, error cases (empty URL, no ports, refusal, invalid JSON, missing
  client address).
- Server/UI: demo fixture includes 2 confirmed exposures; index/app.js contain
  the new plain-language copy; no jargon in primary HTML; API data still
  rendered with textContent.

## Non-goals for g-002

Fixing exposures (g-003), IPv6 exposure detection, mDNS/SSDP device discovery,
cloud-hosted probe deployment automation.
