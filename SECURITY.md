# Security Policy

Guardian is a local-first security tool. Please report vulnerabilities so
they can be fixed before details are made public.

## Supported versions

Only the latest tagged release (and current `master`) receives security
fixes. Older releases (`v0.1.x`, early `v0.2.0`) predate later UPnP, local
server and verdict hardening — please test on the latest release before
reporting.

## How to report

1. Preferred: open a **private vulnerability report** via GitHub's Security
   tab: <https://github.com/outlander420/guardian/security/advisories/new>.
2. If private reporting is unavailable on the repository, open a minimal
   GitHub issue **without** exploit details asking the maintainer to enable
   private vulnerability reporting or arrange private contact, and share
   details there.

Include: affected version/OS, what an attacker can do (e.g. malicious LAN
device, malicious web page in browser, local unprivileged process, internet
caller hitting the probe Worker), reproduction steps, and suggested fix if
you have one. You should get a first response within 7 days.

## Security model notes

- Local server binds only to `127.0.0.1`, checks `Host` headers against
  DNS rebinding, rejects cross-site/cross-port browser fetch origins, and
  requires a per-session random `X-Guardian-Token` header on API calls. The
  token is delivered in the startup URL fragment (`#token=...`) and never
  embedded in HTML served by `GET /`.
- The public probe Worker only connects to `CF-Connecting-IP` (the caller's
  own public address) and echoes a nonce; it cannot be used to scan third
  parties.
- UPnP discovery restricts production router/control URLs to private IPv4
  addresses (no loopback, no link-local metadata addresses), pins resolved
  IPs, refuses redirects, and binds SOAP control URLs to the description IP.
- Binaries are currently unsigned and not notarized (zero-budget project).
