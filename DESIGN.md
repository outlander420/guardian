# DESIGN.md — Guardian interface direction

Direction for Guardian's app window. First version (editorial "notice") was
rejected as too much of a design concept; this is the shipped direction: a
mainstream consumer security app.

## Reading

Reading this as: a household security companion app for everyday people, in
the visual language of mainstream consumer apps (router, password manager,
smart-home companion apps), dial ENERGY 2 / RHYTHM 1 / MOTION 1.

## Idea

Guardian should look like an app a real product team ships: a calm cool-grey
canvas, white cards with soft borders and 14px radius, one clear blue accent
for actions, semantic green/amber/red only for states, and a system font
stack. Familiar patterns, no gimmicks: a top app bar, a status card at the
top of the results, a list of finding cards with a primary action, a device
list card, and a "What I did" activity list.

The goal is authenticity, not novelty. Someone should believe this is an
installed consumer app they can trust with their home network.

## Dials

- **ENERGY 2**: a clear status card with an icon and one headline; quiet
  everywhere else.
- **RHYTHM 1**: consistent app surfaces (cards on a grey canvas) with the
  same spacing rhythm across screens.
- **MOTION 1**: short color/transform transitions (150–200ms), button press
  scale, and a spinner only while work is running. Respects reduced motion.

## Color

Light (default):
- `--bg #F4F6F9` cool grey canvas
- `--surface #FFFFFF` cards, `--surface-2 #F8FAFC` subtle rows
- `--border #E2E8F0` hairline, `--border-strong #6B7A90` control borders (4:1+)
- `--text #0F172A`, `--muted #475467`
- `--primary #2563EB`, hover `#1D4ED8`, soft `#EFF6FF`
- success `#067647` on `#ECFDF3`; warning `#B54708` on `#FFFAEB`;
  danger `#B42318` on `#FEF3F2`

Dark:
- `--bg #0B1220`, `--surface #111A2C`, `--surface-2 #16233A`
- `--border #23324B`, `--border-strong #6E819C`
- `--text #E6EDF7`, `--muted #98A6BA`
- `--primary #2563EB` (white text), links/labels `#60A5FA`
- success `#75E0A7` on `#10291F`; warning `#FEC84B` on `#2A1F0A`;
  danger `#FDA29B` on `#2A1215`

All pairs were checked with the contrast checker (AA; non-text borders ≥3:1).
Blue is the single action accent; green/amber/red appear only on real states.

## Typography

System UI stack (`-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto,
"Helvetica Neue", Arial, sans-serif`) with a compact scale: 32px page title,
22px status headline, 17px card titles, 16px body, 14px secondary, 13px
badges. Monospace only inside collapsed technical details. No web fonts, no
external requests.

## Layout

- Top app bar: blue rounded-square shield mark + "Guardian", and a plain
  "Dark mode" / "Light mode" toggle on the right.
- Column max-width 680px, 20px gutters on phones, 24–32px on desktop.
- Welcome: app mark, "Check your home network", short lead, consent + primary
  button card, then a "What Guardian checks" card with three icon rows.
- Scanning: one card with a spinner, live progress text, a five-segment
  progress bar, and the five steps with done/active markers.
- Results: status card (icon, headline, subline, "Check again"), then
  "What the internet can see" finding cards (severity label, title,
  verification badge, why, actions, optional steps panel, technical details),
  optional "What I did" activity card with Undo, and a "Devices on your Wi-Fi"
  list card.
- Footer: one honest privacy sentence.

## Components and states

- Buttons: 10px radius, 44px min height (36px for small inline buttons like
  Fix it for me / Undo), blue primary with white text,
  white secondary with border, pressed scale 0.98, visible focus ring.
- Badges: small rounded pills for real states only ("Checked from the
  internet", "Not double-checked from outside", "This device", "AI service",
  "Needs attention", "Info").
- Icons: one consistent 24px stroke set drawn for this app (shield-check,
  wifi, router, monitor, camera, help, globe, alert, check, undo, close).
- Fix feedback: a banner above the status card after Fix it for me / Undo,
  with an Undo button when a fix succeeded; failures stay on the finding card
  with a plain message and open the manual steps.
- Empty, loading and error states each say what happened and what to do next.

## What is deliberately avoided

Blue-purple gradients, glow, glass, dark-only "cyber" styling, custom serif
or display fonts, decorative left stripes, fake stats, fabricated quotes,
em dashes in UI copy, and privacy claims the probe does not keep.
