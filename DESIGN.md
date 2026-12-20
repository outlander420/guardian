# DESIGN.md — Guardian interface direction

Catalog-pinned world: **Braun Functionalism** (Interfaces collection, style
14), executed in Operate mode: a working security product first, with the
world lending type, palette, density and one signature move. Product truth is
in `PRODUCT.md`.

## Reading

Reading this as: a household network instrument for everyday people, in the
Braun Functionalism visual language, dial ENERGY 2 / RHYTHM 2 / MOTION 1.

## Idea

Guardian reads like a precision domestic instrument wrapped in a modern web
app: a warm limestone studio ground, warm-white panels, a single **dark
graphite reading display** with oversized tabular numerals and an orange
signal lamp, and orange as the one action colour. Standard web components
(buttons, checkbox, switch, disclosure, cards) carry the interaction; the
instrument world lives in the type, the palette, the readout density and the
display itself.

## Dials

- **ENERGY 2**: one decisive focal point per screen — the reading display.
- **RHYTHM 2**: asymmetric welcome (copy left, display right), results as a
  display band over a two-column work area (findings left; watch, alerts and
  history right; devices below).
- **MOTION 1**: one authored arrival (cards rise 8px with a short stagger),
  physical press feedback, a sliding switch thumb. Reduced motion removes all
  of it.

## Color

- `--bg #E8E7DF` warm limestone ground with a soft top-light studio gradient
- `--surface #FBFAF6` cards, `--surface-2 #F3F2EB` wells
- `--border #DAD8CD` hairlines, `--border-strong #7F857B` control borders
  (3.05:1 on the ground, 3.63:1 on cards)
- `--ink #1D1F1B` text, `--muted #5C6058` secondary text
- `--accent #C9461B` (orange) solid primary action fill (white text 4.80:1;
  hover uses `--accent-strong` 6.36:1),
  `--accent-strong #A93A15` small orange text (6.09:1 on cards),
  `--accent-soft #F8E8DF` problem tint
- `--green #4E6B46` lamp, `--green-text #3F5A38` (6.49:1 on `--green-soft`),
  `--green-soft #E7EEE2` clear tint
- `--screen #1E2320` (display bottom) and `--screen-2 #272D29` (display top)
  form the graphite display gradient. On `--screen` / worst-case top stop
  `--screen-2`: `--screen-ink #F3F2E4` 14.15:1 / 12.47:1,
  `--screen-muted #A6ADA3` 6.93:1 / 6.11:1, `--screen-orange #FF7A45`
  6.17:1 / 5.44:1, `--screen-green #9CCB8F` 8.62:1 / 7.60:1;
  `--screen-line #3A413C`; the on-display key border is `#727E77`
  (3.32:1 on `--screen-2`, 3.77:1 on `--screen`; hover `#8A9690` 5.20:1)
- `--focus #185579` on pale surfaces; `--screen-ink` inside the display

All text pairs meet WCAG AA; control borders and focus rings meet 3:1 on the
surfaces they sit on.

## Typography

Self-hosted Barlow (400/500/600/700) for text and numerals, Barlow Semi
Condensed (500/600/700) for tracked uppercase labels and instrument captions.
Page title clamp 2.5–3.7rem/700 tight tracking; display figure 3.9–6.4rem/700
tabular; display heading 1.31rem/600; body 0.9–1.06rem; labels 0.72rem/600
with 0.12–0.14em tracking. Monospace only inside collapsed technical details.

## Signature move: the reading display

A rounded graphite panel with an inset top highlight, a diagonal glass sheen
and a soft long shadow. Inside: a small tracked label and a state lamp on top,
an oversized numeral (orange for problems, green for clear, ink for neutral)
beside a plain headline and subline, and a footer of three readout stats
(devices, outside check, watching) separated by hairlines with the "Check
again" key on the right. The welcome screen shows the same display in its
resting state ("Ready", three "Not yet" readouts); scanning shows the current
step with a five-segment strip; errors show "!".

## Layout and components

- Shell max-width 1080px, 24px gutters; top bar with the 2×2 tile brand mark,
  "Guardian" and "Home network monitor" at left and a "Watching" chip at right.
- Welcome: two-column grid (copy + consent + primary action + three-item
  "What Guardian checks" list on the left; reading display on the right).
- Results: banner (when present), reading display band, then a grid:
  "What the internet can see" findings on the left; "Keep watching", "Alerts"
  and "What I did" panels stacked on the right; "Devices on your Wi-Fi" panel
  across the bottom. Collapses to one column under 900px.
- Finding cards: 42px icon tile (camera, chip, router or alert), severity
  label, title, verification line with lamp, why, Fix it for me (orange) /
  Show me how (outline) buttons, error box, ruled steps well, technical
  details disclosure.
- Buttons: 10px radius, 44px minimum height (50px large), solid orange
  primary with top highlight and soft orange shadow (hover darkens to
  `--accent-strong`), neutral surface secondary, dark "on display" key for
  Check again with a visible `#727E77` border. Checkbox and watch switch are
  custom-drawn around real native inputs with 44px-tall hit areas.
- Tags are compact outlined labels; logs use hairline rows with lamps and
  aligned time text.

## What is deliberately avoided

Purple/blue gradients, glass, glow, dark-only cyber styling, identical
icon-card grids, numbered decorative eyebrows, fake statistics or quotes,
em dashes in UI copy, and privacy claims the probe does not keep.
