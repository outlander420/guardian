# Release checklist

Use this for small, frequent releases.

1. `./init.sh` passes (gofmt, vet, Go tests, Python tool/site tests).
2. `go test -race ./... -count=1` passes.
3. `node --test probe/worker_test.js` and `python3 tools/check_site.py` pass.
4. If the site changed: check the page at desktop and mobile width; no
   horizontal overflow; no placeholder captions or dead links.
5. If the Worker changed: `cd probe && npx wrangler deploy` (requires wrangler
   login), then check `/health`, CORS preflight and a `/check` call with a nonce.
   Note Go/site clients tolerate both old and new Worker `reason` formats.
6. Update `docs/RELEASE-NOTES.md` (what changed and what is still manual) and
   `feature_list.json` / `progress.md`.
7. Bump the version tag only after CI is green (the release workflow itself
   also runs tests, `-race`, site checks and requires `GUARDIAN_PROBE_URL`):
   `git tag vX.Y.Z && git push origin vX.Y.Z`
8. Watch the release workflow; confirm all **14 installer assets** (10
   versioned installers + 4 stable download aliases `Guardian-Windows-*.exe`
   and `Guardian-macOS-*.dmg`) and `SHA256SUMS` (15 files total) are attached
   to the GitHub Release, macOS `minos` is `13.x`, and Windows `/S`
   install/uninstall smoke passed. A `winget-manifests-vX.Y.Z` workflow
   artifact is also produced for WinGet submission.
9. Download one artifact and check `--version` and that a real scan can reach
   the outside check (baked `defaultProbeURL` fallback works when `probe_url`
   is empty in settings).
10. Post one short update on X/Telegram with the release link.
