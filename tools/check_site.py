#!/usr/bin/env python3
"""Offline sanity checks for the static landing site (stdlib only).

Checks HTML parses, IDs are unique, local page anchors resolve, relative
files exist, and no leftover placeholder captions reappear.
"""
from __future__ import annotations

import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urlsplit

SITE_DIR = Path(__file__).resolve().parent.parent / "site"

FORBIDDEN_STRINGS = (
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

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        data = dict(attrs)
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
