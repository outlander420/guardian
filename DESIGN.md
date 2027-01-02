# DESIGN.md — Guardian interface direction

Approved Stitch direction: **Option 2: Nordic Utility** (single daylight scheme).
Product truth is in `PRODUCT.md`. Zero external CDNs; all fonts (`Schibsted Grotesk`
variable + `IBM Plex Mono`) are bundled and self-hosted under `/fonts/`.

## Reading

Guardian is a calm, daylight household network monitor in the Nordic Utility
visual language: crisp white hairline cards floating slightly over a soft cool
canvas, restrained cobalt primary actions, warm amber-ochre for exposures that
need attention, and safe teal for verified clear and live watching states.

## Color

- `--bg #F8F9FF` cool daylight canvas
- `--surface #FFFFFF` pure white elevated cards
- `--surface-low #EFF4FF` subtle cool wells, icon tiles, and technical details blocks
- `--surface-base #E6EEFF` progress tracks and active chips
- `--border #DCE1EC` subtle card and row hairlines
- `--border-variant #C4C5D5` control and secondary button borders
- `--border-strong #757684` hover/strong control borders
- `--ink #0D1C2E` primary text
- `--muted #444653` secondary text
- `--primary #00288E` primary cobalt action fill (`--primary-hover #1E40AF`, `--on-primary #FFFFFF`)
- `--warn-bg #FFF5ED` / `--warn-ink #682C00` / `--warn-accent #9B4500` / `--warn-border #FD8A42` for confirmed or suspected exposures
- `--safe #0F766E` / `--safe-bg #E6F4F1` / `--safe-ink #0B4F4A` / `--safe-border #A7D9D2` for safe, verified clear, and watching states
- `--error #BA1A1A` / `--error-bg #FFDAD6` / `--error-ink #93000A` / `--error-border #F0B2AB` for failed actions and interrupted checks
- `--focus #00288E` keyboard focus ring

Single daylight scheme only (no `@media (prefers-color-scheme: ...)`).

## Typography

Self-hosted `Schibsted Grotesk` (variable 400–900) for UI headings, body copy,
controls, and labels; `IBM Plex Mono` (400/500/600) strictly for ports,
addresses, counts, timestamps, and technical details values. Tabular numerals
are enabled on all numeric readouts.

Key roles:
- Welcome title `h1`: clamp 2.15–3.1rem, weight 700, tracking -0.03em.
- Verdict heading: clamp 1.5–1.75rem (28px at desktop), weight 700, tracking -0.025em.
- Section titles: 1.0–1.05rem, weight 700.
- Finding titles: 1.06rem, weight 700.
- Body copy: 0.875–0.92rem; quiet metadata 0.76–0.84rem; technical details mono 0.74rem.

## Layout and components

- **Top utility bar**: geometric cobalt shield SVG mark + `Guardian` / `Home network monitor` at left; live teal `Watching` pill chip (`#watch-chip`) with breathing lamp at right.
- **Welcome (`#screen-welcome`)**: two-column daylight grid with headline, lead, collapsible `What happens during a check`, pure-white consent card (44px native checkbox hit target + cobalt `Check my network` button), and `What Guardian checks` panel on the left; pure-white `Network reading` card on the right. Collapses to one column under 960px.
- **Scanning (`#screen-scanning`)**: centered pure-white card with cobalt status pill, current step heading, segmented progress bar (teal done, cobalt active) with subtle cobalt beam sweep, and crisp hairline step list.
- **Error (`#screen-error`)**: centered pure-white card with error pill, plain-language explanation, and cobalt `Try again` button.
- **Results (`#screen-results`)**:
  - Banner (`#banner.notice`) when an action completes, warns, or fails.
  - **Master Verdict Card (`.result-head`)**: pure-white hairline card with status pill, `#status-figure` + `#status-lamp`, subline metadata, bold 28px verdict heading, quiet summary line, cobalt bulk `Close the ones Guardian can` button, crisp hairline `Check again` button, and subtle cool stat strip (`Devices`, `Outside check`, `Watching`).
  - **Middle band (`What the internet can see`)**: 2-column equal card grid (`.exposure-grid`, collapsing to 1 column when only 1 item, all-clear, or below 860px). Each card shows severity badge pill (amber-ochre for high/medium), verification evidence status with lamp, icon tile, title, plain-language why, plain device name line (IP addresses and port numbers live inside `Technical details`, per AGENTS.md rule 5), action buttons (`Fix it for me`, `Show me how`, `Open router settings` anchor, `I closed it, check again`), expandable `#EFF4FF` steps well, and hairline collapsible `Technical details` with chevron rotation.
  - **Lower 3-column utility band (`.results-grid`)**: 4 cols `Devices on your Wi-Fi` / 5 cols `Keep watching` settings / 3 cols activity stack (`What I did` + `Alerts`). Expands cleanly to 2 balanced columns when no activity panels have items, and stacks cleanly to 1 column below 960px.
- **Controls**: 8px radius buttons with 44px minimum height, cobalt primary, hairline white secondary; native checkbox and switch controls maintain >= 44px hit targets; `<select class="select-input">` uses a crisp wrapped SVG chevron for consistent vertical alignment and strict CSP compliance.

## Motion

Subtle, calm transitions using exponential ease-out `cubic-bezier(0.16, 1, 0.3, 1)`:
- Arrival fade/rise on cards and findings (short stagger).
- One-shot cobalt beam sweep on scan step changes and step-title swap.
- Gentle lamp breathing on the live `Watching` chip.
- All spatial animation respects `prefers-reduced-motion: no-preference`, with reduced motion hiding the scan beam and minimizing durations.

## What is deliberately avoided

External CDN assets (Tailwind, Google Fonts, icon fonts), dark-box leftover displays, gradients, glass/blur, em dashes in UI copy, terminal jargon in primary labels, and dynamic data assigned via `innerHTML`.

### Service status tags (v0.2.2 clarity rule)
- **Open from internet** (`tag-risky`, amber-ochre): only for services that match an outside-confirmed exposure.
- **Wi-Fi only** (`tag-local`, calm cobalt on `--surface-low`): risky services whose port was tested externally and did not answer (not open from the internet).
- **On Wi-Fi** (`tag-local`): risky services not yet tested from outside (never claim confirmed open from outside).
- **Unconfirmed** (`tag` neutral): services matching a `suspected` exposure (router rule present but outside check not confirming reachability) — never labelled "Open from internet" or "answered from the internet".
- **AI service** (`tag-local`): AI services on Wi-Fi that were not matched to an outside-confirmed exposure.
- Quiet nameless zero-service neighbors render inside a calm `details.quiet-devices` disclosure rather than standalone "Unknown device" cards.
