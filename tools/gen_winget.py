#!/usr/bin/env python3
"""Generate WinGet (microsoft/winget-pkgs) manifest YAML files for Guardian.

Python 3 stdlib only. Offline unless --fetch is explicitly passed.
Input hashes come from SHA256SUMS (--sha256-file), a GitHub release API JSON
file (--release-json), or GitHub API for the tag (--fetch).
"""
from __future__ import annotations

import argparse
import json
import re
import sys
import urllib.request
from pathlib import Path
from typing import Any

PUBLISHER_KEY = "Outlander420"
PUBLISHER = "Guardian contributors"  # must match NSIS "Publisher" registry value
PACKAGE_NAME = "Guardian"
PACKAGE_ID = "Outlander420.Guardian"
WEBVIEW2_PACKAGE_ID = "Microsoft.EdgeWebView2Runtime"
HOMEPAGE = "https://outlander420.github.io/guardian/"
REPO_URL = "https://github.com/outlander420/guardian"
MANIFEST_VERSION = "1.28.0"
SCHEMA_BASE = "https://aka.ms/winget-manifest"

VERSION_RE = re.compile(r"^[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$")
HASH_RE = re.compile(r"^[0-9a-f]{64}$")


def _scalar(v: Any) -> str:
    if isinstance(v, bool):
        return "true" if v else "false"
    if isinstance(v, str):
        # JSON strings are valid YAML 1.2 double-quoted strings.
        return json.dumps(v, ensure_ascii=False)
    return str(v)


def to_yaml(value: Any, indent: int = 0) -> str:
    pad = " " * indent
    lines: list[str] = []
    if isinstance(value, dict):
        for k, v in value.items():
            if isinstance(v, (dict, list)) and len(v) > 0:
                lines.append(f"{pad}{k}:")
                lines.append(to_yaml(v, indent + 2))
            elif isinstance(v, (dict, list)):
                lines.append(f"{pad}{k}: {'{}' if isinstance(v, dict) else '[]'}")
            else:
                lines.append(f"{pad}{k}: {_scalar(v)}")
    elif isinstance(value, list):
        for item in value:
            if isinstance(item, dict) and item:
                first = True
                for k, v in item.items():
                    prefix = "- " if first else "  "
                    if isinstance(v, (dict, list)) and len(v) > 0:
                        lines.append(f"{pad}{prefix}{k}:")
                        # Key column is indent + 2 for both "- k" and "  k" rows;
                        # nested block content belongs two spaces past that.
                        sub_indent = indent + 4
                        lines.append(to_yaml(v, sub_indent))
                    elif isinstance(v, (dict, list)):
                        lines.append(f"{pad}{prefix}{k}: {'{}' if isinstance(v, dict) else '[]'}")
                    else:
                        lines.append(f"{pad}{prefix}{k}: {_scalar(v)}")
                    first = False
            else:
                lines.append(f"{pad}- {_scalar(item)}")
    return "\n".join(lines)


def yaml_file(doc: dict[str, Any], kind: str) -> str:
    schema_url = f"{SCHEMA_BASE}.{kind}.{MANIFEST_VERSION}.schema.json"
    return f"# yaml-language-server: $schema={schema_url}\n" + to_yaml(doc) + "\n"


def parse_sha256_file(path: Path) -> dict[str, str]:
    out: dict[str, str] = {}
    for raw in path.read_text(encoding="utf-8").splitlines():
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        parts = line.split(None, 1)
        if len(parts) != 2 or not HASH_RE.match(parts[0].lower()):
            raise SystemExit(f"Invalid SHA256SUMS line: {line!r}")
        out[parts[1].lstrip("*")] = parts[0].lower()
    return out


def parse_release_json(data: dict[str, Any]) -> dict[str, str]:
    out: dict[str, str] = {}
    for a in data.get("assets", []):
        name = a.get("name", "")
        digest = a.get("digest", "") or ""
        if digest.startswith("sha256:"):
            digest = digest[len("sha256:"):]
        if name and HASH_RE.match(digest.lower()):
            out[name] = digest.lower()
    return out


def fetch_release_json(tag: str) -> dict[str, Any]:
    url = f"https://api.github.com/repos/outlander420/guardian/releases/tags/{tag}"
    req = urllib.request.Request(url, headers={"User-Agent": "guardian-winget-generator", "Accept": "application/vnd.github+json"})
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.loads(r.read().decode("utf-8"))


