# SPEC-g006b — First-run clarity and advanced settings cleanup

Status: in progress (2026-12-23)

## User-visible behavior

- The welcome screen gains a short, plain-language onboarding disclosure:
  **What happens during a check**. It explains the three steps (look at Wi-Fi
  and the router, ask the small checking service what it can see, show the
  findings and offer to close anything risky) and states that nothing is
  changed until the user presses a button.
- The optional webhook field is hidden behind an **Advanced** disclosure in
  the Keep watching panel, so the main settings stay simple for
  non-technical users.
- No new dashboard, theme toggle, chart or extra screen is added.

## Scope

- `ui/index.html`
  - welcome onboarding `<details>`
  - advanced `<details>` around the optional webhook field
- `ui/style.css`
  - disclosure styling for onboarding and advanced summaries
- `internal/server/server_test.go`
  - assert the new onboarding copy

## Out of scope

- Brand-specific router guidance.
- Probe Worker deployment.
- IPv6 audit.
- Update checker or signed builds.
- Any new analytics, telemetry or account system.
