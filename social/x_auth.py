#!/usr/bin/env python3
"""One-time local OAuth 2.0 PKCE login for posting to X.

Create an app in the X developer portal first:
- User authentication settings: OAuth 2.0
- Type of App: Web App / Automated App or bot
- Callback URL: http://127.0.0.1:8788/callback (must match exactly)
- Scopes: tweet.read, tweet.write, users.read, offline.access

Then run:
  python3 social/x_auth.py --client-id YOUR_CLIENT_ID

The tokens are saved to ~/.config/guardian-social/x_tokens.json (mode 600).
For GitHub Actions, copy the refresh token into the X_REFRESH_TOKEN secret.
"""

from __future__ import annotations

import argparse
import base64
import hashlib
import http.server
import json
import os
import secrets
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request
import webbrowser
from pathlib import Path

AUTH_URL = "https://x.com/i/oauth2/authorize"
TOKEN_URL = "https://api.x.com/2/oauth2/token"
SCOPES = "tweet.read tweet.write users.read offline.access"
DEFAULT_TOKEN_FILE = Path.home() / ".config" / "guardian-social" / "x_tokens.json"


def pkce_pair() -> tuple[str, str]:
    verifier = secrets.token_urlsafe(64)
    challenge = base64.urlsafe_b64encode(hashlib.sha256(verifier.encode("ascii")).digest()).decode("ascii").rstrip("=")
    return verifier, challenge


def exchange_code(code: str, verifier: str, client_id: str, client_secret: str, redirect_uri: str) -> dict:
    form_data = {
        "grant_type": "authorization_code",
        "code": code,
        "redirect_uri": redirect_uri,
        "code_verifier": verifier,
        "client_id": client_id,
    }
    headers = {
        "Content-Type": "application/x-www-form-urlencoded",
        "Accept": "application/json",
    }
    if client_secret:
        raw = f"{client_id}:{client_secret}".encode("utf-8")
        headers["Authorization"] = "Basic " + base64.b64encode(raw).decode("ascii")
    req = urllib.request.Request(
        TOKEN_URL,
        data=urllib.parse.urlencode(form_data).encode("utf-8"),
        headers=headers,
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=25) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        body = exc.read(800).decode("utf-8", "replace")
        raise SystemExit(f"token exchange failed ({exc.code}): {body}") from exc
    except urllib.error.URLError as exc:
        raise SystemExit(f"could not reach X token endpoint: {exc.reason}") from exc
    if "refresh_token" not in payload or "access_token" not in payload:
        raise SystemExit("X did not return both access_token and refresh_token")
    payload["expires_at"] = __import__("time").time() + float(payload.get("expires_in", 7200))
    return payload


class CallbackServer(http.server.HTTPServer):
    allow_reuse_address = True


def run_flow(args: argparse.Namespace) -> int:
    client_id = (args.client_id or os.environ.get("X_CLIENT_ID") or "").strip()
    if not client_id:
        print("Set --client-id or X_CLIENT_ID first.", file=sys.stderr)
        return 2
    client_secret = (args.client_secret or os.environ.get("X_CLIENT_SECRET") or "").strip()
    redirect_uri = f"http://127.0.0.1:{args.port}/callback"
    verifier, challenge = pkce_pair()
    state = secrets.token_urlsafe(24)
    params = {
        "response_type": "code",
        "client_id": client_id,
        "redirect_uri": redirect_uri,
        "scope": SCOPES,
        "state": state,
        "code_challenge": challenge,
        "code_challenge_method": "S256",
    }
    url = AUTH_URL + "?" + urllib.parse.urlencode(params)
    result: dict = {}

    class Handler(http.server.BaseHTTPRequestHandler):
        def log_message(self, *_args):
            return

        def do_GET(self):
            parsed = urllib.parse.urlparse(self.path)
            if parsed.path != "/callback":
                self.send_response(404)
                self.end_headers()
                return
            query = urllib.parse.parse_qs(parsed.query)
            if query.get("state", [""])[0] != state:
                result["error"] = "state mismatch"
                body = b"Login failed: state mismatch. Close this tab and try again."
            elif "code" not in query:
                result["error"] = query.get("error_description", query.get("error", ["no code"])[0])
                body = b"Login failed. Close this tab and try again."
            else:
                result["code"] = query["code"][0]
                body = b"Guardian can close this tab now."
            self.send_response(200 if "code" in result else 400)
            self.send_header("Content-Type", "text/plain; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    try:
        server = CallbackServer(("127.0.0.1", args.port), Handler)
    except OSError as exc:
        print(f"Could not listen on 127.0.0.1:{args.port}: {exc}", file=sys.stderr)
        return 2
    print(f"Open this URL in your browser if it does not open automatically:\n{url}\n")
    print(f"Waiting for callback on {redirect_uri} ...")
    if not args.no_browser:
        try:
            webbrowser.open(url)
        except Exception:
            pass
    server.handle_request()
    server.server_close()
    if result.get("error"):
        print(f"Login failed: {result['error']}", file=sys.stderr)
        return 1
    code = result["code"]
    payload = exchange_code(code, verifier, client_id, client_secret, redirect_uri)
    token_store = {
        "client_id": client_id,
        "client_secret": client_secret,
        "access_token": payload["access_token"],
        "refresh_token": payload["refresh_token"],
        "expires_at": payload["expires_at"],
        "scope": payload.get("scope", SCOPES),
    }
    path = Path(args.token_file).expanduser()
    path.parent.mkdir(parents=True, exist_ok=True)
    os.chmod(path.parent, 0o700)
    fd, tmp = tempfile.mkstemp(prefix="x-token-", suffix=".json", dir=str(path.parent))
    try:
        os.fchmod(fd, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            json.dump(token_store, fh, indent=2)
            fh.write("\n")
        os.replace(tmp, path)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise
    print(f"Saved X tokens to {path} (mode 600).")
    if args.print_refresh_token:
        print("X_REFRESH_TOKEN=" + payload["refresh_token"])
    else:
        print("To see the refresh token for GitHub Actions, run this again with --print-refresh-token.")
    return 0


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--client-id", default="")
    p.add_argument("--client-secret", default="")
    p.add_argument("--port", type=int, default=8788)
    p.add_argument("--token-file", default=str(DEFAULT_TOKEN_FILE))
    p.add_argument("--no-browser", action="store_true")
    p.add_argument("--print-refresh-token", action="store_true")
    return run_flow(p.parse_args(argv))


if __name__ == "__main__":
    raise SystemExit(main())
