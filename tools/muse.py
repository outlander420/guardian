#!/usr/bin/env python3
"""Minimal stdlib client for the build-time Muse endpoint.

Build-time only: this is developer tooling for producing the project. Nothing
in the shipped product may call it.

Environment:
  MUSE_BASE_URL  default http://192.168.224.245:8080/v1
  MUSE_MODEL     default muse-glimmer-1.5-30b-uncensored
  MUSE_API_KEY   optional bearer token
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.request
from dataclasses import dataclass, field
from typing import Any

DEFAULT_BASE_URL = "http://192.168.224.245:8080/v1"
DEFAULT_MODEL = "muse-glimmer-1.5-30b-uncensored"


class MuseError(RuntimeError):
    """Raised when the Muse endpoint cannot be reached or returns junk."""


@dataclass
class ChatResult:
    content: str
    reasoning: str
    finish_reason: str
    model: str
    usage: dict[str, Any] = field(default_factory=dict)
    raw: dict[str, Any] = field(default_factory=dict)


class MuseClient:
    def __init__(
        self,
        base_url: str | None = None,
        model: str | None = None,
        api_key: str | None = None,
        timeout: float = 180.0,
        retries: int = 2,
    ) -> None:
        self.base_url = (
            base_url or os.environ.get("MUSE_BASE_URL") or DEFAULT_BASE_URL
        ).rstrip("/")
        self.model = model or os.environ.get("MUSE_MODEL") or DEFAULT_MODEL
        self.api_key = api_key or os.environ.get("MUSE_API_KEY")
        self.timeout = timeout
        self.retries = retries

    def _request(self, method: str, path: str, payload: dict[str, Any] | None = None) -> dict[str, Any]:
        url = f"{self.base_url}{path}"
        data = json.dumps(payload).encode("utf-8") if payload is not None else None
        headers = {"Accept": "application/json"}
        if data is not None:
            headers["Content-Type"] = "application/json"
        if self.api_key:
            headers["Authorization"] = f"Bearer {self.api_key}"
        last_error: Exception | None = None
        for attempt in range(self.retries + 1):
            req = urllib.request.Request(url, data=data, headers=headers, method=method)
            try:
                with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                    body = resp.read().decode("utf-8")
                    parsed = json.loads(body)
                    if not isinstance(parsed, dict):
                        raise MuseError(f"unexpected response type from {url}")
                    return parsed
            except (urllib.error.URLError, TimeoutError, ConnectionError, json.JSONDecodeError, MuseError) as exc:
                if isinstance(exc, urllib.error.HTTPError):
                    exc.close()
                last_error = exc
                if attempt < self.retries:
                    time.sleep(0.5 * (attempt + 1))
        raise MuseError(f"{method} {url} failed after {self.retries + 1} attempts: {last_error}")

    def list_models(self) -> dict[str, Any]:
        return self._request("GET", "/models")

    def chat(
        self,
        prompt: str,
        system: str | None = None,
        reasoning_effort: str = "low",
        max_tokens: int = 2048,
        temperature: float = 0.2,
        extra: dict[str, Any] | None = None,
    ) -> ChatResult:
        messages: list[dict[str, str]] = []
        if system:
            messages.append({"role": "system", "content": system})
        messages.append({"role": "user", "content": prompt})
        payload: dict[str, Any] = {
            "model": self.model,
            "messages": messages,
            "max_tokens": max_tokens,
            "temperature": temperature,
            "reasoning_effort": reasoning_effort,
        }
        if extra:
            payload.update(extra)
        data = self._request("POST", "/chat/completions", payload)
        choices = data.get("choices") or [{}]
        choice = choices[0] if isinstance(choices[0], dict) else {}
        message = choice.get("message") or {}
        content = message.get("content") or ""
        reasoning = message.get("reasoning_content") or message.get("reasoning") or ""
        return ChatResult(
            content=content,
            reasoning=reasoning,
            finish_reason=str(choice.get("finish_reason") or ""),
            model=str(data.get("model") or self.model),
            usage=data.get("usage") or {},
            raw=data,
        )


def _cmd_check(client: MuseClient) -> int:
    models = client.list_models()
    ids = [m.get("id") for m in models.get("data", []) if isinstance(m, dict)]
    print(f"models: {ids}")
    if client.model not in ids:
        print(f"warning: configured model {client.model!r} not in model list", file=sys.stderr)
    result = client.chat(
        "Reply with exactly: MUSE_OK",
        reasoning_effort="low",
        max_tokens=256,
    )
    text = result.content.strip() or result.reasoning.strip()
    print(f"finish_reason: {result.finish_reason}")
    print(f"reply: {text[:200]!r}")
    if not text:
        print("error: empty response", file=sys.stderr)
        return 1
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Build-time Muse endpoint client")
    parser.add_argument("prompt", nargs="?", help="prompt text; omit with --check")
    parser.add_argument("--check", action="store_true", help="list models and run a tiny chat smoke test")
    parser.add_argument("--system", help="optional system prompt")
    parser.add_argument("--effort", default="low", choices=["xhigh", "high", "medium", "low", "none"])
    parser.add_argument("--max-tokens", type=int, default=2048)
    parser.add_argument("--temperature", type=float, default=0.2)
    parser.add_argument("--json", action="store_true", help="print the full JSON result")
    parser.add_argument("--base-url")
    parser.add_argument("--model")
    args = parser.parse_args(argv)

    client = MuseClient(base_url=args.base_url, model=args.model)

    try:
        if args.check:
            return _cmd_check(client)
        if not args.prompt:
            parser.error("prompt is required unless --check is given")
        result = client.chat(
            args.prompt,
            system=args.system,
            reasoning_effort=args.effort,
            max_tokens=args.max_tokens,
            temperature=args.temperature,
        )
    except MuseError as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2

    if args.json:
        print(json.dumps(result.raw, indent=2))
        return 0
    if result.content:
        print(result.content)
    if not result.content:
        print(
            f"warning: empty content (finish_reason={result.finish_reason}); "
            "raise --max-tokens or lower --effort",
            file=sys.stderr,
        )
        if result.reasoning:
            print(result.reasoning)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
