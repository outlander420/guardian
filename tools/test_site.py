import unittest
from pathlib import Path

import sys
sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_site


class SiteCheckTests(unittest.TestCase):
    def test_site_passes_validation(self):
        self.assertEqual(check_site.main(), 0)

    def test_local_target_rejects_external_urls(self):
        base = Path(check_site.SITE_DIR) / "index.html"
        self.assertIsNone(check_site.local_target(base, "https://example.com/x.css"))
        self.assertEqual(check_site.local_target(base, "style.css"), (Path(check_site.SITE_DIR) / "style.css").resolve())


if __name__ == "__main__":
    unittest.main()
