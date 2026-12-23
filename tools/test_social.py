"""Offline tests for social/post.py (stdlib only)."""

from __future__ import annotations

import importlib.util
import json
import pathlib
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent
spec = importlib.util.spec_from_file_location("social_post", ROOT / "social" / "post.py")
post = importlib.util.module_from_spec(spec)
assert spec.loader is not None
spec.loader.exec_module(post)


class SocialPostTests(unittest.TestCase):
    def test_text_length_counts_utf16_units(self):
        self.assertEqual(post.text_length("hello"), 5)
        self.assertEqual(post.text_length("😀"), 2)

    def test_validate_text(self):
        self.assertEqual(post.validate_text("ok"), [])
        self.assertIn("text is empty", post.validate_text("   "))
        self.assertTrue(any("max 280" in p for p in post.validate_text("a" * 281)))

    def test_next_ready_post_skips_drafts_and_posted(self):
        data = {
            "posts": [
                {"id": "a", "ready": False, "posted": False},
                {"id": "b", "ready": True, "posted": True},
                {"id": "c", "ready": True, "posted": False},
            ]
        }
        self.assertEqual(post.next_ready_post(data)["id"], "c")
        self.assertIsNone(post.next_ready_post({"posts": []}))

    def test_queue_round_trip(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "queue.json"
            data = {"posts": [{"id": "x", "text": "hi", "ready": True, "posted": False}]}
            post.save_queue(data, path)
            self.assertEqual(post.load_queue(path), data)
            self.assertFalse(pathlib.Path(tmp, "queue.json").read_text().endswith("\n\n"))

    def test_refresh_token_persisted_only_to_requested_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            target = pathlib.Path(tmp) / "new_token"
            old = post.os.environ.get("X_NEW_REFRESH_TOKEN_FILE")
            post.os.environ["X_NEW_REFRESH_TOKEN_FILE"] = str(target)
            try:
                args = type("Args", (), {"token_file": ""})()
                post.persist_rotated_token({"refresh_token": "secret"}, args)
            finally:
                if old is None:
                    post.os.environ.pop("X_NEW_REFRESH_TOKEN_FILE", None)
                else:
                    post.os.environ["X_NEW_REFRESH_TOKEN_FILE"] = old
            self.assertEqual(target.read_text(), "secret")
            self.assertEqual(target.stat().st_mode & 0o777, 0o600)


if __name__ == "__main__":
    unittest.main()
