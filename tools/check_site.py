#!/usr/bin/env python3
"""Offline sanity checks for the static landing site (stdlib only).

Checks HTML parses, IDs are unique, local page anchors resolve, relative
files exist, and no leftover placeholder captions reappear.
"""
from __future__ import annotations

import json
import struct
import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urlsplit

SITE_DIR = Path(__file__).resolve().parent.parent / "site"

SITE_BASE = "https://outlander420.github.io/guardian/"
EXPECTED_OG_IMAGES = {
    "index.html": SITE_BASE + "assets/og-image.png",
    "guides/ollama-exposed.html": SITE_BASE + "assets/og-ollama.png",
    "guides/upnp-router-ports.html": SITE_BASE + "assets/og-upnp.png",
    "guides/ip-camera-rtsp-exposed.html": SITE_BASE + "assets/og-camera.png",
    "guides/check-open-ports-home-wifi.html": SITE_BASE + "assets/og-open-ports.png",
}
BANNER_PNGS = ["og-image.png", "og-ollama.png", "og-upnp.png", "og-camera.png", "og-open-ports.png"]
FORBIDDEN_OG_HOST = "opengraph.githubassets.com"

FORBIDDEN_STRINGS = (
    "Nothing can be seen from the internet",
    "Animation stops",
    "Static preview",
    "illustration, not a screenshot",
    "{{TOKEN}}",
)


class PageParser(HTMLParser):
    def __init__(self, path: Path) -> None:
        super().__init__(convert_charrefs=True)
        self.path = path
        self.ids: set[str] = set()
        self.duplicates: list[str] = []
        self.links: list[str] = []
        self.hrefs: list[str] = []
        self.anchor_targets: list[str] = []
        self.ids_in_doc: list[str] = []
        self.meta: dict[str, str] = {}

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        data = dict(attrs)
        if tag == "meta":
            key = data.get("property") or data.get("name")
            if key and data.get("content") is not None:
                self.meta[key or ""] = data["content"] or ""
        elem_id = data.get("id")
        if elem_id:
            if elem_id in self.ids:
                self.duplicates.append(elem_id)
            self.ids.add(elem_id)
            self.ids_in_doc.append(elem_id)
        if tag == "a" and data.get("href"):
            href = data["href"] or ""
            self.links.append(href)
            self.hrefs.append(href)
        for attr in ("src", "href"):
            val = data.get(attr)
            if val and not val.startswith("#") and tag not in ("a",) or (tag == "link" and val):
                if val:
                    self.anchor_targets.append(val)


def local_target(from_file: Path, ref: str) -> Path | None:
    parts = urlsplit(ref)
    if parts.scheme or parts.netloc or not parts.path:
        return None
    raw = unquote(parts.path)
    if raw.startswith("/"):
        return (SITE_DIR / raw.lstrip("/")).resolve()
    return (from_file.parent / raw).resolve()


def main() -> int:
    errors: list[str] = []
    html_files = sorted(SITE_DIR.rglob("*.html"))
    if not html_files:
        errors.append(f"no HTML files found in {SITE_DIR}")
    cache: dict[Path, PageParser] = {}

    def parser_for(path: Path) -> PageParser:
        if path not in cache:
            parser = PageParser(path)
            parser.feed(path.read_text(encoding="utf-8"))
            parser.close()
            cache[path] = parser
        return cache[path]

    for path in html_files:
        rel = path.relative_to(SITE_DIR)
        parser = parser_for(path)
        text = path.read_text(encoding="utf-8")
        for dup in parser.duplicates:
            errors.append(f"{rel}: duplicate id #{dup}")
        for bad in FORBIDDEN_STRINGS:
            if bad in text:
                errors.append(f"{rel}: contains forbidden string {bad!r}")
        if FORBIDDEN_OG_HOST in text:
            errors.append(f"{rel}: still references GitHub repo card ({FORBIDDEN_OG_HOST})")
        expected_og = EXPECTED_OG_IMAGES.get(str(rel), EXPECTED_OG_IMAGES["index.html"])
        if parser.meta.get("og:image") != expected_og:
            errors.append(f"{rel}: og:image is {parser.meta.get('og:image')!r}, expected {expected_og!r}")
        if parser.meta.get("twitter:card") != "summary_large_image" or parser.meta.get("twitter:image") != expected_og:
            errors.append(f"{rel}: twitter large-image card tags missing or mismatched")
        for href in parser.hrefs:
            parts = urlsplit(href)
            if parts.scheme or parts.netloc or href.startswith(("mailto:", "tel:", "data:")):
                continue
            if href.startswith("#"):
                target_file = path
            else:
                resolved = local_target(path, href)
                if resolved is None:
                    continue
                target_file = resolved
                if target_file.is_dir():
                    target_file = target_file / "index.html"
                if not target_file.is_file():
                    errors.append(f"{rel}: link {href!r} target missing ({target_file})")
                    continue
            if parts.fragment:
                target_parser = parser_for(target_file)
                if unquote(parts.fragment) not in target_parser.ids:
                    errors.append(f"{rel}: anchor {href!r} has no matching id in {target_file.name}")
        for ref in parser.anchor_targets:
            if ref.startswith(("data:", "mailto:")):
                continue
            resolved = local_target(path, ref)
            if resolved is not None and not resolved.exists():
                errors.append(f"{rel}: asset {ref!r} missing ({resolved})")

    for name in BANNER_PNGS:
        og_png = SITE_DIR / "assets" / name
        if not og_png.is_file():
            errors.append(f"missing site/assets/{name}")
            continue
        raw = og_png.read_bytes()
        if len(raw) < 24 or raw[:8] != b"\x89PNG\r\n\x1a\n":
            errors.append(f"site/assets/{name} is not a PNG file")
        else:
            w, h = struct.unpack(">II", raw[16:24])
            if (w, h) != (1200, 630):
                errors.append(f"{name} dimensions {w}x{h}, expected 1200x630")

    manifest_path = SITE_DIR / "manifest.webmanifest"
    if not manifest_path.is_file():
        errors.append("missing site/manifest.webmanifest")
    else:
        try:
            mdata = json.loads(manifest_path.read_text(encoding="utf-8"))
            for icon in mdata.get("icons", []):
                src = icon.get("src", "")
                if not (SITE_DIR / src).is_file():
                    errors.append(f"manifest icon missing: {src}")
        except ValueError as exc:
            errors.append(f"manifest.webmanifest invalid JSON: {exc}")

    latest_json = SITE_DIR / "latest.json"
    if not latest_json.is_file():
        errors.append("missing site/latest.json")
    else:
        try:
            ldata = json.loads(latest_json.read_text(encoding="utf-8"))
            for k, u in ldata.get("downloads", {}).items():
                if not u.startswith("https://github.com/outlander420/guardian/releases/download/"):
                    errors.append(f"latest.json download {k} has unexpected URL {u!r}")
        except ValueError as exc:
            errors.append(f"latest.json invalid JSON: {exc}")

    sitemap = SITE_DIR / "sitemap.xml"
    robots = SITE_DIR / "robots.txt"
    for required in (sitemap, robots, SITE_DIR / "check.js", SITE_DIR / "style.css"):
        if not required.is_file():
            errors.append(f"missing required site file: {required.name}")

    if errors:
        for err in errors:
            print(f"site check: {err}", file=sys.stderr)
        return 1
    print(f"site check OK ({len(html_files)} HTML files verified)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
