// Guardian external reachability probe (Cloudflare Worker, free plan).
//
// Safety rule: the Worker only ever connects to the public address the
// request came from (CF-Connecting-IP). It never probes any other address, so
// it cannot be used to scan third parties. Ports are validated, deduped and
// capped at 20 per request.

import { connect } from "cloudflare:sockets";

const MAX_PORTS = 20;
const CONNECT_TIMEOUT_MS = 2000;
const MAX_ATTEMPTS = 2;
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

function allowedOrigin(request) {
  const origin = request.headers.get("Origin");
  if (!origin) return "";
  if (origin === "https://outlander420.github.io") return origin;
  if (/^http:\/\/(127\.0\.0\.1|localhost)(:\d{1,5})?$/.test(origin)) return origin;
  return "";
}

function corsHeaders(origin) {
  if (!origin) return {};
  return {
    "access-control-allow-origin": origin,
    "vary": "Origin",
  };
}

function json(data, status = 200, origin = "") {
  return new Response(JSON.stringify(data), {
    status,
    headers: {
      "content-type": "application/json; charset=utf-8",
      "cache-control": "no-store",
      ...corsHeaders(origin),
    },
  });
}

function validPort(port) {
  return Number.isInteger(port) && port >= 1 && port <= 65535;
}

function withTimeout(promise, ms, onTimeout) {
  let timer;
  const timeout = new Promise((_, reject) => {
    timer = setTimeout(() => {
      if (onTimeout) onTimeout();
      reject(new Error("timeout"));
    }, ms);
  });
  return Promise.race([promise, timeout]).finally(() => clearTimeout(timer));
}

async function readBodyLimited(request, maxBytes) {
  const body = request.body;
  if (body && typeof body.getReader === "function") {
    const reader = body.getReader();
    const chunks = [];
    let total = 0;
    try {
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        if (value && value.byteLength) {
          total += value.byteLength;
          if (total > maxBytes) {
            try {
              await reader.cancel("body too large");
            } catch {
              // ignore cancel errors
            }
            return null;
          }
          chunks.push(value);
        }
      }
    } finally {
      try {
        reader.releaseLock();
      } catch {
        // already released
      }
    }
    const merged = new Uint8Array(total);
    let offset = 0;
    for (const chunk of chunks) {
      merged.set(chunk, offset);
      offset += chunk.byteLength;
    }
    return new TextDecoder().decode(merged);
  }
  const raw = typeof request.text === "function" ? await request.text() : "";
  return new TextEncoder().encode(raw).byteLength > maxBytes ? null : raw;
}

async function attemptConnect(ip, port) {
  let socket;
  let connected = false;
  let timedOut = false;
  try {
    socket = connect({ hostname: ip, port });
    await withTimeout(socket.opened, CONNECT_TIMEOUT_MS, () => {
      timedOut = true;
    });
    connected = true;
    return { open: true };
  } catch (err) {
    if (timedOut) return { open: false, timedOut: true, error: "timeout" };
    const message = err && err.message ? String(err.message).slice(0, 60) : "closed";
    return { open: false, timedOut: false, error: message };
  } finally {
    // On a failed/timed-out connect, close() can itself wait on the underlying
    // TCP stack for up to a second — never block the result on that close.
    if (socket) {
      if (connected) {
        try {
          await withTimeout(socket.close(), 500);
        } catch {
          // already closed
        }
      } else {
        try {
          const closer = socket.close();
          if (closer && typeof closer.catch === "function") closer.catch(() => {});
        } catch {
          // already closed
        }
      }
    }
  }
}

async function checkPort(ip, port) {
  // Many firewalls drop SYN packets instead of refusing, so a single timeout
  // can be packet loss or a slow WAN link. Retry once before saying no answer.
  let last = { open: false, timedOut: true, error: "timeout" };
  for (let attempt = 0; attempt < MAX_ATTEMPTS; attempt++) {
    const r = await attemptConnect(ip, port);
    if (r.open) return { port, open: true };
    last = r;
    if (!r.timedOut) break; // active refusal will not change on retry
  }
  return last.timedOut
    ? { port, open: false, error: "timeout", reason: "timeout" }
    : { port, open: false, error: last.error || "closed", reason: "refused" };
}

export default {
  async fetch(request) {
    const url = new URL(request.url);
    const origin = allowedOrigin(request);
    if (request.method === "OPTIONS" && (url.pathname === "/check" || url.pathname === "/health")) {
      if (!origin) {
        return new Response(null, { status: 403 });
      }
      return new Response(null, {
        status: 204,
        headers: {
          "access-control-allow-origin": origin,
          "access-control-allow-methods": "GET, POST, OPTIONS",
          "access-control-allow-headers": "Content-Type",
          "access-control-max-age": "86400",
          "vary": "Origin",
        },
      });
    }
    if (url.pathname === "/health") {
      return json({ ok: true }, 200, origin);
    }
    if (url.pathname !== "/check") {
      return json({ error: "not found" }, 404, origin);
    }
    if (request.method !== "POST") {
      return json({ error: "method not allowed" }, 405, origin);
    }
    const clientIP = request.headers.get("CF-Connecting-IP");
    if (!clientIP) {
      return json({ error: "missing client address" }, 400, origin);
    }
    const declared = request.headers.get("content-length");
    if (declared !== null) {
      const trimmed = declared.trim();
      if (!/^\d+$/.test(trimmed)) {
        return json({ error: "invalid content length" }, 400, origin);
      }
      if (Number(trimmed) > MAX_BODY_BYTES) {
        return json({ error: "request body too large" }, 413, origin);
      }
    }
    if (!allowRequest(clientIP)) {
      return json({ error: "too many requests" }, 429, origin);
    }
    let raw;
    try {
      raw = await readBodyLimited(request, MAX_BODY_BYTES);
    } catch {
      return json({ error: "invalid body" }, 400, origin);
    }
    if (raw === null) {
      return json({ error: "request body too large" }, 413, origin);
    }
    let body;
    try {
      body = JSON.parse(raw);
    } catch {
      return json({ error: "invalid json" }, 400, origin);
    }
    if (!body || typeof body !== "object" || Array.isArray(body)) {
      return json({ error: "invalid json" }, 400, origin);
    }
    const requested = Array.isArray(body.ports) ? body.ports : [];
    const ports = [...new Set(requested.filter(validPort))].slice(0, MAX_PORTS);
    const nonce = typeof body.nonce === "string" ? body.nonce.slice(0, 64) : "";
    if (ports.length === 0) {
      return json({ client_ip: clientIP, nonce, results: [], checked_at: new Date().toISOString() }, 200, origin);
    }
    // Only the requester's own address is ever probed.
    const results = await Promise.all(ports.map((port) => checkPort(clientIP, port)));
    return json({
      client_ip: clientIP,
      nonce,
      results,
      checked_at: new Date().toISOString(),
    }, 200, origin);
  },
};
