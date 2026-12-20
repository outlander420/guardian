"""Offline unit tests for the build-time Muse client (no real network)."""

from __future__ import annotations

import contextlib
import io
import json
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import muse


@contextlib.contextmanager
def _quiet_output():
    with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(io.StringIO()):
        yield


class _StubHandler(BaseHTTPRequestHandler):
    requests: list[dict] = []
    response: dict = {}
    responses_by_path: dict[str, dict] = {}
    fail_times: int = 0

    def log_message(self, *args):  # keep test output quiet
        return

    def _handle(self):
        length = int(self.headers.get("Content-Length") or 0)
        body = self.rfile.read(length).decode("utf-8") if length else ""
        type(self).requests.append(
            {
                "method": self.command,
                "path": self.path,
                "headers": dict(self.headers),
                "body": json.loads(body) if body else None,
            }
        )
        if type(self).fail_times > 0:
            type(self).fail_times -= 1
            payload = json.dumps({"error": "transient"}).encode("utf-8")
            self.send_response(500)
        else:
            payload = json.dumps(
                type(self).responses_by_path.get(self.path, type(self).response)
            ).encode("utf-8")
            self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    do_GET = _handle
    do_POST = _handle


class MuseClientTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.server = ThreadingHTTPServer(("127.0.0.1", 0), _StubHandler)
        cls.thread = threading.Thread(target=cls.server.serve_forever, daemon=True)
        cls.thread.start()
        host, port = cls.server.server_address
        cls.base_url = f"http://{host}:{port}/v1"

    @classmethod
    def tearDownClass(cls):
        cls.server.shutdown()
        cls.server.server_close()

    def setUp(self):
        _StubHandler.requests = []
        _StubHandler.responses_by_path = {}
        _StubHandler.fail_times = 0

    def test_list_models(self):
        _StubHandler.response = {"object": "list", "data": [{"id": "muse-glimmer-1.5-30b-uncensored"}]}
        client = muse.MuseClient(base_url=self.base_url)
        models = client.list_models()
        self.assertEqual(models["data"][0]["id"], "muse-glimmer-1.5-30b-uncensored")
        req = _StubHandler.requests[0]
        self.assertEqual(req["method"], "GET")
        self.assertEqual(req["path"], "/v1/models")

    def test_chat_payload_and_reasoning_extraction(self):
        _StubHandler.response = {
            "model": "muse-glimmer-1.5-30b-uncensored",
            "choices": [
                {
                    "finish_reason": "stop",
                    "message": {"role": "assistant", "content": "MUSE_OK", "reasoning_content": "thinking"},
                }
            ],
            "usage": {"prompt_tokens": 5, "completion_tokens": 2, "total_tokens": 7},
        }
        client = muse.MuseClient(base_url=self.base_url, api_key="secret")
        result = client.chat("hi", system="be brief", reasoning_effort="medium", max_tokens=64)
        self.assertEqual(result.content, "MUSE_OK")
        self.assertEqual(result.reasoning, "thinking")
        self.assertEqual(result.finish_reason, "stop")
        self.assertEqual(result.usage["total_tokens"], 7)
        req = _StubHandler.requests[0]
        self.assertEqual(req["path"], "/v1/chat/completions")
        self.assertEqual(req["headers"].get("Authorization"), "Bearer secret")
        body = req["body"]
        self.assertEqual(body["model"], muse.DEFAULT_MODEL)
        self.assertEqual(body["reasoning_effort"], "medium")
        self.assertEqual(body["max_tokens"], 64)
        self.assertEqual(body["messages"][0], {"role": "system", "content": "be brief"})
        self.assertEqual(body["messages"][1], {"role": "user", "content": "hi"})

    def test_empty_content_with_reasoning_only(self):
        _StubHandler.response = {
            "model": "muse-glimmer-1.5-30b-uncensored",
            "choices": [{"finish_reason": "length", "message": {"role": "assistant", "content": None, "reasoning_content": "thinking..."}}],
        }
        client = muse.MuseClient(base_url=self.base_url)
        result = client.chat("hi", max_tokens=4)
        self.assertEqual(result.content, "")
        self.assertEqual(result.reasoning, "thinking...")
        self.assertEqual(result.finish_reason, "length")

    def test_retries_until_success(self):
        _StubHandler.response = {"object": "list", "data": []}
        _StubHandler.fail_times = 1
        original = muse.time.sleep
        muse.time.sleep = lambda _: None
        try:
            client = muse.MuseClient(base_url=self.base_url, retries=1)
            self.assertEqual(client.list_models(), {"object": "list", "data": []})
        finally:
            muse.time.sleep = original
        self.assertEqual(len(_StubHandler.requests), 2)

    def test_retries_exhausted_raises(self):
        _StubHandler.fail_times = 5
        original = muse.time.sleep
        muse.time.sleep = lambda _: None
        try:
            client = muse.MuseClient(base_url=self.base_url, retries=1)
            with self.assertRaises(muse.MuseError):
                client.list_models()
        finally:
            muse.time.sleep = original
        self.assertEqual(len(_StubHandler.requests), 2)

    def test_cli_check_calls_both_endpoints(self):
        _StubHandler.responses_by_path = {
            "/v1/models": {"object": "list", "data": [{"id": muse.DEFAULT_MODEL}]},
            "/v1/chat/completions": {
                "model": muse.DEFAULT_MODEL,
                "choices": [{"finish_reason": "stop", "message": {"role": "assistant", "content": "MUSE_OK"}}],
            },
        }
        with _quiet_output():
            code = muse.main(["--check", "--base-url", self.base_url])
        self.assertEqual(code, 0)
        self.assertEqual([r["path"] for r in _StubHandler.requests], ["/v1/models", "/v1/chat/completions"])

    def test_cli_check_fails_on_empty_reply(self):
        _StubHandler.responses_by_path = {
            "/v1/models": {"object": "list", "data": [{"id": muse.DEFAULT_MODEL}]},
            "/v1/chat/completions": {
                "model": muse.DEFAULT_MODEL,
                "choices": [{"finish_reason": "stop", "message": {"role": "assistant", "content": "", "reasoning_content": ""}}],
            },
        }
        with _quiet_output():
            code = muse.main(["--check", "--base-url", self.base_url])
        self.assertEqual(code, 1)
        self.assertEqual([r["path"] for r in _StubHandler.requests], ["/v1/models", "/v1/chat/completions"])


if __name__ == "__main__":
    unittest.main()
