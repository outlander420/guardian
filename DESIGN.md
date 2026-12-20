# DESIGN.md — Guardian interface direction

Catalog-pinned world: **Braun Functionalism** (Interfaces collection, style
14), executed in Operate mode: a working security product first, with the
world lending type, palette, density and one signature move. Product truth is
in `PRODUCT.md`.

## Reading

Reading this as: a household network instrument for everyday people, in the
Braun Functionalism visual language, dial ENERGY 2 / RHYTHM 2 / MOTION 2.

## Idea

Guardian reads like a flat, matte precision instrument and a printed report at
once: a cool pale grey-green housing ground with no gradients or shadows,
hairline rules, one flat graphite reading display with oversized tabular
numerals, and a strong Swiss type scale. Every block is a surface or a rule,
never a floating card. Orange is the single action and signal colour; green
marks clear and watching states.

## Dials

- **ENERGY 2**: one decisive focal point per screen — the flat reading display.
- **RHYTHM 2**: asymmetric welcome (large headline, consent and checks left;
  reading display right), results opening with a split header (compact
  graphite readout tile left; oversized editorial verdict and Check again key
  right) over a two-column report (findings left on the ground; watch, alerts
  and history right; devices in a flat panel below).
- **MOTION 2**: motion behaves like a mechanical readout: the scan is the one
  authored sequence (clip-path reveal, one-shot orange beam sweep per step,
  step title swap, segmented progress), the status figure ticks when it
  changes, findings arrive once with a short stagger, the watch lamp breathes
  while live, and keys press 1px. Everything reduces to color/opacity
  feedback under reduced motion.

## Color

- `--bg #E7E8E2` cool pale grey-green housing ground (flat, no gradient)
- `--surface #F6F6F2` flat panels, `--surface-2 #DDDFD7` wells
- `--border #CBCDC5` hairlines, `--border-strong #6F7169` control and section
  borders (4.02:1 on the ground, 4.57:1 on panels, 3.68:1 on wells)
- `--ink #161714` text (14.60:1 on ground, 16.61:1 on panels),
  `--muted #50524C` secondary text (6.42:1 on ground, 7.31:1 on panels,
  5.89:1 on wells)
- `--accent #C9461B` solid primary fill (white text 4.80:1),
  `--accent-strong #A93A15` hover/active and small orange text (6.36:1 with
  white; 5.87:1 on panels, 5.16:1 on ground, 5.10:1 on `--accent-soft`);
  active primary is `#96320F` (white 7.61:1), `--accent-soft #F5E3D8`
  warning tint
- `--green #4E6B46` lamp, `--green-text #3F5A38` (6.18:1 on `--green-soft`,
  7.10:1 on panels), `--green-soft #E1E9DC` clear tint
- `--screen #171815` flat graphite display, `--screen-2 #1D1F1B` (secondary
  display tone). On `--screen` / `--screen-2`: `--screen-ink #F1F0E7`
  15.59:1 / 14.52:1, `--screen-muted #A7AAA0` 7.56:1 / 7.04:1,
  `--screen-orange #FF7A45` 6.90:1 / 6.43:1, `--screen-green #9CCB8F`
  9.64:1 / 8.98:1; `--screen-line #2F322C`; the on-display key border is
  `#727E77` (4.22:1 on `--screen`, 3.93:1 on `--screen-2`; hover `#8A9690`
  5.81:1 / 5.42:1)
- `--focus #185579` on pale surfaces (6.52:1 on ground, 7.41:1 on panels);
  `--screen-ink` inside the display

All text pairs meet WCAG AA; control borders and focus rings meet 3:1 on the
surfaces they sit on. Selection uses `--accent-strong` with white text; the
caret is `--accent`; scrollbars are themed from `--border-strong`/`--bg`.

## Typography

Self-hosted Schibsted Grotesk (variable 400–900) for all display, heading,
body and label roles, and IBM Plex Mono (400/500/600) only for measurements,
counts, timestamps, ports and technical data. No tracked uppercase eyebrows:
labels are sentence case, small and quiet; headings carry their own weight.

Role scale:

- Page title `h1`: clamp 2.9–5.1rem, weight 800, line-height 0.94,
  tracking -0.038em, balanced, max 11ch.
