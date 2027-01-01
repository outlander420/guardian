# WinGet manifests (`microsoft/winget-pkgs`)

Ready-to-submit manifests for publishing Guardian on WinGet (`winget install Outlander420.Guardian`).
Publishing on WinGet is free and does not require GitHub stars. Manifests here
pass Microsoft's official v1.28.0 JSON schemas and use:
- `InstallerType: nullsoft` with silent `/S` (per-user, no admin prompt).
- `Scope: user` (matches our per-user NSIS installer).
- `Microsoft.EdgeWebView2Runtime` package dependency (winget installs WebView2 automatically if missing).
- Publisher `Guardian contributors` and `DisplayVersion` matching NSIS registry values.

## Regenerating for a new release

After a release is published on GitHub (with its `SHA256SUMS` file):

```sh
# Offline, from the release's SHA256SUMS file (stdlib only):
python3 tools/gen_winget.py --version X.Y.Z --sha256-file SHA256SUMS --out packaging/winget/X.Y.Z

# Or directly from GitHub's release asset digests:
python3 tools/gen_winget.py --version X.Y.Z --fetch --out packaging/winget/X.Y.Z
```

New release runs on GitHub Actions also generate and upload a `winget-manifests-vX.Y.Z`
artifact automatically.

## How to submit v0.2.1 via the GitHub website (no terminal, no gh login)

`gh` on this machine has an expired token, so the browser path is fastest (~5 minutes):

1. Open <https://github.com/microsoft/winget-pkgs> and click **Fork** (top right).
   Keep default name `winget-pkgs` under your account.
2. In your fork (`https://github.com/<your-username>/winget-pkgs`), click **Add file** →
   **Create new file**. For each of the 4 files below, paste the exact path in the
   filename box, paste the file contents (copy from the raw link), and click **Commit changes**.
   You can commit all four directly to a new branch (GitHub web UI lets you name a new
   branch like `guardian-0.2.1` on the commit screen when committing to your fork).

   Directory prefix for every file:
   `manifests/o/Outlander420/Guardian/0.2.1/`

   Raw contents to copy (once this repo's `master` is pushed):
   - `Outlander420.Guardian.yaml`
     <https://raw.githubusercontent.com/outlander420/guardian/master/packaging/winget/0.2.1/manifests/o/Outlander420/Guardian/0.2.1/Outlander420.Guardian.yaml>
   - `Outlander420.Guardian.version.yaml`
     <https://raw.githubusercontent.com/outlander420/guardian/master/packaging/winget/0.2.1/manifests/o/Outlander420/Guardian/0.2.1/Outlander420.Guardian.version.yaml>
   - `Outlander420.Guardian.installer.yaml`
     <https://raw.githubusercontent.com/outlander420/guardian/master/packaging/winget/0.2.1/manifests/o/Outlander420/Guardian/0.2.1/Outlander420.Guardian.installer.yaml>
   - `Outlander420.Guardian.locale.en-US.yaml`
     <https://raw.githubusercontent.com/outlander420/guardian/master/packaging/winget/0.2.1/manifests/o/Outlander420/Guardian/0.2.1/Outlander420.Guardian.locale.en-US.yaml>

   (Note: do not paste into the main `master` branch of your fork if GitHub blocks it —
   choose "Create a new branch for this commit and start a pull request".)

3. Open a pull request **from your branch into `microsoft/winget-pkgs:master`**:
   - Title: `New package: Outlander420.Guardian version 0.2.1`
   - Tick the PR checklist boxes (manifest follows schema; tested). Microsoft's bot
     automatically runs schema validation, downloads both installers to verify hashes
     and runs them silently on Windows.
4. Watch the PR Checks tab and respond if a maintainer comments.

Note: because Guardian's Windows installers are currently unsigned, the validation bot
or a reviewer may flag SmartScreen or ask about publisher identity. Applying to
[SignPath](https://signpath.org/) for free open-source code signing resolves that long-term.
Do not respond defensively to bot labels; add a short comment saying builds are open-source
from this repo's GitHub Actions (`release.yml`) and hashes match `SHA256SUMS` on the release.
