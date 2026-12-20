# DESIGN.md — Guardian interface direction

This is the design direction for Guardian's app window. It is a proposal by
the build team for the product owner to confirm or override before launch.

## Reading

Reading this as: a home safety check app for non-technical households, in a
printed household-safety-notice language, dial ENERGY 2 / RHYTHM 2 / MOTION 1.

## Idea

Guardian should feel like a careful inspector's written notice left on your
kitchen table: calm, legible, plain-spoken, and specific. Not a hacker
dashboard, not a SaaS landing page, not a dark "cyber" console.

The one memorable device is the **findings ledger**: results are ruled entries
on paper-like ground with a clear verdict line, a severity word, the plain
sentence, and a short proof line. No floating cards, no glow, no pills.

## Dials

- **ENERGY 2**: confident editorial headline and a clear verdict, kept quiet
  everywhere else.
- **RHYTHM 2**: welcome is an open invitation with a numbered explanation;
  results switch to a verdict header, a ruled findings ledger, and compact
  device rows. Sections differ by what they carry.
- **MOTION 1**: hover and focus transitions only; no ambient loops. The scan
  screen communicates progress through real state (current step, progress
  track), not perpetual animation.

## Color

Two themes, both checked against WCAG AA with the contrast checker.

Light (default):
- `--bg #E9EDE6` soft sage plaster ground
- `--surface #FBFBF7` paper
- `--ink #16201B` green-black text
- `--muted #4C5B53` secondary text
- `--rule #C6CFC7` hairline rules, `--rule-strong #6B7F74` control borders
  (3.6:1 on the ground, meets the 3:1 non-text bar)
- `--accent #1E5B45` pine green (primary action, focus, AI labels)
- `--signal #A63A1F` brick red (needs attention)
- `--caution #7A5600` dark amber (worth a look)
- `--ok #1D6A47` deep green (checked and clear)

Dark:
- `--bg #111815`, `--surface #18221D`, `--ink #EDF1EC`, `--muted #A8B6AD`
- `--rule #33443A`, `--accent #2F7A5B` (button) / `#7FC8A5` (labels, links)
- `--signal #F08A6C`, `--caution #E0B052`, `--ok #7CD3A3`

Why this palette: sage and paper read as household materials rather than a
tech product; pine is the single working accent; brick appears only where
something is actually wrong. No blue-purple gradients, no neon, no glow.

## Typography

- **Display: Bitter** (bundled, OFL). A sturdy slab serif with warmth: it
  carries headlines and verdicts like a printed notice, and keeps a human
  voice without looking like a luxury magazine.
- **Body: Atkinson Hyperlegible Next** (bundled, OFL). Drawn for readers who
  need maximum legibility. Guardian is for non-technical and low-vision users,
  so the body face is a functional choice, not a style pick.
- **Technical details: system monospace**, used only inside the collapsed
  technical details disclosure.

Both fonts are bundled as latin-subset WOFF2 files (about 48 KB total) and
served from the app itself; no external font CDN, no tracking.

## Layout and signature

- Single column, max-width 760px, generous margins, fluid type that holds at
  360px wide and at 200% zoom.
- Header: a small custom doorway mark (a door inside a frame with a handle)
  plus the wordmark, and a plain text theme toggle ("Dark mode" / "Light
  mode").
- Welcome: headline, one plain paragraph, the consent line and primary button
  together in a tinted block, then a numbered explanation of what will happen
  (the order is real, so numbering carries information).
- Scanning: heading, live progress sentence, a five-segment progress track,
  and the five real steps. Done steps show a tick, the current step is bold.
- Results: verdict heading and meta line; "What the internet can see" as
  ruled findings; "Devices on your Wi-Fi" as compact rows with custom line
  icons for computer, router, camera, and unknown; "Check again" at the end.
- Footer: one honest privacy sentence: the outside check sends only port
  numbers and a random code to a small probe service; files and device names
  stay here.

## Icons and marks

Custom, simple line drawings made for this app: a doorway mark, a monitor, a
router, a camera, an unknown-device badge, and a tick. They describe real
things in the UI; no sparkles, stars, robots, or generic icon-library look.

## What is deliberately avoided

- Dark-only "cyber" styling, blue-purple gradients, glow, glass, neon.
- Pill buttons and pill chips; cards with large radii and soft shadows.
- Colored left stripes, uppercase wide-tracked labels, emoji decoration.
- Floating card grids where ruled entries read more clearly.
- Any claim on screen that the product cannot back up.