- Reading figure: clamp 4.4–7rem, weight 800, line-height 0.78, tabular,
  tracking -0.04em; word variant clamp 2–3.2rem, line-height 1.02.
- Readout caption / display heading: 1.35rem, weight 600, line-height 1.2,
  tracking -0.018em.
- Results verdict heading: clamp 2.4–4.25rem (mobile clamp 2.2–3.2rem),
  weight 800, line-height 0.96, tracking -0.038em, balanced, max 14ch
  (16ch on mobile).
- Section titles: 1.05rem, weight 700; finding titles: 1.16rem, weight 700.
- Lead 1.0625rem/1.6 (max 49ch), body 0.9–0.95rem, notes 0.82–0.84rem,
  data labels 0.72–0.78rem. Technical details values use Plex Mono 0.74rem.

## Signature move: the reading display

A flat graphite panel (`--screen`), 1px dark border, 14px radius, no gradient
or shadow. Inside: a small sentence-case label and a state lamp on top; an
oversized numeral (orange for problems, green for clear, ink for neutral)
with a short caption below; and a footer of readout stats separated by
hairlines. On the welcome screen it sits at rest ("Ready", three "Not yet"
readouts); on results it is a compact readout tile beside the editorial
verdict; scanning uses a full-width version showing the current step with a
five-segment strip and a 2px orange beam along the bottom edge; errors show
"!".

## Layout and components

- Shell max-width 1120px, 28px gutters (18px under 560px); top bar with the
  2x2 tile brand mark, "Guardian" and "Home network monitor" at left and a
  flat lamp + "Watching" readout at right; hairline rule below.
- Welcome: two-column grid (headline, lead, consent row, orange key and the
  three-item "What Guardian checks" ruled list on the left; reading display
  on the right). Collapses to one column under 920px.
- Results: banner (when present), then a split header row: a compact flat
  graphite readout tile (label + lamp, figure, caption, three stats) at left
  (5 of 12 columns) and, at right, an oversized editorial verdict sentence
  (e.g. "Two things are open to the internet."), a subline, and a footer row
  with a plain summary line and the "Check again" key. Below a hairline rule,
  a report grid: "What the internet can see" findings on the ground at left,
  separated by hairlines (no cards, no shadows), each with a 36px outlined
  icon square, title with inline severity tag, verification line with lamp,
  why text, action keys, flat steps well, technical details disclosure; right
  rail has "Keep watching" (flat bordered panel), "Alerts" and "What I did"
  panels; "Devices on your Wi-Fi" is a flat panel across the bottom with ruled
  device rows and indented service rows. The header collapses to one column
  under 920px.
- Buttons: 8px radius, 44px minimum height (50px large), solid orange primary
  with a 1px darker border (hover darkens to `--accent-strong`, active
  darkens further and presses 1px), neutral surface secondary, dark "on
  display" key with a visible `#727E77` border. Checkbox and watch switch are
  custom-drawn around real native inputs with 44px-tall hit areas.
- Tags are compact mono outlined labels; logs use hairline rows with lamps
  and aligned tabular time text; technical details use a +/− marker.

## Motion

- Focal sequence (scanning): display clip-path reveal on arrival, a one-shot
  2px orange beam sweeping across the display's bottom edge on each step
  change (760ms), step-title swap on each progress change, and segmented
  progress filling green/orange.
- Feedback: the reading figure rolls from its previous value (old value
  fades up 280ms while the new one rises 360ms); findings enter once with a
  40–160ms stagger (380ms); panels arrive at 90–130ms; banner drops 6px in;
  keys press 1px; the switch thumb slides; the Watching lamp breathes
  (opacity 1→0.4, 2.8s) while live. Hover changes are gated to
  `@media (hover: hover)` so touch devices do not keep stuck hover states.
- Easing is exponential ease-out `cubic-bezier(0.16, 1, 0.3, 1)`. Content is
  visible by default; spatial animation only runs under
  `prefers-reduced-motion: no-preference`, and reduced motion keeps color and
  state transitions legible with the scan beam hidden.

## What is deliberately avoided

Purple/blue gradients, glass, glow, dark-only cyber styling, floating
shadowed cards, identical icon-card grids, tracked uppercase eyebrow labels,
hero-metric gradients, fake statistics or quotes, em dashes in UI copy, and
privacy claims the probe does not keep.
