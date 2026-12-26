// Worker hardening tests (Node 18+, no Cloudflare runtime needed).
// Run with: node --test probe/worker_test.js
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");

const source = fs
  .readFileSync(path.join(__dirname, "worker.js"), "utf8")
  .replace(
    /import\s*\{\s*connect\s*\}\s*from\s*["']cloudflare:sockets["'];?/,
    'const connect = () => { throw new Error("connect disabled in test"); };'
  );
const workerModule = import(
  "data:text/javascript;base64," + Buffer.from(source, "utf8").toString("base64")
);

function request({ method = "POST", url = "https://probe.example/check", headers = {}, body = "" } = {}) {
  return {
    method,
    url,
    headers: new Headers(headers),
    text: async () => body,
  };
}

function checkBody(ports = [], nonce = "test-nonce") {
  return JSON.stringify({ ports, nonce });
}

test("health stays open and unauthenticated", async () => {
  const worker = (await workerModule).default;
  const res = await worker.fetch(request({ method: "GET", url: "https://probe.example/health" }));
  assert.equal(res.status, 200);
  assert.deepEqual(await res.json(), { ok: true });
});

test("rejects Content-Length above 4 KB", async () => {
  const worker = (await workerModule).default;
  const res = await worker.fetch(
    request({
      headers: {
        "CF-Connecting-IP": "198.51.100.1",
        "Content-Type": "application/json",
        "Content-Length": "4097",
      },
      body: checkBody(),
    })
  );
  assert.equal(res.status, 413);
  assert.match((await res.json()).error, /too large/);

  const invalid = await worker.fetch(
    request({
      headers: {
        "CF-Connecting-IP": "198.51.100.1",
        "Content-Type": "application/json",
        "Content-Length": "nope",
      },
      body: checkBody(),
    })
  );
  assert.equal(invalid.status, 400);

  const atLimit = await worker.fetch(
    request({
      headers: {
        "CF-Connecting-IP": "198.51.100.1",
        "Content-Type": "application/json",
        "Content-Length": "4096",
      },
      body: checkBody(),
    })
  );
  assert.equal(atLimit.status, 200);
});

test("rejects oversized body even without Content-Length", async () => {
  const worker = (await workerModule).default;
  const res = await worker.fetch(
    request({
      headers: { "CF-Connecting-IP": "198.51.100.2" },
      body: "x".repeat(5000),
    })
  );
  assert.equal(res.status, 413);
});

test("rate limits 60 requests per minute per requester IP", async () => {
  const worker = (await workerModule).default;
  const ip = "198.51.100.3";
  for (let i = 0; i < 60; i++) {
    const res = await worker.fetch(
      request({
        headers: { "CF-Connecting-IP": ip, "Content-Type": "application/json" },
        body: checkBody(),
      })
    );
    assert.equal(res.status, 200, `request ${i + 1} should pass`);
  }
  const limited = await worker.fetch(
    request({
      headers: { "CF-Connecting-IP": ip, "Content-Type": "application/json" },
      body: checkBody(),
    })
  );
  assert.equal(limited.status, 429);
  assert.match((await limited.json()).error, /too many/);

  const other = await worker.fetch(
    request({
      headers: { "CF-Connecting-IP": "198.51.100.4", "Content-Type": "application/json" },
      body: checkBody(),
    })
  );
  assert.equal(other.status, 200);
});

test("rejects invalid JSON after size checks", async () => {
  const worker = (await workerModule).default;
  for (const bad of ["{not json", "null", "[]", '"str"', "123"]) {
    const res = await worker.fetch(
      request({
        headers: { "CF-Connecting-IP": "198.51.100.5", "Content-Type": "application/json" },
        body: bad,
      })
    );
    assert.equal(res.status, 400, `body ${bad} should return 400`);
  }
});

test("CORS allows GitHub Pages and localhost origins only", async () => {
  const worker = (await workerModule).default;

  const preflight = await worker.fetch(
    request({
      method: "OPTIONS",
      headers: { Origin: "https://outlander420.github.io" },
    })
  );
  assert.equal(preflight.status, 204);
  assert.equal(preflight.headers.get("access-control-allow-origin"), "https://outlander420.github.io");
  assert.equal(preflight.headers.get("access-control-allow-methods"), "GET, POST, OPTIONS");
  assert.equal(preflight.headers.get("access-control-allow-headers"), "Content-Type");
  assert.equal(preflight.headers.get("vary"), "Origin");

  const allowedPost = await worker.fetch(
    request({
      headers: {
        "CF-Connecting-IP": "198.51.100.6",
        "Content-Type": "application/json",
        Origin: "https://outlander420.github.io",
      },
      body: checkBody(),
    })
  );
  assert.equal(allowedPost.status, 200);
  assert.equal(allowedPost.headers.get("access-control-allow-origin"), "https://outlander420.github.io");
  assert.equal(allowedPost.headers.get("vary"), "Origin");

  const evilPost = await worker.fetch(
    request({
      headers: {
        "CF-Connecting-IP": "198.51.100.7",
        "Content-Type": "application/json",
        Origin: "https://evil.example",
      },
      body: checkBody(),
    })
  );
  assert.equal(evilPost.status, 200);
  assert.equal(evilPost.headers.get("access-control-allow-origin"), null);

  const evilPreflight = await worker.fetch(
    request({
      method: "OPTIONS",
      headers: { Origin: "https://evil.example" },
    })
  );
  assert.equal(evilPreflight.status, 403);
});
