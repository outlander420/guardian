# SPEC g-004 — Keep watch: background guardian, plain alerts, history

Status: active (g-004). Builds on g-001..g-003. Interface: Braun Functionalism
(`DESIGN.md`).

## User flow additions

1. Results screen gains a **Keep watching** block (index 03) with a tactile
   switch ("Watch this network"), a status line and a short note:
   - off: "Not watching." (plus "Last check HH:MM." after any check)
   - on: "Watching every N minutes. Last check HH:MM. Next check HH:MM."
   - toggling calls `POST /api/watch/start` or `POST /api/watch/stop`
     (token required); failures show an error banner and revert the switch.
2. While watching, the server re-scans on the interval. Each tick compares the
   new result with the previous check:
   - New exposure with a router mapping (fixable): closed automatically
     through the same fixer as g-003; the action lands in "What I did" (with
     Undo) and an alert is recorded ("Closed …", tone success; unverified fix
     → tone warning).
   - New exposure that cannot be fixed, or whose fix failed: stays in the
     result and an alert is recorded (tone danger, "Needs attention: …").
   - An exposure that disappeared since the last check: alert "No longer open"
     (tone success).
   - A failed scan: alert "Check did not finish" (tone danger).
3. **Alerts** block (index 04, hidden while empty) lists notifications newest
   first: lamp (green success, orange warning/danger, grey info), title,
   message and local time.
4. The UI polls `GET /api/watch` every 4 seconds; when `last_checked` changes
   it refreshes `/api/last` and `/api/history` and re-renders, so the reading,
   findings, alerts and history update while the page is open.
5. Optional push notifications: `--notify-url` (or `GUARDIAN_NOTIFY_URL`) to
   an ntfy topic URL (text body, `Title` and `Tags` headers) or a generic JSON
   webhook (`{title, message, tone, at}`). Empty = in-app alerts only.

## Backend

- `internal/model`: `Notification{id, at, title, message, tone}`;
  `WatchStatus{running, interval_seconds, auto_fix, last_checked, next_check,
  checks, notifications}`.
- `internal/watch`: `Watcher` (Scanner, Fixer, Notifier, interval, auto-fix,
  clock). `Start(ctx, onResult, seed, interval, autoFix)` seeds the baseline
  from the last manual result (existing findings are not reported as new),
  runs a ticker, clamps nothing beyond a positive interval, and exposes
  `Stop()`, `Status()` and `RunOnce(ctx, onResult)` (shared by ticker and
  tests). `RunOnce` handles auto-fix, alerts, resolved findings, scan errors,
  keeps the newest 20 notifications, and calls `onResult` with the updated
  result.
- `internal/notify`: `Webhook` for ntfy (host contains "ntfy") and JSON
  webhooks; 8s timeout; non-2xx is an error.
- `internal/server`: `WatchController` interface in `Config`; routes
  `GET /api/watch`, `POST /api/watch/start` (token; optional
  `{interval_seconds, auto_fix}`), `POST /api/watch/stop` (token). Start seeds
  from a clone of the last result and wires `onResult` to replace `s.last`
  under the mutex with a cloned result. No controller → GET returns an idle
  status, POST returns 501.
- `cmd/guardian`: `--watch-interval` (default 15m), `--notify-url`; fixture
  mode wraps the fixture scanner in a filter that hides exposures already
  closed by the simulated fixer (so demo mode does not re-fix the same
  openings every tick; Undo makes them reappear).

## Acceptance tests

- watch: auto-fix new exposure (success + unverified warning), seed suppresses
  existing findings, non-fixable alerts, auto-fix off alerts only, fix failure
  keeps exposure and does not re-alert on the next unchanged check, resolved
  alert, scan-error alert, start/stop ticker, status defaults, Start without
  scanner fails.
- notify: ntfy path/headers/body, JSON webhook payload, empty URL no-op,
  HTTP error and unreachable webhook errors, IsNtfy.
- server: watch endpoints (401 without token, 200 start/stop, defaults 15m +
  auto-fix on, custom interval/auto-fix off, invalid body 400, seed = last
  result, onResult replaces last result, 501 without controller, GET status).
- UI copy: index/app.js tests assert the Keep watching block, alerts, watch
  status strings and Braun single-scheme CSS (no prefers-color-scheme).

## Non-goals for g-004

Running while the app window/process is closed (native tray app is g-005);
persisting the watch toggle across restarts; email/SMS notifications.
