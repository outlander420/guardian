import json
import struct
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import build_latest_json as blj
import check_site


class SiteCheckTests(unittest.TestCase):
    def test_site_passes_validation(self):
        self.assertEqual(check_site.main(), 0)

    def test_local_target_rejects_external_urls(self):
        base = Path(check_site.SITE_DIR) / "index.html"
        self.assertIsNone(check_site.local_target(base, "https://example.com/x.css"))
        self.assertEqual(check_site.local_target(base, "style.css"), (Path(check_site.SITE_DIR) / "style.css").resolve())

    def test_all_five_og_banners_are_exact_social_size(self):
        for name in check_site.BANNER_PNGS:
            raw = (Path(check_site.SITE_DIR) / "assets" / name).read_bytes()
            self.assertEqual(raw[:8], b"\x89PNG\r\n\x1a\n", name)
            self.assertEqual(struct.unpack(">II", raw[16:24]), (1200, 630), name)


class LatestJsonTests(unittest.TestCase):
    def test_build_latest_json_prefers_aliases_and_rejects_external_urls(self):
        release = {
            "tag_name": "v9.9.9",
            "html_url": "https://github.com/outlander420/guardian/releases/tag/v9.9.9",
            "assets": [
                {
                    "name": "Guardian-Windows-amd64.exe",
                    "browser_download_url": "https://github.com/outlander420/guardian/releases/download/v9.9.9/Guardian-Windows-amd64.exe",
                },
                {
                    "name": "Guardian-Setup-9.9.9-windows-amd64.exe",
                    "browser_download_url": "https://evil.example/win.exe",
                },
                {
                    "name": "Guardian-9.9.9-macos-arm64.dmg",
                    "browser_download_url": "https://github.com/outlander420/guardian/releases/download/v9.9.9/Guardian-9.9.9-macos-arm64.dmg",
                },
            ],
        }
        out = blj.build(release)
        self.assertEqual(out["tag"], "v9.9.9")
        self.assertTrue(out["downloads"]["windows-amd64"].endswith("Guardian-Windows-amd64.exe"))
        self.assertTrue(out["downloads"]["macos-arm64"].endswith("Guardian-9.9.9-macos-arm64.dmg"))
        self.assertNotIn("https://evil.example", json.dumps(out))

    def test_handles_gh_release_view_format_and_missing_urls_without_crash(self):
        release = {
            "tagName": "v1.2.3",
            "url": "https://github.com/outlander420/guardian/releases/tag/v1.2.3",
            "assets": [
                {"name": "Guardian-Setup-1.2.3-windows-amd64.exe", "url": None},
                {"name": "Guardian-Setup-1.2.3-windows-arm64.exe"},
                {"name": "Guardian-Windows-amd64.exe", "url": "https://github.com/outlander420/guardian/releases/download/v1.2.3/Guardian-Windows-amd64.exe"},
                None,
            ],
        }
        out = blj.build(release)
        self.assertEqual(out["tag"], "v1.2.3")
        self.assertEqual(out["downloads"]["windows-amd64"], "https://github.com/outlander420/guardian/releases/download/v1.2.3/Guardian-Windows-amd64.exe")
        # Non-download API URLs or missing URLs are skipped cleanly.
        release["assets"][0]["url"] = "https://api.github.com/repos/outlander420/guardian/releases/assets/123"
        out2 = blj.build(release)
        self.assertIn("windows-amd64", out2["downloads"])

    def test_committed_latest_json_is_valid_and_matches_pages_workflow(self):
        site_dir = Path(__file__).resolve().parent.parent / "site"
        d = json.loads((site_dir / "latest.json").read_text(encoding="utf-8"))
        self.assertTrue(d["tag"].startswith("v"))
        self.assertIn("windows-amd64", d["downloads"])
        wf = (site_dir.parent / ".github" / "workflows" / "pages.yml").read_text(encoding="utf-8")
        self.assertIn("build_latest_json.py", wf)
        self.assertIn("release:", wf)


if __name__ == "__main__":
    unittest.main()
