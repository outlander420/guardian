#!/usr/bin/env python3
"""Post the next ready entry from social/queue.json to X.

Uses X API v2 OAuth 2.0 user-context tokens. Nothing is posted unless --post
is passed. Credentials come from environment variables or a local token file
created by social/x_auth.py.
"""

from __future__ import annotations

import argparse
import base64
import json
import os
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parent
QUEUE = ROOT / "queue.json"
TOKEN_URL = "https://api.x.com/2/oauth2/token"
TWEET_URL = "https://api.x.com/2/tweets"
DEFAULT_TOKEN_FILE = Path.home() / ".config" / "guardian-social" / "x_tokens.json"


def load_queue(path: Path = QUEUE) -> dict:
    with path.open(encoding="utf-8") as fh:
        data = json.load(fh)
    if not isinstance(data, dict) or not isinstance(data.get("posts"), list):
        raise ValueError("queue.json must look like {\"posts\": [ ... ]}")
    return data


def save_queue(data: dict, path: Path = QUEUE) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp = tempfile.mkstemp(prefix="queue-", suffix=".json", dir=str(path.parent))
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            json.dump(data, fh, indent=2, ensure_ascii=False)
            fh.write("\n")
        os.replace(tmp, path)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


def text_length(text: str) -> int:
    # X counts UTF-16 code units, not Unicode code points.
    return len(text.encode("utf-16-le")) // 2


def validate_text(text: str) -> list[str]:
    problems: list[str] = []
    if not text.strip():
        problems.append("text is empty")
    if text_length(text) > 280:
        problems.append(f"text is {text_length(text)} characters in UTF-16 (max 280)")
    return problems


def next_ready_post(data: dict) -> dict | None:
    for post in data.get("posts", []):
        if post.get("ready") is True and post.get("posted") is not True:
            return post
    return None


def load_token_file(path: Path) -> dict:
    if not path.exists():
        return {}
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError):
        return {}


