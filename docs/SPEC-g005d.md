# SPEC g-005d — Persisted watch settings and desktop notifications

Status: passing (g-005d). Builds on g-004 (keep watch) and g-005 (desktop).
Interface: Braun Functionalism (`DESIGN.md`).

## User flow additions

1. The **Keep watching** panel keeps the existing watch switch, status line and
   autostart row, and adds:
   - **How often**: a native select with `Every 15 minutes` (900 s),
     `Every hour` (3600 s) and `Daily` (86400 s).
   - **Send me a message when something changes**: a checkbox mapped to
     `desktop_notifications`.
   - **Send to my own service (optional)**: a URL input mapped to
     `notify_url`.
   All controls are keyboard accessible, 44px tall, reflect loaded settings,
   and persist changes through `POST /api/settings`. Failed saves revert the
   control and show the error banner.
2. Toggling the watch switch still calls `POST /api/watch/start` /
   `POST /api/watch/stop`; those endpoints now also persist `watch_enabled`.
   Changing the cadence while watching restarts the watcher with the new
   interval.
3. On startup, if `watch_enabled` is true, Guardian auto-starts the watcher
   after the local server starts. The saved cadence is the default interval.
   `--watch-interval` passed explicitly overrides it (and is saved);
   `--notify-url` / `GUARDIAN_NOTIFY_URL` override the saved webhook URL at
   runtime.
4. Notifications use the saved webhook URL when one is set, otherwise native
   desktop notifications when `desktop_notifications` is true, otherwise no
   external notification. Non-webhook notifications are best effort and never
   block scanning; failures are logged.

## Backend

- `internal/settings` (stdlib only): `Settings{watch_enabled,
  watch_interval_seconds (default 900), desktop_notifications (default false),
  notify_url}`, `Defaults`, `Normalize`, `Load(path)`, `Save(path, settings)`,
  `DefaultPath`/`ResolvePath` (`<user config dir>/guardian/settings.json`, next
  to the fix history), and a `Manager` with `Get`/`Update`. Writes are atomic
  (temp file + rename), 0600 file in a 0700 directory. Missing files yield
  defaults; invalid JSON falls back to defaults.
- `internal/notify`: `Desktop` sends native notifications via Linux
  `notify-send`, macOS `osascript -e 'display notification ...'`, or Windows
  `powershell.exe` balloon. Commands run in the background with a timeout; the
  command runner and logger are injectable for tests.
- `internal/server`:
  - `GET /api/settings` (token) returns current settings.
  - `POST /api/settings` (token, 4KB body cap) accepts partial updates of
    `watch_enabled`, `watch_interval_seconds`, `desktop_notifications` and
    `notify_url`; validates interval range and http/https URLs; persists and
    returns the updated settings; starts/stops/restarts the watcher as needed.
  - `POST /api/watch/start` uses the saved interval when no interval is in the
    body and persists `watch_enabled=true`; `POST /api/watch/stop` persists
    `watch_enabled=false`. `Server.StartWatch` is shared with startup
    auto-start.
- `cmd/guardian`: loads settings at startup, wires a settings-aware notifier
  (override webhook > saved webhook > native desktop > quiet), persists the
  watch switch, and auto-starts watching when `watch_enabled` is true.

## Acceptance tests

- `internal/settings`: defaults/missing file, round-trip, manager update and
  reload, 0600 file / 0700 dir, atomic save with no temp leftovers and cleanup
  on failure, invalid JSON fallback, path resolver.
- `internal/notify`: per-OS commands (Linux/macOS/Windows) through a fake
  runner, failure logging, non-blocking behavior, unsupported OS.
- `internal/server`: settings 401/400/200 and persistence round-trip (including
  file reload), partial updates, interval change restarting a running watcher,
  watch start/stop persisting `watch_enabled`, start using the saved interval,
  UI copy and CSS assertions for the new controls.
- `cmd/guardian`: notifier selection prefers webhook over desktop and honours
  the stored settings.

## Non-goals

Push services beyond ntfy/JSON webhooks, per-day schedules beyond the three
cadence choices, and OS notification permission prompts.
