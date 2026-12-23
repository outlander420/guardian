# Social journal (X / Twitter)

A small, boring queue for posting what I am working on without sounding like a
brand account. You write the words. The cron only posts what you marked ready.

## How it works

- `social/queue.json` holds drafts. Each item has `text`, `ready` and `posted`.
- Drafts start with `ready: false` and `posted: false`. Nothing goes out until
  you change `ready` to `true`.
- `.github/workflows/social-post.yml` runs once a day at 17:00 UTC and posts
  the first `ready` item that has not been posted, then marks it posted and
  commits the queue change.
- `workflow_dispatch` defaults to a safe **dry run**: it prints the next ready
  post without sending it. Uncheck dry run to post one manually.

## Add a draft

Edit `social/queue.json` from the GitHub web editor (or locally):

```json
{
  "id": "2026-12-25-01",
  "text": "Spent an hour reading router logs today. Still surprised how much is just left on by default.",
  "ready": true,
  "posted": false,
  "posted_at": null
}
```

Keep it under 280 characters. Do not add anything you would not say out loud
to a friend. Journal posts work better than announcements.

Local commands:

```sh
python3 social/post.py --list
python3 social/post.py --dry-run
python3 social/post.py --post
```

## X API setup (one time)

X's API no longer lets new apps use OAuth 1.0a for posting, so this uses
OAuth 2.0 with a refresh token.

1. Go to <https://developer.x.com/> and create a project + app.
2. Open the app's **User authentication settings** → **Set up**.
   - App permissions: **Read and write**
   - Type of App: **Web App / Automated App or bot**
   - Callback URL: `http://127.0.0.1:8788/callback`
   - Website URL: `https://outlander420.github.io/guardian/`
   - Scopes: `tweet.read`, `tweet.write`, `users.read`, `offline.access`
3. Copy the **OAuth 2.0 Client ID** (and Client Secret if shown).
4. If you have a token from older setup, remove it; run the login once:

   ```sh
   python3 social/x_auth.py --client-id YOUR_CLIENT_ID --print-refresh-token
   ```

   A browser opens; approve the app. The refresh token is printed once. The
   local token file is saved to `~/.config/guardian-social/x_tokens.json`
   with mode 600.
5. Add repository secrets at
   <https://github.com/outlander420/guardian/settings/secrets/actions>:

   - `X_CLIENT_ID`
   - `X_CLIENT_SECRET` (if your app has one)
   - `X_REFRESH_TOKEN`

   Optional: add `GH_PAT` (fine-grained token for this repo with secrets
   write permission) so the workflow can save a rotated refresh token back to
   `X_REFRESH_TOKEN` automatically. X can rotate the refresh token when it
   issues a new access token. Without `GH_PAT`, the first run may work and the
   next one may ask you to run `social/x_auth.py` again.
6. Test with **Actions → Social journal → Run workflow**; leave **dry run**
   checked first. Then uncheck it to post one item manually.

If you only want to post from your own computer, you can skip the GitHub
secrets and add a crontab line that runs `python3 social/post.py --post` from
this repo. The local token file refreshes itself.

## Safety

- Tokens are never written to `social/queue.json` or committed.
- The workflow only posts text you set `ready: true` on.
- Nothing is deleted automatically; keep `queue.json` as your journal.
- Do not paste private data, device names or IP addresses in drafts.
