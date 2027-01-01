# Plan — applying the video's "get paid, ship it, marketing" advice to Guardian

Source video: "How I Built a Profitable App SOLO at 19 (uni student / beginner
friendly / with AI)" — https://www.youtube.com/watch?v=Z69ML-V9F8E

This plan maps the useful advice to Guardian, flags the parts that conflict
with Guardian's existing promises, and lists what accounts or decisions are
needed before implementation.

## What the video recommends

### Mindset / idea
- Solve a pain people pay for; marketing decides whether it makes money.
- Find something already working, read 1–2 star reviews of competitors, and
  write the idea as one sentence: "my app helps X do Y so they get Z".
- Build a simple, lovable, complete v1: one or two core features, good looks,
  works on day one.

### Build
- Design first, then build in small steps; test one feature and move on.
- Stick to one stack.
- AI helps build; it does not replace marketing.

### Get paid
- Add payments from day one, not after launch.
- Video recommends hard paywalls over freemium, an onboarding flow that asks
  questions and shows value, and testing free trials.
- Start simple on paywall testing; add A/B tooling later once revenue exists.

### Ship it
- Treat the store page like a landing page: clear title, searchable keywords,
  first screenshots are the headline, no repeated keywords between shots.
- Reviews are social proof. Ask real early users for honest feedback; never
  fake reviews.
- If a store rejects you, fix exactly what it names and resubmit.
- Ship updates fast; consistent updates help ranking and trust.

### Marketing
- Waitlist before launch; build a list of people ready to try it.
- Short-form video is the main organic engine: post about problems, not ads.
- The first second decides everything; open with a result or a hook.
- Find formats from competitors, post consistently, try several formats, and
  only pay for ads once a format already works organically.
- Keep a public feedback loop (Reddit/feedback board with upvotes) and fix the
  issues with the most demand.
- Batch content; use scripts (FFmpeg/Python) to speed up video production.
- Protect fixed time for the work; consistency beats one big launch.

## What fits Guardian and what does not

| Video advice | Guardian reality | Decision |
|---|---|---|
| Mobile app / App Store / RevenueCat / ASO | Guardian is a Go desktop app (Windows, macOS, Linux) with a static GitHub Pages site | Use the desktop equivalents: GitHub Releases, landing page, screenshots, README, release notes, software directories, SEO guides. No RevenueCat. |
| Hard paywall from day one | D-G-009 promises Keep watching, notifications and the outside check stay free forever | Do **not** put the shipped free core behind a paywall. Build a Pro tier for extra value (multiple networks, exportable reports, priority router recipes) and test willingness to pay early. |
| Onboarding questions and paywall tests | Guardian's first screen is intentionally one button, no account | Keep first-run simple; add a short optional "Was this useful? / What were you trying to do?" prompt only after a scan or fix. No login wall. |
| PostHog / A/B testing | Guardian promises no telemetry in the app | Do not add app analytics. Optionally use cookieless Cloudflare Web Analytics on the **website only**, or skip analytics entirely. |
| Waitlist before launch | Site is live and v0.2.0 is already released | Add a release-updates/waitlist capture now, tied to a real channel the user already has (GitHub Discussions, Telegram bot, or an email form). |
| Short-form video / reels | No TikTok/Instagram/YouTube account automation exists | Build a local short-video generator (FFmpeg + Python) and batch a week of vertical videos; upload manually or through official platform tools. Auto-posting to TikTok/Instagram needs approved APIs and business accounts. |
| Reddit / Twitter posting | X queue + daily cron already exist in `social/`; Reddit has no poster | Use official APIs + a user-approved queue. Do **not** auto-post from a browser or mass-post to communities. |

## Phases

### Phase 0 — conversion and feedback foundation (small, immediate)

1. **Release-updates capture**
   - Add a clear "Get release updates" path on the site.
   - Options depending on the owner's choice: Telegram channel/bot, GitHub
     Discussions watch, or a free hosted email form.
   - No fake urgency and no tracking pixels.
2. **Real screenshots / demo video**
   - Replace abstract placeholders with 2–3 real app screenshots (welcome,
     results, fix) and a 30-second vertical clip.
   - Update README, landing page and GitHub release text with the same shots.
   - Keep the existing animated demo section.
3. **Feedback board**
   - Use GitHub Discussions (already enabled) with an "Ideas / Feedback"
     category and a simple upvote convention.
   - Add a "Send feedback" link in the app footer or settings.
   - Use the existing 10-user test script and notes template.
4. **Ship-fast loop**
   - Add a short release checklist; keep patch releases small and frequent.
   - Add an "Updates" link/version display in the app (link to Releases, no
     telemetry, no forced update check).
5. **Tester recruitment**
   - Run the existing 10-tester recruitment plan before adding more features.

### Phase 1 — get paid (Pro license, keeping the free promise)

1. **Decide the Pro boundary** (needs owner input)
   - Recommended Pro features: multiple networks, exportable history/report,
     priority fix recipes, maybe scheduled cloud-free backups.
   - Never remove or restrict: scan, plain results, Fix it for me, outside
     check, Undo, Keep watching, notifications.
   - Pricing test: ask the first 10 testers directly; consider a one-time
     "Founding Pro" license ($29–39) or monthly ($4–6 / month).
2. **Checkout**
   - Zero fixed-cost options to evaluate: Lemon Squeezy, Polar, Gumroad, or a
     Stripe Payment Link. All charge per transaction, no monthly host cost.
   - Requires an owner account. No payment server is needed for offline keys.
