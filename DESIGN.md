# DESIGN.md — Guardian interface direction

Catalog-pinned direction: **Braun Functionalism** (Interfaces collection,
style 14; reference: pale housing, recessed dark display, paired round keys,
functional colour). See `PRODUCT.md` for product truth.

## Reading

Reading this as: a household network instrument for everyday people, in the
Braun Functionalism visual language, dial ENERGY 2 / RHYTHM 1 / MOTION 1.

## Idea

Guardian looks and behaves like a well-made domestic instrument: a pale
enamel housing (`#EAEAE3`) with fine rules, a **dark recessed display**
(`#292E2D`, ink `#F0F0DF`) where readings appear, and **tactile round keys**
for actions. What you read sits on the dark screen; what you can change sits
on the pale housing as physical-feeling keys. Orange (`#CE4D20`) is the one
signal colour, reserved for an active problem or the primary key; green
(`#597651`) is a working lamp.

Single colour scheme, as the style prescribes: the pale housing is the
identity, and the dark display supplies the contrast. No theme toggle.

## Tokens

- `--bg #D9DAD2` page ground, `--housing #EAEAE3` instrument housing,
  `--panel #F1F1EB` raised panels, `--inset #E4E4DC` recessed wells
- `--edge #B8BAB1` rules and borders, `--edge-strong #7E857C` control borders
  (3.1:1 on the housing, 3.35:1 on panels; the catalog's #9A9F95 fails 3:1 and
  is deliberately darkened)
- `--ink #252722` primary text, `--muted #62645E` secondary text
- `--orange #CE4D20` signal marker and large display numerals,
  `--orange-text #A33C18` small orange text on pale surfaces, `--green #597651`
  working lamp, `--green-text #4C6844` small green text on pale surfaces
- `--screen #292E2D` recessed display, `--screen-ink #F0F0DF`,
  `--screen-muted #B9BDB0`, `--screen-orange #CE4D20` (large numerals only,
  3.09:1), `--screen-green #9DB88F`, `--screen-edge #4A504B`
- `--focus #185579` keyboard focus ring on pale surfaces; inside the dark
  display the focus outline and heading underline switch to `--screen-ink`
- `--font "Helvetica Neue", Helvetica, Arial, sans-serif`

All text pairs are checked against AA; control borders meet 3:1 on the
surfaces they sit on.

## Typography

Helvetica Neue stack. Page title 35px/750 tight tracking; section labels
11px/650 uppercase tracked (the style's numbered index labels); reading
numbers on the dark display use tabular numerals (48–72px/650); body 15px;
secondary 13px; technical details in a system mono inside a ruled disclosure.

## Layout

- Single instrument housing max-width 900px centred on the enamel ground,
  1px `--edge` border, 8px radius, soft outer shadow, 24–30px inner padding.
  The recessed display uses a 6px radius and panels/wells use 3–4px.
- **Masthead**: lowercase bold wordmark "guardian" with a small orange square
  mark; right side shows the surface name ("Home network monitor") in small
  tracked text, like a specimen label.
- **Welcome**: title and lead in the housing; the dark display shows the
  instrument's resting reading ("READY" / "Home network not checked yet");
  below it a consent row and the dark round key **Check my network**; then a
  ruled "What Guardian checks" service list with pictograms and neutral lamps.
- **Scanning**: dark display shows the current step in large screen ink with
  a step index ("02 / 05") and a segmented progress strip; the five steps are
  ruled rows below with round markers.
- **Results**: dark display is the verdict — a large reading (`2` in orange
  with "problems found", or `0` in green with "can be seen from the
  internet"), a plain subline, and a meta row (devices, checked time, outside
  check). Below: "What the internet can see" finding panels (pale raised
  panels with a small orange square marker, title, why, status lamp, round
  keys **Fix it for me** (dark key) and **Show me how** (pale key), ruled
  steps well, technical details disclosure); "Keep watching" control with a
  tactile switch and schedule line; "Alerts" list; "What I did" log with
  Undo keys; "Devices on your Wi-Fi" ruled rows with pictograms and outlined
  status tags.
- **Footer**: one plain privacy line in muted text.

## Keys, states, motion

- Round keys: primary = dark gradient key (`linear-gradient(155deg,#51564E,
  #30352F)`, white text, inset top highlight, subtle drop shadow); secondary
  = pale key (`#F1F1EB`, 1px `#9A9F95`, inset white highlight, soft bottom
  shadow). Hover `filter: brightness(0.96)`, pressed = inset shadow, disabled
  = 0.5 opacity.
- Focus: 2px `#185579` outline, 3px offset on every control.
- Lamps: real state only — orange for a problem, green for clear, muted grey
  for neutral. Always paired with a text label.
- Motion 1: no entrance animation; colour/inset feedback only. The only
  continuous motion is the scanning progress, and it is disabled under
  `prefers-reduced-motion`.
- Controls stay native elements (checkbox switch, buttons, details, links).

## What is deliberately avoided

Blue-purple gradients, glow, glass, dark-only cyber styling, generic white
SaaS cards, pill badges as decoration, fake statistics, fabricated quotes,
em dashes in UI copy, and privacy claims the probe does not keep.
