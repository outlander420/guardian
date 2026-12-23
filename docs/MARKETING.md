# Marketing playbook — Guardian 0.1.5

Goal: get 10+ real non-technical users to install and try Guardian, and collect
honest feedback.

## Positioning line

**Guardian finds what your home Wi-Fi is exposing to the internet, closes what
it safely can, and keeps watching.**

Use this everywhere. Do not oversell; the product is honest and local-first.

## Where to post first

1. **Reddit** — r/selfhosted, r/Ollama, r/LocalLLaMA, r/homelab, r/privacy,
   r/linux. Pick 2-3 communities, not all at once.
2. **Hacker News** — a single "Show HN" post, then reply to every comment.
3. **X / Twitter** — a short thread (3 posts) with the landing page link.
4. **Local-AI / security communities** — OpenClaw, self-hosted AI, home-lab
   Discords/Slacks. Mention the AI wedge directly.
5. **Friends and family** — DM 5-10 people who are non-technical and ask them to
   run the 5-minute test.

## Ready-to-post copy

### Reddit / r/selfhosted, r/Ollama, r/LocalLLaMA

**Title:** I built a small app that finds what your home Wi-Fi is exposing to
the internet and closes it for you.

**Body:**

> I kept seeing local AI tools and cameras quietly become reachable from the
> internet, usually through router settings nobody remembers touching.
>
> Guardian checks your home Wi-Fi and router, shows you in plain words anything
> that can be reached from the internet, then helps you close it and checks
> again from outside.
>
> - Finds devices and local AI services on your Wi-Fi
> - Shows router openings that are reachable from outside
> - Closes what it safely can, with Undo and a "What I did" log
> - Keeps watching while the app is open
> - No account, no telemetry, no terminal
>
> Landing page: <https://outlander420.github.io/guardian/>
> Download: <https://github.com/outlander420/guardian/releases/tag/v0.1.5>
>
> Builds are unsigned, so Windows/macOS will ask you to approve it once.
> If you try it, tell me what confused you — that is the most useful feedback.

### Hacker News

**Title:** Show HN: Guardian finds and closes what your home Wi-Fi exposes to
the internet

**Text:**

> Guardian is a local-only Go app with an embedded vanilla web UI. It scans the
> local network, reads the router's UPnP port-forward list, asks a tiny
> requester-IP-only Cloudflare Worker whether anything is reachable from
> outside, then closes what it safely can with undo.
>
> I built it because non-technical people do not read port lists; they want the
> hole closed and a plain explanation.
>
> Code: <https://github.com/outlander420/guardian>
> Landing page: <https://outlander420.github.io/guardian/>
> Download: <https://github.com/outlander420/guardian/releases/tag/v0.1.5>
>
> Ask me anything about the scan, the probe safety model, or the UI.

### X / Twitter

**Post 1:**

> Your home Wi-Fi quietly exposes things to the internet. Cameras. Local AI.
> Printers. Guardian finds them, closes what it safely can, and keeps watching.
> <https://outlander420.github.io/guardian/>

**Post 2:**

> No account. No telemetry. No terminal. Just one app window and plain words.
> <https://outlander420.github.io/guardian/>

**Post 3:**

> If you want to test it, the 0.1.5 builds are here:
> <https://github.com/outlander420/guardian/releases/tag/v0.1.5>
> Tell me what confused you. That is the most useful feedback.

### Friend / family DM

> Can you do a 5-minute favor? I built a small app that checks whether your
> home Wi-Fi is exposing anything to the internet. If you can install it and
> press one button, I want to see where it confuses you.
> <https://github.com/outlander420/guardian/releases/tag/v0.1.5>

## What not to say

- Do not claim it fixes everything.
- Do not claim signed builds.
- Do not claim it protects them while the app is closed.
- Do not promise it will find every device or every router setting.
- Do not promise it will never make a mistake; the product is honest, keep it
  that way.

## 7-day plan

- Day 1: post on Reddit in one community, reply to every comment.
- Day 2: post on X/Twitter with a short thread.
- Day 3: DM 5-10 friends/family with the friend/family message.
- Day 4: post on Hacker News.
- Day 5: post in one local-AI or self-hosted community.
- Day 6: read the feedback and fix the top 3 complaints.
- Day 7: post a short update ("here is what I changed from your feedback").

## Feedback capture

- Public discussion thread:
  <https://github.com/outlander420/guardian/discussions/1>
- Structured test kit:
  `docs/USER-TEST-SCRIPT.md` and `docs/USER-TEST-NOTES.md`
- Ask every tester to answer four things:
  1. What you tried to do.
  2. What you expected.
  3. What actually happened.
  4. Anything confusing or annoying.
