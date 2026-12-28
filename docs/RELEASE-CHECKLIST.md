# Release checklist

Use this for small, frequent releases.

1. `./init.sh` passes (gofmt, vet, Go tests, Python tool tests).
2. `go test -race ./... -count=1` passes.
3. `node --test probe/worker_test.js` passes when the probe or site changed.
4. If the site changed: check the page at desktop and mobile width; no
   horizontal overflow; no placeholder captions or dead links.
5. If the Worker changed: `cd probe && npx wrangler deploy`, then check
   `/health`, CORS preflight and a `/check` call with a nonce.
6. Update `docs/RELEASE-NOTES.md` (what changed and what is still manual).
7. Bump the version tag only after CI is green:
   `git tag vX.Y.Z && git push origin vX.Y.Z`
8. Watch the release workflow; confirm all six packages and `SHA256SUMS`
   are attached to the GitHub Release.
9. Download one artifact and check `--version` and the baked-in probe URL.
10. Post one short update on X/Telegram with the release link.
