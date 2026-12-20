// Guardian external reachability probe (Cloudflare Worker, free plan).
//
// Safety rule: the Worker only ever connects to the public address the
// request came from (CF-Connecting-IP). It never probes any other address, so
// it cannot be used to scan third parties. Ports are validated, deduped and
// capped at 20 per request.

import { connect } from "cloudflare:sockets";

const MAX_PORTS = 20;
const CONNECT_TIMEOUT_MS = 2000;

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
    let body;
    try {
      body = await request.json();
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
