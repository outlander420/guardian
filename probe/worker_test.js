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
    'const connect = (opts) => (globalThis.__guardianTestConnect || (() => { throw new Error("connect disabled in test"); }))(opts);'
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

test("streaming bodies above 4 KB are cancelled early without buffering", async () => {
  const worker = (await workerModule).default;
  let cancelled = false;
  const chunk = new TextEncoder().encode("x".repeat(2048));
  let pulls = 0;
  const fakeBody = {
    getReader() {
      return {
        async read() {
          pulls += 1;
          return { done: false, value: chunk };
        },
        async cancel() {
          cancelled = true;
        },
        releaseLock() {},
      };
    },
  };
  const res = await worker.fetch({
    method: "POST",
    url: "https://probe.example/check",
    headers: new Headers({ "CF-Connecting-IP": "198.51.100.50", "Content-Type": "application/json" }),
    body: fakeBody,
  });
  assert.equal(res.status, 413);
  assert.equal(cancelled, true);
  assert.ok(pulls <= 3, `expected early cancel, pulled ${pulls} chunks`);
});

test("check results distinguish open, refused and timeout with reason codes", async (t) => {
  const worker = (await workerModule).default;
  t.after(() => {
    delete globalThis.__guardianTestConnect;
  });
  let timeoutAttempts = 0;
  globalThis.__guardianTestConnect = ({ port }) => {
    if (port === 554) {
      return { opened: Promise.resolve(), close: () => Promise.resolve() };
    }
    if (port === 8080) {
      return { opened: Promise.reject(new Error("connection refused")), close: () => Promise.resolve() };
    }
    // 11434 hangs until the client timeout fires (twice: retried once).
    timeoutAttempts += 1;
    return { opened: new Promise(() => {}), close: () => Promise.resolve() };
  };
  const res = await worker.fetch(
    request({
      headers: { "CF-Connecting-IP": "198.51.100.51", "Content-Type": "application/json" },
      body: JSON.stringify({ ports: [554, 8080, 11434], nonce: "reasons-1" }),
    })
  );
  assert.equal(res.status, 200);
  const data = await res.json();
  const byPort = new Map(data.results.map((r) => [r.port, r]));
  assert.deepEqual(byPort.get(554), { port: 554, open: true });
  assert.equal(byPort.get(8080).open, false);
  assert.equal(byPort.get(8080).reason, "refused");
  assert.equal(byPort.get(11434).open, false);
  assert.equal(byPort.get(11434).reason, "timeout");
  assert.equal(timeoutAttempts, 2, "timed-out port must be retried once");
});
