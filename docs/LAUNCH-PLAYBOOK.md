# Guardian Zero-Budget Launch & Discovery Playbook

Everything below works with **\$0 spent** — no custom domain required, no paid ads, no paid code signing. Follow the sections in order.

---

## 1. Redeploy the Cloudflare Probe Worker (Required for the Live Web Tool)

`probe/worker.js` was updated with a strict CORS allowlist (`https://outlander420.github.io` and `http://127.0.0.1` / `http://localhost`) so visitors can run the free **Quick Check** tool right on your website.

```bash
cd /home/yashvardhan/Backup/OpenCode/guardian/probe
npx wrangler deploy
```

Verify CORS preflight returns `204` and allows your GitHub Pages origin:

```bash
curl -i -X OPTIONS "https://guardian-probe.yashv.workers.dev/check" \
  -H "Origin: https://outlander420.github.io" \
  -H "Access-Control-Request-Method: POST" \
  -H "Access-Control-Request-Headers: Content-Type"
```

You should see `HTTP/2 204` and `access-control-allow-origin: https://outlander420.github.io`.

---

## 2. Zero-Budget SEO Indexing (Google & Bing)

Because you're on `https://outlander420.github.io/guardian/` (no custom domain needed), you already have `site/robots.txt`, `site/sitemap.xml`, canonical tags, JSON-LD schema, and 4 focused long-tail guide pages in `site/guides/`.

