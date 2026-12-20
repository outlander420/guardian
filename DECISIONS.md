# DECISIONS.md — guardian (working name)

Append-only decision log. Newest entry first. Format: context, decision,
alternatives rejected, consequences, evidence.

## D-G-001

- Date: 2026-12-20
- Status: Accepted
- Context: The user wants an ambitious, outcome-delivering product (it does
  the job for the user, not just hands over a report or tool), zero cash
  budget, global shippable, solving a problem millions face with thin
  competition. Round-2 ideas CleanExit and LeakCheck were both liked; round 1
  was rejected as not ambitious enough. The build-time model (Muse) is
  temporary and cannot be a runtime dependency.
- Decision: Build Guardian — an autonomous security agent for home and
  small-office networks that finds internet-exposed devices/services (launch
  wedge: AI services on the LAN + UPnP/IPv6 exposure), fixes what it can
  itself, verifies the fix from outside, and keeps watching. Go single-binary
  agent with embedded local web UI; Cloudflare Worker free tier for the
  external reachability probe with HMAC one-time tokens; open-core; no runtime
  cloud dependency or paid API; Muse used only at build time.
- Alternatives rejected: CleanExit as first product (crowded adjacent market,
  third-party response latency, email OAuth/deliverability friction; kept as
  future module g-008); report-only scanner (not outcome-first); Python MVP
  then Go rewrite (wasteful; Go gives a cross-platform single binary and fits
  networking); Firewalla-style hardware (needs capital).
- Consequences: Go toolchain required for development (installed to
  `~/.local/go1.27.5`, symlinked in `~/.local/bin`); the agent needs an
  always-on host (laptop, Raspberry Pi); auto-fix limited to UPnP/NAT-PMP
  first with guided fixes otherwise; external probe bounded by free-tier
  Worker limits; product name is a working title.
- Evidence: `docs/VISION.md`; Dec 2026 search-level landscape research —
  exposed OpenClaw instances reported as 42,665 (`clawctl.com`) and 135,000+
  (`myopenclaw.cloud`), secondary sources; OSS pieces
  `github.com/Enigmacker/lastpatch`, `github.com/playwjj/wanhound`,
  `github.com/qmmughal/internet-monitor`, `github.com/R167/netcheck`; no
  consumer outcome agent found; user message 2026-12-20.
