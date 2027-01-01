#!/usr/bin/env python3
"""Build site/latest.json (static release feed for instant same-origin downloads).

Python 3 stdlib only. Reads GitHub release JSON (`gh release view --json tagName,url,assets`
or release API JSON with tag_name/browser_download_url/assets).
"""
from __future__ import annotations

import argparse
import json
from pathlib import Path
from typing import Any

URL_PREFIX = "https://github.com/outlander420/guardian/releases/download/"

KEYS = (
    "windows-amd64", "windows-arm64",
    "macos-arm64", "macos-amd64",
    "linux-deb-amd64", "linux-deb-arm64",
    "linux-rpm-amd64", "linux-rpm-arm64",
)


def asset_names_for(version: str, key: str) -> list[str]:
    mapping = {
        "windows-amd64": [f"Guardian-Setup-{version}-windows-amd64.exe"],
        "windows-arm64": [f"Guardian-Setup-{version}-windows-arm64.exe"],
        "macos-arm64": [f"Guardian-{version}-macos-arm64.dmg"],
        "macos-amd64": [f"Guardian-{version}-macos-amd64.dmg"],
        "linux-deb-amd64": [f"Guardian-{version}-linux-amd64.deb"],
        "linux-deb-arm64": [f"Guardian-{version}-linux-arm64.deb"],
        "linux-rpm-amd64": [f"Guardian-{version}-linux-amd64.rpm"],
        "linux-rpm-arm64": [f"Guardian-{version}-linux-arm64.rpm"],
    }
    if key in mapping:
        versioned = mapping[key][0]
        alias = {
            "windows-amd64": "Guardian-Windows-amd64.exe",
            "windows-arm64": "Guardian-Windows-arm64.exe",
            "macos-arm64": "Guardian-macOS-arm64.dmg",
            "macos-amd64": "Guardian-macOS-amd64.dmg",
        }.get(key)
        return ([alias] if alias else []) + [versioned]
    return []


def safe_url(u: Any) -> str:
    return u if isinstance(u, str) and u.startswith(URL_PREFIX) else ""


def build(release: dict[str, Any]) -> dict[str, Any]:
    tag = release.get("tag_name") or release.get("tagName") or ""
    url = release.get("html_url") or release.get("url") or ""
    if not tag.startswith("v") or not url.startswith("https://github.com/outlander420/guardian/releases/tag/"):
        raise SystemExit(f"Unexpected release tag/url: {tag!r} / {url!r}")
    version = tag.lstrip("v")
    by_name: dict[str, str] = {}
    for a in release.get("assets", []):
        if not isinstance(a, dict):
            continue
        name = a.get("name", "")
        # REST API puts web URL in browser_download_url (url is API endpoint);
        # gh release view / simple mappings may only provide url. safe_url()
        # enforces the https download URL prefix and ignores non-strings/None.
        u = a.get("browser_download_url") or a.get("url")
        su = safe_url(u)
        if name and su:
            by_name[name] = su

    downloads: dict[str, str] = {}
    for k in KEYS:
        for name in asset_names_for(version, k):
            if name in by_name and by_name[name]:
                downloads[k] = by_name[name]
                break
    return {"tag": tag, "version": version, "url": url, "downloads": downloads}


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--release-json", type=Path, required=True, help="Release JSON file (API format with browser_download_url)")
    ap.add_argument("--out", type=Path, required=True)
    args = ap.parse_args()
    release = json.loads(args.release_json.read_text(encoding="utf-8"))
    data = build(release)
    args.out.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {args.out} ({data['tag']}, {len(data['downloads'])} download links)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
