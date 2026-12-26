# Guardian external probe (Cloudflare Worker, free plan)

The agent cannot see your home network from the internet. This tiny Worker
does one job: it tries to open a TCP connection to **the address your request
came from** on the ports you ask for, and returns whether each port answered.

## Safety

- It only probes `CF-Connecting-IP` (the requester's own public address). It
  never accepts a target address, so it cannot be used to scan third parties.
- Ports are validated, deduplicated and capped at 20 per request.
- Request bodies over 4 KB are rejected (`413`), including by
  `Content-Length` before the body is read.
- Each requester IP (`CF-Connecting-IP`) is limited to 60 requests per minute
  in memory per Worker isolate (`429` beyond that; the table is capped and
  evicts expired entries). Use a Cloudflare rate-limiting rule as well if
  you need a global limit across isolates.
- Each connection attempt times out after 2 seconds.
- The request's random `nonce` is echoed in the response; the agent rejects
  responses whose nonce does not match (request/response binding). There is no
  shared secret: the safety property is the requester-IP-only rule, not a
  token.
- No logs, no storage, no account data.
- Browser CORS is allowlisted to `https://outlander420.github.io` and local
  development origins (`http://127.0.0.1` / `http://localhost`) so the free
  online check widget on the landing page can call the Worker directly.

## Contract

`POST /check` with `{"ports": [554, 11434], "nonce": "<random hex>"}` returns
the same nonce:

```json
{
  "client_ip": "203.0.113.10",
  "nonce": "<same random hex>",
  "results": [
    {"port": 554, "open": true},
    {"port": 11434, "open": false, "error": "timeout"}
  ],
  "checked_at": "2026-12-20T10:00:00Z"
}
```

`GET /health` returns `{"ok": true}`.

## Deploy (free, about 2 minutes)

Option A — dashboard:

1. Open the Cloudflare dashboard → **Workers & Pages** → **Create** →
   **Create Worker** (free plan is enough).
2. Name it `guardian-probe`, replace the sample code with `worker.js`, deploy.
3. Copy the URL, e.g. `https://guardian-probe.<your-subdomain>.workers.dev`.

Option B — CLI:

```sh
cd probe
npx wrangler deploy
```

Prefer deploying with a scoped `CLOUDFLARE_API_TOKEN` limited to **Workers Scripts: Edit** (on only the target account) instead of broad `wrangler login` OAuth scopes.

## Point the agent at it

```sh
export GUARDIAN_PROBE_URL="https://guardian-probe.<your-subdomain>.workers.dev"
go run ./cmd/guardian
# or: go run ./cmd/guardian --probe-url "https://..."
```

If the probe is not configured, Guardian still lists router port-forwards but
words them cautiously ("may be seen from the internet") instead of claiming
they were confirmed from outside.

## Tests

The Worker hardening tests run with Node 18+ and need no Cloudflare runtime:

```sh
node --test probe/worker_test.js
```

## Limits

- If your internet provider shares one public address among many customers
  (CGNAT), the Worker tests the provider's shared address, not your router.
  Guardian shows a note when the router's WAN address differs from the
  address the Worker saw.
- The Worker checks TCP only.
