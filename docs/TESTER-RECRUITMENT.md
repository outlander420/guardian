# Tester recruitment plan — Guardian 0.2.0

Goal: get **10 non-technical testers** to install Guardian, run one check, and
tell us what confused them.

## Who counts as a tester

- Uses their own home Wi-Fi.
- Does not know what a port, IP address, or terminal is.
- Can install a desktop app and click a button.
- Is willing to spend about 10 minutes and answer 4 short questions.

## Where to find them

1. **Friends and family** — 5 people you already know.
2. **Local AI / self-hosted communities** — 2 people from Ollama, OpenClaw, or
   self-hosted groups.
3. **Home-network / privacy communities** — 2 people from a home-lab or
   privacy group.
4. **One stranger** from a public post who is genuinely curious.

## Outreach message

Keep it casual and specific. Change the words so it sounds like you.

> Hey, can you do me a quick favor? I built a small app that checks if your
> home Wi-Fi is exposing anything to the internet. Can you install it, press
> the button once, and tell me if anything is confusing? Should take about
> five minutes.

## What to send them

1. The download link for their OS:
   <https://github.com/outlander420/guardian/releases/tag/v0.2.0>
2. The short “what happens” note:
   - Guardian looks at your Wi-Fi and router.
   - It asks a small checking service on the internet what it can see.
   - It shows you what it found and offers to close anything risky.
   - Nothing is changed until you press a button.
3. The tester queue to join:
   <https://github.com/outlander420/guardian/discussions/2>

## What to ask after the test

1. What did you try to do?
2. What did you expect to happen?
3. What actually happened?
4. Was anything confusing or annoying?

## How to track results

- Use `docs/USER-TEST-NOTES.md`.
- One row per tester.
- Mark each task as pass / confused / failed.
- Do not invent data.

## After the 10 tests

1. List the top 3 confusions.
2. Fix those before adding any new features.
3. Post a short update in the same channels:
   “I changed these three things based on your feedback.”

