# Sharing Guardian — notes

This is not a campaign. It is a small app I made, and the goal is to find
people who actually have this problem and see if Guardian is useful to them.

## The short version

I built a small app that checks your home Wi-Fi and router, shows you in plain
words what can be reached from the internet, and helps you close it.

## Where to post

Pick one place at a time. Do not paste the same thing everywhere on the same
day.

- r/selfhosted **weekly New Project Megathread** (standalone new-project
  posts under 3 months old are redirected there; use the subreddit's
  Project Name / Repo / Description / Deployment / AI Involvement template)
  or r/LocalLLaMA
- Hacker News (one Show HN post)
- friends and family who use their own Wi-Fi
- a small self-hosted or local-AI chat you are already in

## Post drafts

Use these as a starting point. Change the words so they sound like you. Short
and specific is better than polished.

### Reddit

**Title:** I made a small app to see what my router was exposing to the internet

**Body:**

I was poking around my own network and found an FTP setting on my router that
I did not know was open. That was enough to make me build a small app for it.

Guardian checks the devices on your Wi-Fi, looks at the router's shared
ports, and checks from outside whether anything actually answers. It shows
what it finds in plain words. It can close some things through the router, and
for the rest it gives you steps to do it yourself. It checks again after.

It is free and open source, no account, nothing sent anywhere except a small
check from outside that only sends port numbers and a random code.

The first release is Windows, macOS and Linux. Builds are unsigned, so your
computer will ask you to approve it once.

If you try it, tell me what confused you or what it missed. I am looking for
10 people to test it properly.

<https://outlander420.github.io/guardian/>

### Hacker News

**Title:** Show HN: Guardian — see what your home network exposes to the internet

**Text:**

I built Guardian because I wanted a plain answer to a simple question: can
anything on my home network be reached from outside, and if so, can I close
it?

It is a small Go app with an embedded web UI. It scans the local network,
reads the router's UPnP forwarding list, and asks a tiny Cloudflare Worker
whether those ports answer from the internet. The Worker only checks the
caller's own IP. If it finds a router mapping it can safely remove, it can
close it and re-check. Everything else gets plain steps.

It is early and unsigned for now. I am mostly looking for feedback from people
who do not spend their day in a terminal.

Code: <https://github.com/outlander420/guardian>
Landing page: <https://outlander420.github.io/guardian/>
Download: <https://github.com/outlander420/guardian/releases/latest>

### X / Twitter

These are written as journal notes, not ads.

> I made a small app because I found an FTP setting on my router that I did
> not know was open. It checks your home Wi-Fi for things like that and shows
> them in plain words.
> <https://outlander420.github.io/guardian/>

> It is free and open source. No account. No telemetry. The only thing that
> leaves your computer is a small outside check that sends port numbers and a
> random code.
> <https://outlander420.github.io/guardian/>

> I am looking for 10 people to try it and tell me where it breaks or confuses
> them. Windows, macOS and Linux builds are here:
> <https://github.com/outlander420/guardian/releases/latest>

### Message to a friend

> Hey, can you do me a quick favor? I made a small app that checks if your
> home Wi-Fi is exposing anything to the internet. Can you install it, press
> the button once, and tell me if anything is confusing? It takes like five
> minutes. Here is the download:
> <https://github.com/outlander420/guardian/releases/latest>

## Things not to say

- Don't say it fixes everything.
- Don't say it protects you when the app is closed.
- Don't say the builds are signed. They are not.
- Don't call it enterprise-grade or AI-powered.
- Don't pretend to be a happy user. Be the person who built it.

## What to do with replies

- Reply to every real question.
- Ask what they tried and what happened.
- Write it down in `docs/USER-TEST-NOTES.md`, or just keep a plain list.
- Do not argue with criticism. Fix the top confusion first.

## A simple week

- Day 1: post in one subreddit. Stay around to answer.
- Day 2: post the short X note.
- Day 3: message five people you know.
- Day 4: Show HN.
- Day 5: post in one small community you are already part of.
- Day 6: fix the top three confusions.
- Day 7: reply with a short update on what changed.

## Journaling on X

If you want to post day-to-day notes instead of announcements, put drafts in
`social/queue.json` and see `social/README.md`. Nothing posts until you mark a
draft `"ready": true`.

## Feedback links

- Tester queue: <https://github.com/outlander420/guardian/discussions/2>
- Test script: `docs/USER-TEST-SCRIPT.md`
- Notes template: `docs/USER-TEST-NOTES.md`
- Recruitment notes: `docs/TESTER-RECRUITMENT.md`
