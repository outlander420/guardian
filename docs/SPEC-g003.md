# SPEC g-003 — Fix it for me: one-click fix, proof, undo, guided router steps

Status: passing (g-003). Builds on g-001 and g-002. Interface direction:
`DESIGN.md` (Braun Functionalism; the v2 consumer-app copy was replaced by
the same Fix it for me / Show me how / Undo behavior in the new visual world).

## User flow additions

1. Each finding with `fixable: true` shows a primary **Fix it for me** button
   and a secondary **Show me how** button. Non-fixable findings (for example a
   port opened outside the router's port-forward list) show **Show me how**
   only.
2. **Fix it for me** disables the button and changes its label to
   "Closing it…", then calls `POST /api/fix {exposure_id}`:
   - On `fixed`: the finding leaves the list, the status card updates ("2
     problems found" → "1 problem found" → "All clear"), a green banner
     appears above the status card ("Closed Camera stream. The router no
     longer shares port 554. Checked from the internet.") with an **Undo**
     button, and a "What I did" row is added.
   - On `unverified` (port removed, outside check not configured / failed /
     missing): same flow with an amber banner and "not double-checked"
     wording; Undo is still offered.
   - On `failed` (router refused, mapping missing, or the port still answers):
     the finding stays, an inline error message appears on the card, the
     manual steps panel opens, and a red banner explains what happened.
3. **Show me how** toggles a plain-language steps panel (`exposure.steps`)
   with `aria-expanded`; it opens automatically after a failed automatic fix.
4. **What I did** (hidden while empty) lists actions newest first with a
   status icon, title ("Closed …", "Put back …"), detail and local time, and
   an **Undo** button for `fixed` / `unverified` actions. Undo calls
   `POST /api/undo {action_id}`; on success the exposure returns to the list
   (sorted) and the status card updates; the banner shows "Put back …".
5. **Check again** starts a new scan. History persists across scans and
   restarts through the state file.

## Backend

- `internal/model`: `Exposure.Steps []string`; `Action{id, exposure_id,
  subject, title, detail, status, verified, method, at, router,
  external_port, internal_port, protocol, internal_client, description,
  lease_duration, error, exposure}` with statuses `fixed`, `unverified`,
  `failed`, `undone`.
- `internal/audit`: `Gateway` gains `DeleteMapping(ctx, protocol,
  externalPort)` and `AddMapping(ctx, PortMapping)` (UPnP IGD gateways only;
  NAT-PMP is not part of the fix flow); `UPnPGateway.AddMapping`
  sends the `AddPortMapping` SOAP action (XML-escaped description); every
  exposure gets plain `Steps` (mapping: 3 steps, direct: 4 steps); exported
  `SortExposures`.
- `internal/fix`:
  - `Manager{Fix, Undo, History}` with a gateway finder, probe, store and
    clock. Fix locates the exact mapping (external port, protocol, internal
    client, internal port), deletes it, re-checks from outside and records the
    action. Undo restores the exact mapping through `AddMapping`.
  - `Simulated` for fixture/demo mode (no router or network access).
  - `Store`: memory or JSON file (0600, atomic temp+rename), Append / Update /
    Find / List (newest first).
- `internal/server`: `Fixer` interface in `Config`; routes `POST /api/fix`
  (token required, body `{exposure_id}`), `POST /api/undo` (token required,
  body `{action_id}`), `GET /api/history` (`{actions: [...]}`). Errors: 401
  missing/wrong token, 409 before a scan, 404 unknown exposure or action, 400
  not fixable or not undoable, 502 router/undo error. Responses are
  `{action, result}` with the updated result (fixed/unverified exposure
  removed and summary recalculated; undo restores and re-sorts).
- `cmd/guardian`: `--state-file` (default: user config dir
  `guardian/history.json`; fixture mode uses memory unless given). Real mode
  wires `fix.Manager` with the UPnP gateway finder and probe; fixture mode
  wires `fix.Simulated`.

## Acceptance tests

- fix: close + verify + persist; no probe → unverified; probe error →
  unverified; still open → failed; router error → failed; missing mapping →
  failed without deleting; unknown / not-fixable errors; undo restores the
  exact mapping and updates the store; undo errors (router refuses, second
  undo, unknown); simulated fix/undo; store order/persistence/errors;
  shortName.
- audit: AddMapping SOAP body; manual steps on mapping and direct exposures.
- server: fix/undo/history lifecycle; token required; 409 before scan; 404
  unknown; 400 non-fixable; 501 without a fixer; empty history.
- UI copy: tests assert the new strings (Fix it for me, Show me how, How to
  close it yourself, What I did, Undo, Closing it…, All clear, Technical
  details) and no em dashes or jargon in primary HTML.

## Non-goals for g-003

IPv6 exposure fixing; fixing direct (non-mapping) exposures automatically
(guided steps only); logging into the router for DMZ changes; NAT-PMP based
enumeration, fixing or undo (UPnP IGD only).
