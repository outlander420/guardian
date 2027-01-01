/* Guardian free online Quick Check widget.
 * Zero dependencies, no cookies, no analytics.
 * Calls the requester-IP-only probe Worker and verifies the echoed nonce.
 */
(function () {
  "use strict";

  const PROBE_URL = "https://guardian-probe.yashv.workers.dev/check";
  const RELEASE_URL = "https://github.com/outlander420/guardian/releases/latest";

  const PORT_CATALOG = [
    { port: 21, label: "File sharing (FTP)", risk: "medium" },
    { port: 22, label: "Remote login (SSH)", risk: "low" },
    { port: 23, label: "Old remote login (Telnet)", risk: "high" },
    { port: 80, label: "Web / router admin (HTTP)", risk: "medium" },
    { port: 443, label: "Secure web / admin (HTTPS)", risk: "low" },
    { port: 445, label: "Windows file sharing (SMB)", risk: "high" },
    { port: 554, label: "Camera stream (RTSP)", risk: "high" },
    { port: 1234, label: "AI server (LM Studio)", risk: "high" },
    { port: 3000, label: "AI chat (Open WebUI)", risk: "high" },
    { port: 3389, label: "Remote desktop (RDP)", risk: "high" },
    { port: 4000, label: "AI gateway (LiteLLM)", risk: "high" },
    { port: 5900, label: "Screen sharing (VNC)", risk: "high" },
    { port: 6379, label: "Database (Redis)", risk: "high" },
    { port: 8080, label: "Web / AI admin (8080)", risk: "medium" },
    { port: 8123, label: "Smart home (Home Assistant)", risk: "high" },
    { port: 8188, label: "AI image server (ComfyUI)", risk: "high" },
    { port: 8888, label: "Notebook server (Jupyter)", risk: "high" },
    { port: 11434, label: "AI server (Ollama)", risk: "high" },
    { port: 18789, label: "AI agent (OpenClaw)", risk: "high" },
  ];

  const LABEL_BY_PORT = new Map(PORT_CATALOG.map((p) => [p.port, p]));

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text != null) node.textContent = text;
    return node;
  }

  function makeNonce() {
    const bytes = new Uint8Array(8);
    if (window.crypto && window.crypto.getRandomValues) {
      window.crypto.getRandomValues(bytes);
    } else {
      for (let i = 0; i < bytes.length; i++) {
        bytes[i] = Math.floor(Math.random() * 256);
      }
    }
    return Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
  }

  function parsePortsAttr(raw) {
    if (!raw) return PORT_CATALOG.map((p) => p.port);
    const seen = new Set();
    const out = [];
    for (const part of String(raw).split(",")) {
      const n = Number(part.trim());
      if (Number.isInteger(n) && n >= 1 && n <= 65535 && !seen.has(n)) {
        seen.add(n);
        out.push(n);
      }
    }
    return out.length ? out.slice(0, 20) : PORT_CATALOG.map((p) => p.port);
  }

  function portLabel(port) {
    const entry = LABEL_BY_PORT.get(port);
    return entry ? entry.label : "Port " + port;
  }

  function renderInitial(container, ports) {
    container.replaceChildren();
    const wrap = el("div", "qc-panel");

    const top = el("div", "qc-top");
    const copy = el("div", "qc-copy");
    copy.appendChild(
      el("h3", "qc-title", "Check your public IP for " + ports.length + " common open ports")
    );
    copy.appendChild(
      el(
        "p",
        "qc-sub",
        "Nothing to install. The probe only ever connects to the public address this browser request comes from, sends no target IP, and keeps no record of the result (your public IP is used only to run the check and limit abuse)."
      )
    );
    top.appendChild(copy);

    const btn = el("button", "btn btn-primary btn-lg qc-btn", "Check from outside");
    btn.type = "button";
    top.appendChild(btn);
    wrap.appendChild(top);

    const meta = el(
      "p",
      "qc-meta",
      "Checks TCP ports: " + ports.join(", ") + ". Free and open source (no account, no tracking)."
    );
    wrap.appendChild(meta);

    const result = el("div", "qc-result");
    result.setAttribute("aria-live", "polite");
    wrap.appendChild(result);

    btn.addEventListener("click", () => runCheck(btn, result, ports));
    container.appendChild(wrap);
  }

  async function runCheck(btn, result, ports) {
    btn.disabled = true;
    btn.textContent = "Checking…";
    result.replaceChildren(
      el("p", "qc-status", "Asking the outside probe to connect to your public address…")
    );

    const nonce = makeNonce();
    const controller = typeof AbortController === "function" ? new AbortController() : null;
    const timer = controller ? setTimeout(() => controller.abort(), 12000) : null;
    try {
      const fetchOpts = {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ports, nonce }),
      };
      if (controller) fetchOpts.signal = controller.signal;
      const res = await fetch(PROBE_URL, fetchOpts);

      let data = null;
      try {
        data = await res.json();
      } catch {
        data = null;
      }

      if (res.status === 429) {
        throw new Error("You have hit the temporary check limit (60 checks per minute). Please wait a minute and try again.");
      }
      if (!res.ok) {
        throw new Error(
          (data && data.error) ||
            "The online probe returned HTTP " + res.status + ". Please try again shortly."
        );
      }
      if (!data || !data.client_ip || !Array.isArray(data.results)) {
        throw new Error("The probe returned an unexpected response. Please try again.");
      }
      if (data.nonce !== nonce) {
        throw new Error("Response verification code did not match this request. Please try again.");
      }

      renderResults(result, data, ports);
    } catch (err) {
      const box = el("div", "qc-alert qc-alert-warn");
      const msg =
        err && err.name === "AbortError"
          ? "The online probe took too long to reply. Please try again in a moment."
          : err && err.name === "TypeError"
            ? "Could not reach the online probe from this browser. The probe service may still be deploying or blocked by an extension/network. You can still download the free Guardian desktop app to check your router locally."
            : err.message || "Could not finish the check. Please try again.";
      box.appendChild(el("strong", "", "Online check did not finish. "));
      box.appendChild(document.createTextNode(msg));
      result.replaceChildren(box);
    } finally {
      if (timer) clearTimeout(timer);
      btn.disabled = false;
      btn.textContent = "Check again";
    }
  }

  function renderResults(container, data, requestedPorts) {
    container.replaceChildren();

    const byPort = new Map();
    for (const item of data.results) {
      if (item && Number.isInteger(item.port)) {
        let reason = typeof item.reason === "string" ? item.reason : "";
        if (!reason) {
          reason = item.open ? "open" : item.error === "timeout" ? "timeout" : "refused";
        }
        byPort.set(item.port, { open: Boolean(item.open), reason });
      }
    }

    const openPorts = [];
    const closedPorts = [];
    const unknownPorts = [];
    for (const port of requestedPorts) {
      const entry = byPort.get(port);
      if (!entry) unknownPorts.push(port);
      else if (entry.open) openPorts.push(port);
      else closedPorts.push(port);
    }

    const banner = el(
      "div",
      "qc-summary " + (openPorts.length > 0 || unknownPorts.length > 0 ? "qc-summary-open" : "qc-summary-clear")
    );
    const dot = el("span", "qc-dot", "");
    dot.setAttribute("aria-hidden", "true");
    banner.appendChild(dot);

    const text = el("div", "");
    if (openPorts.length === 0 && unknownPorts.length === 0) {
      text.appendChild(
        el(
          "p",
          "qc-summary-title",
          "None of the " + requestedPorts.length + " checked ports answered from the internet."
        )
      );
      text.appendChild(
        el(
          "p",
          "qc-summary-sub",
          "Checked your public IP " +
            data.client_ip +
            ". This checks common TCP ports from outside only. Manual router rules, hidden services inside Wi-Fi, and networks behind carrier-grade NAT can still need the desktop app."
        )
      );
    } else if (openPorts.length === 0) {
      text.appendChild(
        el(
          "p",
          "qc-summary-title",
          closedPorts.length +
            (closedPorts.length === 1 ? " port did not answer; " : " ports did not answer; ") +
            unknownPorts.length +
            (unknownPorts.length === 1 ? " port was" : " ports were") +
            " not checked."
        )
      );
      text.appendChild(
        el(
          "p",
          "qc-summary-sub",
          "Public IP checked: " + data.client_ip + ". Try again to check the missing ports."
        )
      );
    } else {
      text.appendChild(
        el(
          "p",
          "qc-summary-title",
          openPorts.length +
            (openPorts.length === 1 ? " port answered" : " ports answered") +
            " from the internet."
        )
      );
      text.appendChild(
        el(
          "p",
          "qc-summary-sub",
          "Public IP checked: " +
            data.client_ip +
            ". If you did not mean to share these services publicly, close them in your router or let Guardian scan inside your Wi-Fi."
        )
      );
    }
    banner.appendChild(text);
    container.appendChild(banner);

    if (openPorts.length > 0) {
      const list = el("ul", "qc-ports");
      for (const port of openPorts) {
        const li = el("li", "qc-port-item qc-port-open");
        li.appendChild(el("span", "qc-port-name", portLabel(port)));
        li.appendChild(el("span", "qc-port-code", port + "/tcp · OPEN"));
        list.appendChild(li);
      }
      container.appendChild(list);
    }

    if (unknownPorts.length > 0) {
      const list = el("ul", "qc-ports");
      for (const port of unknownPorts) {
        const li = el("li", "qc-port-item");
        li.appendChild(el("span", "qc-port-name", portLabel(port)));
        li.appendChild(el("span", "qc-port-code", port + "/tcp · not checked"));
        list.appendChild(li);
      }
      container.appendChild(list);
    }

    if (closedPorts.length > 0) {
      const details = el("details", "qc-closed");
      details.appendChild(
        el(
          "summary",
          "",
          "Show " + closedPorts.length + " closed " + (closedPorts.length === 1 ? "port" : "ports")
        )
      );
      const list = el("ul", "qc-ports");
      for (const port of closedPorts) {
        const li = el("li", "qc-port-item qc-port-closed");
        li.appendChild(el("span", "qc-port-name", portLabel(port)));
        li.appendChild(el("span", "qc-port-code", port + "/tcp · closed"));
        list.appendChild(li);
      }
      details.appendChild(list);
      container.appendChild(details);
    }

    const cta = el("div", "qc-cta");
    const ctaText = el(
      "p",
      "qc-cta-text",
      openPorts.length > 0
        ? "Want to see which device on your Wi-Fi is answering, close UPnP rules in one click, and verify the fix?"
        : "Want to check every device inside your Wi-Fi, inspect your router's UPnP list, and keep watching automatically?"
    );
    const ctaBtn = el("a", "btn btn-secondary", "Download Guardian (free)");
    ctaBtn.href = RELEASE_URL;
    cta.appendChild(ctaText);
    cta.appendChild(ctaBtn);
    container.appendChild(cta);
  }

  document.addEventListener("DOMContentLoaded", () => {
    const mount = document.getElementById("quick-check");
    if (!mount) return;
    const ports = parsePortsAttr(mount.getAttribute("data-ports"));
    renderInitial(mount, ports);
  });
})();
