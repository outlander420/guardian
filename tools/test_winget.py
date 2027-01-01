import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import gen_winget as gw


def fake_hashes(ver="0.2.1"):
    return {
        f"Guardian-Setup-{ver}-windows-amd64.exe": "a" * 64,
        f"Guardian-Setup-{ver}-windows-arm64.exe": "b" * 64,
    }


class WinGetGeneratorTests(unittest.TestCase):
    def test_four_files_and_required_content(self):
        docs = gw.build_manifests("0.2.1", fake_hashes())
        self.assertEqual(len(docs), 4)
        for name in [
            f"{gw.PACKAGE_ID}.yaml",
            f"{gw.PACKAGE_ID}.installer.yaml",
            f"{gw.PACKAGE_ID}.locale.en-US.yaml",
            f"{gw.PACKAGE_ID}.version.yaml",
        ]:
            self.assertIn(name, docs)
        for text in docs.values():
            self.assertIn('PackageIdentifier: "Outlander420.Guardian"\n', text)
            self.assertIn('PackageVersion: "0.2.1"\n', text)
            self.assertIn('ManifestVersion: "1.10.0"\n', text)

        inst = docs[f"{gw.PACKAGE_ID}.installer.yaml"]
        self.assertIn('InstallerType: "nullsoft"', inst)
        self.assertIn('Scope: "user"', inst)
        self.assertIn('Silent: "/S"', inst)
        self.assertIn('PackageIdentifier: "Microsoft.EdgeWebView2Runtime"', inst)
        self.assertIn('Architecture: "x64"', inst)
        self.assertIn('Architecture: "arm64"', inst)
        self.assertIn(f'InstallerSha256: "{"A"*64}"', inst)
        self.assertIn(f'InstallerSha256: "{"B"*64}"', inst)
        self.assertIn("windows-amd64.exe", inst)
        self.assertIn("windows-arm64.exe", inst)

        locale = docs[f"{gw.PACKAGE_ID}.locale.en-US.yaml"]
        self.assertIn('Publisher: "Guardian contributors"', locale)
        self.assertIn('Publisher: "Guardian contributors"', inst)  # AppsAndFeaturesEntries match
        self.assertIn('IconFileType: "png"', locale)
        self.assertNotIn("IconType", locale)

    def test_missing_or_bad_hashes_rejected(self):
        with self.assertRaises(SystemExit):
            gw.build_manifests("0.2.1", {"Guardian-Setup-0.2.1-windows-amd64.exe": "a" * 64})
        with self.assertRaises(SystemExit):
            gw.build_manifests("bad version; rm -rf", fake_hashes())

    def test_cli_reads_sha256sums_and_writes_nested_winget_path(self):
        with tempfile.TemporaryDirectory() as td:
            sums = Path(td) / "SHA256SUMS"
            sums.write_text(
                f"{'c'*64}  Guardian-Setup-0.2.1-windows-amd64.exe\n"
                f"{'d'*64}  Guardian-Setup-0.2.1-windows-arm64.exe\n",
                encoding="utf-8",
            )
            out = Path(td) / "out"
            rc = gw.main(["--version", "v0.2.1", "--sha256-file", str(sums), "--out", str(out)])
            self.assertEqual(rc, 0)
            dest = out / "manifests" / "o" / "Outlander420" / "Guardian" / "0.2.1"
            self.assertEqual(len(list(dest.glob("*.yaml"))), 4)

    def test_yaml_emitter_nested_dicts_in_list_items(self):
        text = gw.to_yaml({"list": [{"a": {"k": "1"}, "b": {"c": "2"}}]})
        self.assertEqual(text.splitlines(), ["list:", "  - a:", '      k: "1"', "    b:", '      c: "2"'])

    def test_repo_release_and_site_alias_consistency(self):
        repo = Path(__file__).resolve().parent.parent
        rel = (repo / ".github" / "workflows" / "release.yml").read_text(encoding="utf-8")
        dl = (repo / "site" / "download.js").read_text(encoding="utf-8")
        for alias in ["Guardian-Windows-amd64.exe", "Guardian-Windows-arm64.exe", "Guardian-macOS-arm64.dmg", "Guardian-macOS-amd64.dmg"]:
            self.assertIn(alias, rel, f"{alias} missing from release.yml")
            self.assertIn(alias, dl, f"{alias} missing from download.js")


if __name__ == "__main__":
    unittest.main()