### Google Search Console
1. Push your changes to `master` so `.github/workflows/pages.yml` deploys the updated `site/`.
2. Open [Google Search Console](https://search.google.com/search-console) and sign in with a Google account.
3. Click **Add property** → choose **URL prefix** (NOT Domain — Domain requires DNS on a custom domain).
4. Enter: `https://outlander420.github.io/guardian/`
5. Pick **HTML file** verification: download the small `googleXXXX.html` file, save it into `site/`, commit, push, and wait ~60s for Pages to deploy.
6. Click **Verify**.
7. Go to **Sitemaps** in the left menu, enter `sitemap.xml`, and click **Submit**.

### Bing Webmaster Tools (free bonus: feeds Bing, DuckDuckGo, and ChatGPT search)
1. Open [Bing Webmaster Tools](https://www.bing.com/webmasters).
2. Choose **Import from Google Search Console** (one click, imports your verified site and sitemap automatically).

---

## 3. Why Reddit Posts Get Taken Down (And How to Fix It)

Most removals on Reddit are **automated** before a human even reads the post. Run through this checklist before every post:

- [ ] **Account karma & age:** Brand-new accounts or low-karma accounts get caught by AutoMod. Spend 5–7 days leaving genuinely helpful comments in the target subreddit *before* posting.
- [ ] **Text post, NOT a link post:** Never submit a bare URL to your site or GitHub as a Link post. Write a self-contained text post sharing the problem you solved and how it works technically, and put the link once near the bottom.
- [ ] **Lead with the free, no-install tool or code — not "Download my app":** Download links to unsigned binaries trigger spam/malware filters instantly. Link to the **AGPL-3.0 GitHub repo** (or the free online port checker) first.
- [ ] **Disclose clearly that you built it:** Write *"I built this open-source tool..."* — hiding authorship looks like astroturfing and gets permanent bans.
- [ ] **Pick the right flair & check the sidebar:** Subreddits like `r/selfhosted` and `r/LocalLLaMA` restrict self-promotion to specific days (e.g., *Feedback Friday* or *Project* flair) or require a comment explaining architecture/license.
- [ ] **Avoid hype words:** Never write "revolutionary", "must-have", "game-changer", or "check out my app". Use plain engineering language.
- [ ] **Message the mods first if unsure:** A 2-sentence modmail (*"Hey mods, I wrote a free AGPL-3.0 Go tool that checks whether local AI servers / UPnP ports are reachable from outside — okay to share a technical write-up?"*) prevents almost every removal.

### Ready-to-Use Templates (Adapt Before Posting)

#### `r/LocalLLaMA` (Focus: Ollama / ComfyUI / Open WebUI / OpenClaw exposure)
> **Title:** I wrote a free open-source checker to see if your Ollama / ComfyUI / Open WebUI port is accidentally reachable from the internet
>
> A lot of us bind Ollama (`11434`), Open WebUI (`3000`/`8080`), LM Studio (`1234`), ComfyUI (`8188`), or OpenClaw (`18789`) to `0.0.0.0` so another machine on the LAN can use them. It's surprisingly easy for a router UPnP rule or port forward to leave one of those reachable from the public internet with no auth.
>
> I built **Guardian** (AGPL-3.0, Go single binary + embedded UI) to check both sides:
> - Scans the local LAN for AI services and risky ports (FTP, RTSP, RDP, VNC, Redis, etc.)
> - Reads the router's UPnP IGD port-forward list
> - Asks a tiny Cloudflare Worker to try connecting back to **only the requester's own public IP** (`CF-Connecting-IP`, no target IP parameter, echoed per-request nonce)
> - Lets you remove risky UPnP mappings with one click, re-verifies from outside, and keeps an Undo log
>
> If you don't want to install anything, there's a free browser-only port check on the site that tests the common ports against your own IP, or you can inspect the full Go + Worker code here:
> `https://github.com/outlander420/guardian`
>
> Happy to answer technical questions or hear which local AI ports I should add next.

#### `r/selfhosted` / `r/homelab` / `r/HomeNetworking`
> **Title:** Built an AGPL-3.0 Go tool that checks what your home router exposes (UPnP + outside TCP probe) and verifies the fix
>
> I wanted something non-technical family members could use to check whether a home Wi-Fi router has accidental UPnP forwards or exposed services (cameras on 554, FTP on 21, RDP/VNC, local AI servers, etc.) without touching `nmap` or a terminal.
>
> Technical details:
> - Core is pure Go stdlib (no runtime cloud account, no telemetry, no database)
> - External probe is ~150 lines of Cloudflare Worker JS that only ever connects back to `CF-Connecting-IP` (cannot be used to scan third parties)
> - Validates resolved UPnP `ControlURL`s to block SSRF/external redirects and cloud metadata IPs
> - Auto-fix in watch mode only touches high-risk or recognized services and respects Undo (won't silently kill gaming/Plex UPnP rules)
>
> Source (AGPL-3.0) + self-hostable probe Worker: `https://github.com/outlander420/guardian`
>
> Note: release binaries are currently unsigned (zero-budget OSS project), so you can also just `go run ./cmd/guardian` or use the browser-only checker for your public IP. Feedback on router compatibility is super welcome!

#### Hacker News — `Show HN`
> **Title:** Show HN: Guardian – Check what your home router exposes and verify UPnP fixes from outside (Go, AGPL-3.0)
>
> I built Guardian to answer one question for home networks: "is anything inside my Wi-Fi reachable from the public internet right now?"
>
> How it works:
> - Single Go binary (stdlib-first core, local-only API on `127.0.0.1` with per-session token + `Host` allowlist + CSP)
> - Unprivileged active `/24` ARP warming + OS neighbor table parsing + service fingerprinting (AI servers, RTSP cameras, FTP, Telnet, SMB, RDP, VNC, Redis, Home Assistant)
> - UPnP IGD SOAP enumeration & removal with Undo, plus `ControlURL` validation
> - Optional outside probe: a tiny Cloudflare Worker (`cloudflare:sockets`) that only ever connects to `CF-Connecting-IP` and echoes a random per-request nonce
> - Repo: `https://github.com/outlander420/guardian` (you can self-host the Worker with `wrangler deploy`)
>
> Known limitations: probe is TCP-only (UDP mappings stay marked suspected, never falsely verified closed), CGNAT can cause mismatches with the router's WAN IP, and prebuilt binaries are unsigned for now. Would love feedback from anyone who tests it against different home routers.

---

## 4. Directories & Package Managers (Step-by-Step)

### A. Software Directories (Free Ongoing Search Traffic)
1. **AlternativeTo** (`https://alternativeto.net/manage/new-application/`):
   - Sign up (free) → Submit Application → Name: `Guardian (Home Network Monitor)`
   - License: `Open Source` (AGPL-3.0), Platforms: `Windows`, `macOS`, `Linux`
   - Tag as alternative to: **Fing**, **GlassWire**, **GRC ShieldsUP**, **Angry IP Scanner**
   - Upload 2 screenshots (overview + quick check) and link to `https://outlander420.github.io/guardian/`.
2. **Product Hunt** (`https://www.producthunt.com/posts/new`):
   - Launch on Tuesday–Thursday (00:01 PT).
   - Lead with the **free online Quick Check** URL (`https://outlander420.github.io/guardian/`) so visitors get value in 2 seconds without downloading an unsigned binary.
3. **MajorGeeks** & **Softpedia**:
   - Use their "Submit Software" form with your GitHub Releases link and `SHA256SUMS` note. Note clearly that the app is AGPL-3.0 open source.

### B. GitHub Awesome Lists (High-Authority Backlinks)
Open clean, one-line PRs following each repo's `CONTRIBUTING.md`:
- `awesome-selfhosted/awesome-selfhosted` (or `awesome-sysadmin`) — check exact category rules
- `pluja/awesome-privacy`
- `sbilly/awesome-security`
- `avelino/awesome-go` (under Networking / Security)

Example entry:
```markdown
- [Guardian](https://github.com/outlander420/guardian) - Find home Wi-Fi devices and UPnP router ports exposed to the internet, close risky mappings with one click, and verify from outside. `AGPL-3.0` `Go`
```

### C. Package Managers (Less SmartScreen/Gatekeeper Friction)
1. **Windows (`winget`):**
   - Install Microsoft's tool: `winget install Microsoft.WingetCreate`
   - Generate manifest from your latest release `.exe`:
     ```powershell
     wingetcreate new https://github.com/outlander420/guardian/releases/download/v0.2.0/Guardian-Setup-0.2.0-windows-amd64.exe
     ```
   - Submit the generated PR to `microsoft/winget-pkgs`.
2. **macOS (`Homebrew Cask`):**
   - Once you have steady downloads (Homebrew requires ~75 stars or notable usage), submit a cask pointing to the `.dmg` URL and its SHA256 from `SHA256SUMS`.
   - Meanwhile, you can immediately host your own free Homebrew tap repo (`outlander420/homebrew-guardian`) with a single `Casks/guardian.rb` file.
3. **Linux (`AUR`):**
   - Create a `guardian-bin` `PKGBUILD` pulling the release `.tar.gz` and its SHA256, and push it to `https://aur.archlinux.org/guardian-bin.git`.

---

## 5. Newsletters & Creators (Step-by-Step)

### Record a crisp 15-second demo GIF first
Show one real story with no fluff:
1. Click **Check my network** (speed up scan to 1.5s)
2. Show 1 exposed service found
3. Click **Fix it for me** → shows **Closed · Verified from outside**
4. Save as a lightweight GIF or MP4 under 5 MB.

### Targets to email / submit
- **TLDR Sec** (`tldrsec.com` — community submission form)
- **Selfh.st Weekly** (`selfh.st` — tip/submit form)
- **Console.dev** (`console.dev/submit`)
- **Changelog News** (`changelog.com/news` — submit news)
- **Homelab / Local AI YouTubers** (channels with 5k–50k subs reply far more often than 1M+ channels)

### 3-Sentence Outreach Email
> Subject: Free AGPL-3.0 tool to find & close exposed home AI/UPnP ports
>
> Hi [Name],
>
> I built **Guardian** (AGPL-3.0, Go), a free local-first desktop app that checks a home Wi-Fi network for exposed services (Ollama, Open WebUI, ComfyUI, RTSP cameras, UPnP port forwards), closes risky UPnP rules in one click, and verifies the fix from outside using a tiny requester-IP-only Cloudflare Worker.
>
> There's also a zero-install browser check here: https://outlander420.github.io/guardian/ (source: https://github.com/outlander420/guardian).
>
> Thought your audience might find it useful — happy to answer any questions!

---

## 6. Free Installer Trust & Code Signing (Remove Scary Warnings at \$0)

### A. VirusTotal Links on Every Release
1. After a GitHub Release publishes, upload `Guardian-Setup-<version>-windows-amd64.exe` (and `macos-arm64.dmg`) to [VirusTotal](https://www.virustotal.com/).
2. Copy the permanent analysis URL and paste it right next to `SHA256SUMS` in the GitHub Release notes.

### B. Free Windows Code Signing via SignPath Foundation
[SignPath Foundation](https://signpath.org/about) gives **100% free EV/OV Windows code signing** to qualifying open-source projects (public repo, active OSI-approved license like AGPL-3.0, reproducible GitHub Actions builds, clear privacy/security policy):
1. Apply at `https://signpath.org/terms` (link `https://github.com/outlander420/guardian`, note AGPL-3.0, public CI in `.github/workflows/release.yml`, and no telemetry).
2. Add a SignPath signing step (GitHub Action) to `.github/workflows/release.yml` once approved.
3. This eliminates the Windows SmartScreen *"Windows protected your PC"* warning for every Windows user at zero cost.