def save_token_file(path: Path, token: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp = tempfile.mkstemp(prefix="x-token-", suffix=".json", dir=str(path.parent))
    try:
        os.fchmod(fd, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            json.dump(token, fh, indent=2)
            fh.write("\n")
        os.replace(tmp, path)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


def is_expired(tokens: dict) -> bool:
    expires = tokens.get("expires_at")
    if not expires:
        return False
    try:
        return float(expires) <= time.time() + 60
    except (TypeError, ValueError):
        return True


def basic_auth(client_id: str, client_secret: str) -> str:
    raw = f"{client_id}:{client_secret}".encode("utf-8")
    return "Basic " + base64.b64encode(raw).decode("ascii")


def refresh_access_token(tokens: dict, client_id: str, client_secret: str) -> dict:
    refresh = tokens.get("refresh_token")
    if not refresh:
        raise RuntimeError("no refresh token; run social/x_auth.py first")
    form = {
        "grant_type": "refresh_token",
        "refresh_token": refresh,
        "client_id": client_id,
    }
    headers = {
        "Content-Type": "application/x-www-form-urlencoded",
        "Accept": "application/json",
    }
    if client_secret:
        headers["Authorization"] = basic_auth(client_id, client_secret)
    req = urllib.request.Request(
        TOKEN_URL,
        data=urllib.parse.urlencode(form).encode("utf-8"),
        headers=headers,
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=25) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        body = exc.read(600).decode("utf-8", "replace")
        raise RuntimeError(f"token refresh failed ({exc.code}): {body}") from exc
    except urllib.error.URLError as exc:
        raise RuntimeError(f"could not reach X token endpoint: {exc.reason}") from exc
    if "access_token" not in payload:
        raise RuntimeError("token refresh response did not include an access token")
    updated = dict(tokens)
    updated["access_token"] = payload["access_token"]
    updated["expires_at"] = time.time() + float(payload.get("expires_in", 7200))
    if payload.get("refresh_token"):
        updated["refresh_token"] = payload["refresh_token"]
    if payload.get("scope"):
        updated["scope"] = payload["scope"]
    return updated


def post_tweet(text: str, access_token: str) -> str:
    body = json.dumps({"text": text}).encode("utf-8")
    req = urllib.request.Request(
        TWEET_URL,
        data=body,
        headers={
            "Authorization": "Bearer " + access_token,
            "Content-Type": "application/json",
            "Accept": "application/json",
            "User-Agent": "guardian-social-journal/1.0",
        },
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=25) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        raw = exc.read(600).decode("utf-8", "replace")
        raise RuntimeError(f"posting failed ({exc.code}): {raw}") from exc
    except urllib.error.URLError as exc:
        raise RuntimeError(f"could not reach X API: {exc.reason}") from exc
    tweet_id = (payload.get("data") or {}).get("id")
    if not tweet_id:
        raise RuntimeError("X API response did not include a tweet id")
    return tweet_id


def resolve_tokens(args: argparse.Namespace) -> tuple[str, dict | None]:
    token_path = Path(args.token_file).expanduser() if args.token_file else DEFAULT_TOKEN_FILE
    file_tokens = load_token_file(token_path)
    client_id = (args.client_id or os.environ.get("X_CLIENT_ID") or file_tokens.get("client_id") or "").strip()
    client_secret = (args.client_secret or os.environ.get("X_CLIENT_SECRET") or file_tokens.get("client_secret") or "").strip()
    access = (args.access_token or os.environ.get("X_ACCESS_TOKEN") or file_tokens.get("access_token") or "").strip()
    refresh = (args.refresh_token or os.environ.get("X_REFRESH_TOKEN") or file_tokens.get("refresh_token") or "").strip()

    tokens = dict(file_tokens)
    if refresh:
        tokens["refresh_token"] = refresh
    if access:
        tokens["access_token"] = access
    if client_id:
        tokens["client_id"] = client_id
    if client_secret:
        tokens["client_secret"] = client_secret

    if tokens.get("access_token") and not is_expired(tokens):
        return tokens["access_token"], None
    if tokens.get("refresh_token") and tokens.get("client_id"):
        updated = refresh_access_token(tokens, tokens["client_id"], tokens.get("client_secret", ""))
        return updated["access_token"], updated
    if tokens.get("access_token"):
        return tokens["access_token"], None
    raise RuntimeError(
        "no usable X credentials. Set X_CLIENT_ID and X_REFRESH_TOKEN, "
        "or run: python3 social/x_auth.py --client-id ..."
    )


def persist_rotated_token(updated: dict, args: argparse.Namespace) -> None:
    if not updated or not updated.get("refresh_token"):
        return
    new_refresh_file = os.environ.get("X_NEW_REFRESH_TOKEN_FILE", "").strip()
    if new_refresh_file:
        path = Path(new_refresh_file)
        path.parent.mkdir(parents=True, exist_ok=True)
        os.chmod(path.parent, 0o700)
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(updated["refresh_token"])
        return
    token_path = Path(args.token_file).expanduser() if args.token_file else DEFAULT_TOKEN_FILE
    # Only persist refresh tokens to the local token file, never to queue.json.
    if token_path.exists():
        save_token_file(token_path, updated)


def cmd_post(args: argparse.Namespace) -> int:
    data = load_queue(Path(args.queue))
    post = next_ready_post(data)
    if not post:
        print("No ready posts in social/queue.json.")
        return 0
    problems = validate_text(post.get("text", ""))
    if problems:
        print(f"Post {post.get('id')} is not valid: " + "; ".join(problems), file=sys.stderr)
        return 2
    access_token, updated = resolve_tokens(args)
    persist_rotated_token(updated, args)
    tweet_id = post_tweet(post["text"], access_token)
    post["posted"] = True
    post["posted_at"] = datetime.now(timezone.utc).isoformat(timespec="seconds").replace("+00:00", "Z")
    post["tweet_id"] = tweet_id
    save_queue(data, Path(args.queue))
    print(f"Posted {post.get('id')} as tweet {tweet_id}")
    return 0


def cmd_dry_run(args: argparse.Namespace) -> int:
    data = load_queue(Path(args.queue))
    post = next_ready_post(data)
    if not post:
        print("No ready posts in social/queue.json. Mark one as ready: true first.")
        return 0
    problems = validate_text(post.get("text", ""))
    print(f"Next ready post: {post.get('id')} ({text_length(post.get('text', ''))}/280)")
    print(post.get("text", ""))
    if problems:
        print("Invalid: " + "; ".join(problems), file=sys.stderr)
        return 2
    print("\nDry run only. Nothing was posted.")
    return 0


def cmd_list(args: argparse.Namespace) -> int:
    data = load_queue(Path(args.queue))
    for i, post in enumerate(data.get("posts", []), 1):
        state = "posted" if post.get("posted") else "ready" if post.get("ready") else "draft"
        print(f"{i:>2}. [{state}] {post.get('id')}  {post.get('text', '')[:80]}")
    return 0


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--queue", default=str(QUEUE), help="path to queue.json")
    p.add_argument("--dry-run", action="store_true", help="show next ready post without posting")
    p.add_argument("--post", action="store_true", help="post the next ready entry")
    p.add_argument("--list", action="store_true", help="list queue entries")
    p.add_argument("--token-file", default="", help="local OAuth token JSON path")
    p.add_argument("--client-id", default="")
    p.add_argument("--client-secret", default="")
    p.add_argument("--access-token", default="")
    p.add_argument("--refresh-token", default="")
    return p


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    if args.list:
        return cmd_list(args)
    if args.post:
        return cmd_post(args)
    return cmd_dry_run(args)


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except Exception as exc:  # noqa: BLE001
        print(f"error: {exc}", file=sys.stderr)
        raise SystemExit(1)
