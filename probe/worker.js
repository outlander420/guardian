// Guardian external reachability probe (Cloudflare Worker, free plan).
//
// Safety rule: the Worker only ever connects to the public address the
// request came from (CF-Connecting-IP). It never probes any other address, so
// it cannot be used to scan third parties. Ports are validated, deduped and
// capped at 20 per request.

import { connect } from "cloudflare:sockets";

const MAX_PORTS = 20;
const CONNECT_TIMEOUT_MS = 2000;
const MAX_BODY_BYTES = 4096;
const RATE_LIMIT_MAX = 60;
const RATE_LIMIT_WINDOW_MS = 60_000;
const RATE_BUCKETS_MAX = 1000;
const rateBuckets = new Map();

function allowRequest(ip) {
  const now = Date.now();
  let bucket = rateBuckets.get(ip);
  if (!bucket || now - bucket.start >= RATE_LIMIT_WINDOW_MS) {
    if (!bucket && rateBuckets.size >= RATE_BUCKETS_MAX) {
      for (const [key, value] of rateBuckets) {
        if (now - value.start >= RATE_LIMIT_WINDOW_MS) rateBuckets.delete(key);
      }
      if (rateBuckets.size >= RATE_BUCKETS_MAX) {
        const oldest = rateBuckets.keys().next().value;
        if (oldest !== undefined) rateBuckets.delete(oldest);
      }
    }
    bucket = { start: now, count: 0 };
    rateBuckets.set(ip, bucket);
  }
  if (bucket.count >= RATE_LIMIT_MAX) return false;
  bucket.count += 1;
  return true;
}

function json(data, status = 200) {
  return new Response(JSON.stringify(data), {
    status,
    headers: {
      "content-type": "application/json; charset=utf-8",
      "cache-control": "no-store",
    },
  });
}

function validPort(port) {
  return Number.isInteger(port) && port >= 1 && port <= 65535;
}

function withTimeout(promise, ms) {
  let timer;
  const timeout = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error("timeout")), ms);
  });
  return Promise.race([promise, timeout]).finally(() => clearTimeout(timer));
}

async function checkPort(ip, port) {
  let socket;
  try {
    socket = connect({ hostname: ip, port });
    await withTimeout(socket.opened, CONNECT_TIMEOUT_MS);
    return { port, open: true };
  } catch (err) {
    const message = err && err.message ? String(err.message).slice(0, 60) : "closed";
    return { port, open: false, error: message };
  } finally {
    try {
      if (socket) await socket.close();
    } catch {
      // already closed
    }
  }
}

export default {
  async fetch(request) {
    const url = new URL(request.url);
    if (url.pathname === "/health") {
      return json({ ok: true });
    }
    if (url.pathname !== "/check") {
      return json({ error: "not found" }, 404);
    }
    if (request.method !== "POST") {
      return json({ error: "method not allowed" }, 405);
    }
    const clientIP = request.headers.get("CF-Connecting-IP");
    if (!clientIP) {
      return json({ error: "missing client address" }, 400);
    }
    const declared = request.headers.get("content-length");
    if (declared !== null) {
      const trimmed = declared.trim();
      if (!/^\d+$/.test(trimmed)) {
        return json({ error: "invalid content length" }, 400);
      }
      if (Number(trimmed) > MAX_BODY_BYTES) {
        return json({ error: "request body too large" }, 413);
      }
    }
    if (!allowRequest(clientIP)) {
      return json({ error: "too many requests" }, 429);
    }
    let raw;
    try {
      raw = await request.text();
    } catch {
      return json({ error: "invalid body" }, 400);
    }
    if (new TextEncoder().encode(raw).length > MAX_BODY_BYTES) {
      return json({ error: "request body too large" }, 413);
    }
    let body;
    try {
      body = JSON.parse(raw);
    } catch {
      return json({ error: "invalid json" }, 400);
    }
    const requested = Array.isArray(body && body.ports) ? body.ports : [];
    const ports = [...new Set(requested.filter(validPort))].slice(0, MAX_PORTS);
    const nonce = typeof body.nonce === "string" ? body.nonce.slice(0, 64) : "";
    if (ports.length === 0) {
      return json({ client_ip: clientIP, nonce, results: [], checked_at: new Date().toISOString() });
    }
    // Only the requester's own address is ever probed.
    const results = await Promise.all(ports.map((port) => checkPort(clientIP, port)));
    return json({
      client_ip: clientIP,
      nonce,
      results,
      checked_at: new Date().toISOString(),
    });
  },
};