def build_manifests(version: str, hashes: dict[str, str]) -> dict[str, str]:
    if not VERSION_RE.match(version):
        raise SystemExit(f"Invalid version {version!r}")
    amd_name = f"Guardian-Setup-{version}-windows-amd64.exe"
    arm_name = f"Guardian-Setup-{version}-windows-arm64.exe"
    if amd_name not in hashes or arm_name not in hashes:
        raise SystemExit(f"SHA256 for both {amd_name} and {arm_name} are required")
    for name in (amd_name, arm_name):
        if not HASH_RE.match(hashes[name].lower()):
            raise SystemExit(f"Invalid sha256 for {name}")

    version_doc = {
        "PackageIdentifier": PACKAGE_ID,
        "PackageVersion": version,
        "DefaultLocale": "en-US",
        "ManifestType": "version",
        "ManifestVersion": MANIFEST_VERSION,
    }

    installer_doc = {
        "PackageIdentifier": PACKAGE_ID,
        "PackageVersion": version,
        "InstallerType": "nullsoft",
        "Scope": "user",
        "Platform": ["Windows.Desktop"],
        "MinimumOSVersion": "10.0.0.0",
        "InstallModes": ["interactive", "silent", "silentWithProgress"],
        "InstallerSwitches": {
            "Silent": "/S",
            "SilentWithProgress": "/S",
        },
        "UpgradeBehavior": "install",
        "Dependencies": {
            "PackageDependencies": [
                {"PackageIdentifier": WEBVIEW2_PACKAGE_ID},
            ],
        },
        "AppsAndFeaturesEntries": [
            {
                "DisplayName": "Guardian",
                "Publisher": PUBLISHER,
                "DisplayVersion": version,
            }
        ],
        "Installers": [
            {
                "Architecture": "x64",
                "InstallerUrl": f"https://github.com/outlander420/guardian/releases/download/v{version}/{amd_name}",
                "InstallerSha256": hashes[amd_name].upper(),
            },
            {
                "Architecture": "arm64",
                "InstallerUrl": f"https://github.com/outlander420/guardian/releases/download/v{version}/{arm_name}",
                "InstallerSha256": hashes[arm_name].upper(),
            },
        ],
        "ManifestType": "installer",
        "ManifestVersion": MANIFEST_VERSION,
    }

    locale_doc = {
        "PackageIdentifier": PACKAGE_ID,
        "PackageVersion": version,
        "PackageLocale": "en-US",
        "Publisher": PUBLISHER,
        "PublisherSupportUrl": f"{REPO_URL}/issues",
        "PackageName": PACKAGE_NAME,
        "PackageUrl": HOMEPAGE,
        "License": "AGPL-3.0",
        "LicenseUrl": f"{REPO_URL}/blob/master/LICENSE",
        "ShortDescription": "Checks what your home Wi-Fi and router expose to the internet and closes UPnP openings.",
        "Description": "Guardian checks devices and services on your home network, reads UPnP port forwards on your router, and asks a requester-IP-only outside probe whether those ports answer from the internet. It closes risky UPnP mappings with one click, verifies from outside, offers Undo, and can keep watching on a schedule.",
        "Moniker": "guardian",
        "Tags": [
            "homelab",
            "network-security",
            "network-scanner",
            "ollama",
            "port-scanner",
            "privacy",
            "security",
            "selfhosted",
            "upnp",
        ],
        "ReleaseNotesUrl": f"{REPO_URL}/blob/master/docs/RELEASE-NOTES.md",
        "Icons": [
            {
                "IconUrl": f"https://raw.githubusercontent.com/outlander420/guardian/v{version}/internal/desktop/assets/icon-256.png",
                "IconFileType": "png",
                "IconResolution": "256x256",
            }
        ],
        "ManifestType": "defaultLocale",
        "ManifestVersion": MANIFEST_VERSION,
    }

    return {
        f"{PACKAGE_ID}.version.yaml": yaml_file(version_doc, "version"),
        f"{PACKAGE_ID}.installer.yaml": yaml_file(installer_doc, "installer"),
        f"{PACKAGE_ID}.locale.en-US.yaml": yaml_file(locale_doc, "defaultLocale"),
        f"{PACKAGE_ID}.yaml": yaml_file(version_doc, "version"),
    }


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--version", required=True, help="Release version, e.g. 0.2.1 or v0.2.1")
    src = ap.add_mutually_exclusive_group(required=True)
    src.add_argument("--sha256-file", type=Path, help="Path to SHA256SUMS from the release")
    src.add_argument("--release-json", type=Path, help="GitHub release API JSON with asset digests")
    src.add_argument("--fetch", action="store_true", help="Fetch release API JSON from GitHub over network")
    ap.add_argument("--out", type=Path, required=True, help="Output directory (manifests/... created inside it)")
    args = ap.parse_args(argv)

    version = args.version.lstrip("v")
    if args.sha256_file:
        hashes = parse_sha256_file(args.sha256_file)
    elif args.release_json:
        hashes = parse_release_json(json.loads(args.release_json.read_text(encoding="utf-8")))
    else:
        hashes = parse_release_json(fetch_release_json("v" + version))

    docs = build_manifests(version, hashes)
    dest = args.out / "manifests" / PUBLISHER_KEY[0].lower() / PUBLISHER_KEY / PACKAGE_NAME / version
    dest.mkdir(parents=True, exist_ok=True)
    for name, text in sorted(docs.items()):
        (dest / name).write_text(text, encoding="utf-8")
        print(dest / name)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
