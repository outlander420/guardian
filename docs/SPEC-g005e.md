# SPEC-g005e — Close to tray and single-instance guard

Status: implemented (g-005e). Builds on g-005 (native desktop shell and
tray) and keeps the g-005d settings, notifications, autostart, and
scan/fix/watch behavior unchanged.

## User-visible behavior

1. Closing the native Guardian window with its close button (or Cmd+W on
   macOS) hides the window instead of stopping Guardian. The local server,
   keep-watch scheduler, desktop notifications, and tray/menu-bar icon keep
   running, and **Open Guardian** in the tray brings the hidden window back.
   **Quit Guardian** in the tray still stops Guardian and exits.
2. Only one Guardian runs per user. Launching a second copy (desktop, login
   entry, or browser dev flow) before the first exits prints
   `Guardian is already running.` and exits with status 0 without starting a
   second local server, watcher, or tray icon.
3. `--version` still prints the version and exits even while Guardian is
   running.

## Close to tray per OS

`internal/desktop` installs the close-to-tray hook on the native window
handle returned by the webview (`webview.WebView.Window()`), after the smoke
early-return so `--smoke` behavior is unchanged. If the native handle is
missing or the hook cannot be installed, Run logs
`guardian: close-to-tray is not available on <os>; closing the window will
exit` and falls back to the previous behavior (window close exits).

- **Linux (GTK 3 / WebKitGTK 4.1):** connects a `delete-event` handler to the
  `GtkWindow`. The handler calls `gtk_widget_hide` and returns `TRUE`, so GTK
  does not destroy the window and the GTK main loop stays alive. **Open
  Guardian** calls `gtk_widget_show`, `gtk_window_deiconify` and
  `gtk_window_present`. **Quit Guardian** dispatches `webview.Terminate`
  (`gtk_main_quit`), after which the process exits. The `delete-event`
  handler keeps the GtkWindow alive when the close button is used, so the
  window is hidden rather than destroyed, then the server shuts down.
  Limitation: the tray icon is a D-Bus StatusNotifierItem and needs a desktop
  tray host (GNOME requires an extension).
- **macOS (Cocoa / WKWebView):** replaces the window delegate with
  `GuardianWindowDelegate`, whose `windowShouldClose:` calls
  `orderOut:nil` and returns `NO`. The red close button and Cmd+W hide the
  window while the app and menu-bar item stay running. **Open Guardian**
  calls `makeKeyAndOrderFront:` and `activateIgnoringOtherApps:YES`.
  **Quit Guardian** stops the webview run loop and destroys the webview.
  Cmd+Q still terminates the app as the normal macOS quit shortcut.
- **Windows (Win32 / WebView2):** subclasses the `HWND` window procedure
  with `SetWindowLongPtrW`, chaining to the previous procedure.
  `WM_CLOSE` calls `ShowWindow(SW_HIDE)` and returns 0 instead of letting the
  webview destroy the window; **Open Guardian** calls `ShowWindow(SW_SHOW)`
  or `SW_RESTORE` followed by `SetForegroundWindow`. **Quit Guardian** dispatches
  `webview.Terminate` (`PostQuitMessage`), and `Destroy` cleans up the window.

## Single-instance guard

`internal/singleinstance` uses a per-user lock file at
`<user config dir>/guardian/guardian.lock` (Linux
`$XDG_CONFIG_HOME/guardian/guardian.lock` or
`~/.config/guardian/guardian.lock`; macOS
`~/Library/Application Support/guardian/guardian.lock`; Windows
`%AppData%\guardian\guardian.lock`). The `guardian` folder is created with
mode 0700 and the lock file with mode 0600. The lock file is left on disk;
the OS releases the lock when the process exits, so a stale file never blocks
the next launch.

- **Linux/macOS:** `flock(fd, LOCK_EX|LOCK_NB)` on the open lock file held for
  the lifetime of the process. A second process gets `EWOULDBLOCK`/`EAGAIN`,
  mapped to `ErrAlreadyRunning`.
- **Windows:** `CreateFile` + `LockFileEx` on byte 0 of the same per-user lock
  file with `LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY`; an
  `ERROR_LOCK_VIOLATION` maps to `ErrAlreadyRunning`. This is the per-user
  file-locking equivalent of a named mutex.

`cmd/guardian.run` calls `acquireInstanceLock` after flag parsing and the
`--version` check and before loading/writing settings, loading a fixture,
binding the listener, starting the server/watcher, or creating a tray icon.
On `ErrAlreadyRunning` it prints `Guardian is already running.` to stdout and
returns 0. The returned lock is held via `defer` until `run` returns. If the
lock path cannot be resolved or opened for an unexpected reason, Guardian
logs `guardian: single-instance check unavailable: ...` to stderr and
continues without the guard (fail-open so a broken config folder does not
prevent the app from starting).

## Limitations

- The close-to-tray hooks are native cgo code and cannot be exercised in a
  headless test environment without GTK 3/WebKitGTK 4.1 and a desktop
  session. They are verified statically and compiled on the release matrix;
  the CI `--smoke` test checks that the webview loads the UI but does not
  click the close button or tray items. Closing the window, choosing
  **Open Guardian**, and choosing **Quit Guardian** remain on the
  fresh-machine manual checklist in `README.md`.
- A second launch only prints the plain message and exits; it does not raise
  or focus the window of the already-running instance.
- The single-instance lock is per user (not system-wide): two different OS
  users can each run their own Guardian.

## Tests and verification

- `internal/singleinstance`: first acquisition succeeds; a second acquisition
  returns `ErrAlreadyRunning`; release allows a later acquisition; release is
  idempotent; empty path and unusable folder return errors; folder/file
  permissions are 0700/0600; default path is the per-user config
  `guardian/guardian.lock`.
- Existing settings, autostart, desktop API, notification, watch, scan, and
  fix tests remain unchanged and passing.
- Two-process fixture smoke (run one instance on a test port, launch a second
  copy): second copy prints `Guardian is already running.`, exits 0, and does
  not start a second server.