3. **Offline license keys**
   - Implement Ed25519 key generation/verification in a new `internal/license`
     package; ship the public key in the binary; store a license key in user
     settings.
   - Add a small Pro activation screen and `docs/SPEC-g007.md`.
   - Add tests for valid, expired, tampered and wrong-product keys.
4. **Pricing / Pro page**
   - Add a simple static "Pro" section to the site after real tests show
     willingness to pay; link to checkout and explain exactly what is free.
   - No dark patterns, no forced trial, no countdown timers.

### Phase 2 — marketing engine (manual approval, API-safe)

1. **X / Twitter**
   - Already built: `social/queue.json`, `social/post.py`, `social/x_auth.py`
     and daily GitHub Actions cron.
   - Needed from owner: X developer app client ID/secret and refresh token.
   - Use journal-style posts about what is being built; one post a day at most.
2. **Reddit (official API only)**
   - Build a Reddit queue/poster using Reddit's official OAuth API, mirroring
     the X queue: drafts in `social/reddit-queue.json`, require `ready: true`,
     post only to an allowlisted subreddit per run.
   - Needed from owner: Reddit app client ID/secret + refresh token, chosen
     subreddits, agreement to each subreddit's self-promotion rules.
   - Require manual approval for every post; no automatic comments, no DMs,
     no cross-posting to communities that have not allowed it, no vote
     manipulation.
   - For the first 2–4 weeks, post as a person in relevant threads and link to
     the free online check or the repo, not a download link.
3. **Short-form video**
   - Build a local `content/` generator using FFmpeg + Python:
     - 9:16 1080x1920 clips, 20–35 seconds, burned-in captions.
     - Reuse real app recordings/screenshots; no fake UI.
     - Formats: "one problem, one result", "before/after scan", "router FTP
       guide", "what leaves your computer" privacy explainer.
   - Batch 5–7 clips in one sitting; keep a content calendar in the repo.
   - Posting: export ready-to-upload files + captions; publish manually or
     through official platform tools. Auto-posting to TikTok/Instagram needs
     approved APIs and accounts; do not browser-automate them.
4. **Waitlist + launch beats**
   - Once updates capture exists, post the free online check link with a
     one-line hook; invite people to join the release list or tester queue.
   - Use the public feedback board for top requests; ship one visible fix per
     week and post the before/after.

### Phase 3 — measure and improve

- Track only useful signals: downloads, outside-check calls, feedback
  submissions, Pro interest, and the 10 test completion rate.
- Do not add silent app analytics; if site analytics is wanted, use a
  cookieless option and say so on the page.
- After 10 tests: fix the top 3 confusions, then decide pricing and whether
  Pro checkout goes live.

## What is needed from the owner

### Accounts / credentials (do not paste secrets in chat; add them through the
appropriate login/secret screen)
- **X/Twitter:** developer app client ID + client secret; run
  `python3 social/x_auth.py --client-id ... --print-refresh-token`; add
  `X_CLIENT_ID`, `X_CLIENT_SECRET`, `X_REFRESH_TOKEN` to GitHub secrets.
- **Reddit:** create a Reddit app at reddit.com/prefs/apps (script app), get
  client ID/secret, complete OAuth once; choose allowed subreddits.
- **Payments:** choose Lemon Squeezy / Polar / Gumroad / Stripe Payment Link;
  sign up if not already; product name and price.
- **Release updates:** choose one: Telegram bot/channel, GitHub Discussions,
  or an email form provider.
- **Short video accounts:** TikTok, Instagram, YouTube Shorts — for manual or
  native scheduled uploads; decide if you want to record screen clips or have
  us generate from screenshots/demo.
- **Optional site analytics:** Cloudflare Web Analytics (cookieless) or none.

### Decisions
1. Pro boundary and price: which features are Pro, one-time vs monthly, and
   whether to test pre-orders.
2. Waitlist channel preference.
3. Whether to add a cookieless site analytics tool (app stays telemetry-free).
4. Reddit subreddit allowlist and whether every post requires explicit
   approval (recommended: yes).

## On automated browser posting

I cannot open a browser and post as you on Reddit or X. Platforms prohibit
automated/bulk posting and detection can suspend your account; there is also
no browser profile or login for your accounts here. The safe path is:

1. Official platform APIs with **your** OAuth credentials.
2. A draft queue where every post needs your `ready: true` / approval.
3. No automated comments, DMs, voting, or mass cross-posting.
4. For communities that forbid self-promotion, do not post; answer real
   questions and link the free tool only when on-topic.

## Suggested order once approved

1. Phase 0.1 (release updates) + Phase 0.3 (feedback board) + Phase 0.2 (real
   screenshots) — fastest trust/conversion wins.
2. Phase 2.1 (activate X queue) and Phase 2.2 (Reddit official poster with
   approval queue).
3. Phase 1 (pricing decision + offline license + checkout) after the first
   10 user conversations.
4. Phase 2.3 (short-video generator) and Phase 3 (weekly measure/fix loop).


## Status (2026-12-28)

- Phase 0.1: release updates link added via GitHub Releases RSS feed on the
  site/README (zero accounts, no tracking).
- Phase 0.3: public feedback board created at
  https://github.com/outlander420/guardian/discussions/3 and linked from the
  site/README.
- Phase 0.4: `docs/RELEASE-CHECKLIST.md` added.
- Still open: real screenshots/short video, 10 user tests, waitlist channel
  choice, Pro pricing/checkout decision, X/Reddit API credentials.

- 2027-01-01 update: real fixture screenshots captured from the Nordic UI and
  committed at `site/assets/screenshots/results.png` and `welcome.png`, and
  embedded in `README.md` (no real LAN data — fixture RFC1918/TEST-NET only).
