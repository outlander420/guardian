const tokenEl = document.querySelector('meta[name="guardian-token"]');
const TOKEN = tokenEl ? tokenEl.getAttribute("content") || "" : "";
const $ = (id) => document.getElementById(id);
const THEME_KEY = "guardian-theme";

const screens = {
  welcome: $("screen-welcome"),
  scanning: $("screen-scanning"),
  results: $("screen-results"),
  error: $("screen-error"),
};
const headings = {
  welcome: $("welcome-heading"),
  scanning: $("scanning-heading"),
  results: $("results-heading"),
  error: $("error-heading"),
};
let pollTimer = null;

function el(tag, text, className) {
  const node = document.createElement(tag);
  if (text != null) node.textContent = text;
  if (className) node.className = className;
  return node;
}

function svgIcon(paths, className) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  if (className) svg.setAttribute("class", className);
  // Static, hard-coded icon markup only; never API data.
  svg.innerHTML = paths;
  return svg;
}

const ICONS = {
  computer: '<rect x="3" y="4.5" width="18" height="11.5" rx="1.5"/><path d="M8.5 20h7M12 16v4"/>',
  router: '<rect x="2.5" y="10" width="19" height="7" rx="1.5"/><path d="M6.5 13.5h.01M10 13.5h.01M8.5 7.2a5 5 0 0 1 7 0M6.3 5a8 8 0 0 1 11.4 0"/>',
  camera: '<rect x="3" y="6.5" width="13" height="11" rx="1.5"/><path d="M16 10.5l5-2.5v8l-5-2.5"/><circle cx="9.5" cy="12" r="2.5"/>',
  unknown: '<rect x="4" y="4" width="16" height="16" rx="2"/><path d="M9.6 9.5a2.5 2.5 0 1 1 3.5 2.3c-.7.3-1.1.9-1.1 1.7"/><circle cx="12" cy="16.5" r=".7" fill="currentColor" stroke="none"/>',
  check: '<circle cx="12" cy="12" r="9"/><path d="m8.2 12.4 2.6 2.6 5-5.6"/>',
  question: '<circle cx="12" cy="12" r="9"/><path d="M12 7.5v5.5"/><circle cx="12" cy="16.5" r=".7" fill="currentColor" stroke="none"/>',
};

/* ---------- Theme ---------- */

function preferredTheme() {
  if (window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches) return "dark";
  return "light";
}

function applyTheme(theme) {
  document.documentElement.dataset.theme = theme;
  const button = $("theme-toggle");
  if (button) button.textContent = theme === "dark" ? "Light mode" : "Dark mode";
}

function initTheme() {
  let saved = null;
  try {
    saved = localStorage.getItem(THEME_KEY);
  } catch {
    saved = null;
  }
  applyTheme(saved === "dark" || saved === "light" ? saved : preferredTheme());
  $("theme-toggle").addEventListener("click", () => {
    const next = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
    applyTheme(next);
    try {
      localStorage.setItem(THEME_KEY, next);
    } catch {
      // private mode: theme still switches for this visit
    }
  });
}

/* ---------- Screens ---------- */

function showScreen(name) {
  Object.entries(screens).forEach(([key, node]) => {
    node.hidden = key !== name;
  });
  const heading = headings[name];
  if (heading) heading.focus({ preventScroll: false });
}

function authHeaders(extra) {
  return Object.assign({ "X-Guardian-Token": TOKEN }, extra || {});
}

function plural(n, one, many) {
  return n === 1 ? one : many;
}

function clearPoll() {
  if (pollTimer) {
    clearTimeout(pollTimer);
    pollTimer = null;
  }
}

function formatTime(iso) {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

/* ---------- Scanning ---------- */

function setStepState(step) {
  const clamped = Math.max(1, Math.min(5, step || 1));
  document.querySelectorAll(".scan-steps li").forEach((li) => {
    const n = Number(li.dataset.step);
    li.dataset.state = n < clamped ? "done" : n === clamped ? "active" : "";
  });
  document.querySelectorAll("#progress-track .seg").forEach((seg, index) => {
    const n = index + 1;
    seg.classList.toggle("done", n < clamped);
    seg.classList.toggle("active", n === clamped);
  });
  $("progress-track").setAttribute("aria-valuenow", String(clamped));
}

async function startScan() {
  clearPoll();
  setStepState(1);
  $("progress-label").textContent = "";
  showScreen("scanning");
  try {
    const res = await fetch("/api/scan", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
    });
    if (!res.ok) throw new Error("start failed");
    const data = await res.json();
    pollScan(data.scan_id);
  } catch {
    showScreen("error");
  }
}

function pollScan(id) {
  const tick = async () => {
    try {
      const res = await fetch("/api/scan/" + encodeURIComponent(id), {
        headers: authHeaders(),
      });
      if (!res.ok) throw new Error("poll failed");
      const data = await res.json();
      if (data.status === "running") {
        if (data.progress) {
          setStepState(data.progress.step || 1);
          if (data.progress.label) $("progress-label").textContent = data.progress.label;
        }
        pollTimer = setTimeout(tick, 400);
      } else if (data.status === "done") {
        clearPoll();
        renderResults(data.result);
        showScreen("results");
      } else {
        clearPoll();
        showScreen("error");
      }
    } catch {
      clearPoll();
      showScreen("error");
    }
  };
  tick();
}

/* ---------- Shared builders ---------- */

function addTechRow(dl, key, value) {
  if (value == null || value === "") return;
  const row = el("div", null, "tech-row");
  row.appendChild(el("dt", key));
  row.appendChild(el("dd", String(value)));
  dl.appendChild(row);
}

function buildDetails(rows) {
  const details = document.createElement("details");
  details.className = "tech";
  details.appendChild(el("summary", "Show technical details"));
  const dl = document.createElement("dl");
  const seen = new Set();
  const add = (key, value) => {
    if (seen.has(key) || value == null || value === "") return;
    seen.add(key);
    addTechRow(dl, key, value);
  };
  rows.forEach(([key, value]) => add(key, value));
  details.appendChild(dl);
  return details;
}

function appendTechRows(rows, tech) {
  const extra = (tech && tech.extra) || {};
  rows.push(["Banner", tech && tech.banner]);
  rows.push(["Path", tech && tech.path]);
  if (extra && typeof extra === "object") {
    Object.entries(extra).forEach(([key, value]) => rows.push([key, value]));
  }
}

/* ---------- Findings (what the internet can see) ---------- */

function severityLabel(severity) {
  if (severity === "high") return { text: "Needs attention", cls: "finding-kicker" };
  if (severity === "medium") return { text: "Worth a look", cls: "finding-kicker sev-medium" };
  return { text: "Info", cls: "finding-kicker sev-low" };
}

function buildFinding(exp) {
  const article = el("article", null, "finding");
  const sev = severityLabel(exp.severity);
  article.appendChild(el("p", sev.text, sev.cls));
  article.appendChild(el("h4", exp.title || "Something can be seen from the internet", "finding-title"));
  if (exp.why) article.appendChild(el("p", exp.why, "finding-why"));

  const confirmed = exp.status === "confirmed";
  const proof = el("p", null, "finding-proof" + (confirmed ? "" : " suspected"));
  proof.appendChild(svgIcon(confirmed ? ICONS.check : ICONS.question));
  proof.appendChild(el("span", confirmed ? "Checked from the internet" : "Not double-checked from outside"));
  article.appendChild(proof);

  const rows = [];
  if (exp.external_port != null) {
    rows.push(["External port", `${exp.external_port}/${exp.protocol || "tcp"}`]);
  }
  if (exp.device_ip) {
    rows.push(["Inside address", `${exp.device_ip}:${exp.internal_port}`]);
  }
  rows.push(["Device", exp.device_name]);
  rows.push(["Service", exp.plain_service || exp.service_name]);
  rows.push(["Evidence", exp.evidence]);
  appendTechRows(rows, exp.tech);
  article.appendChild(buildDetails(rows));
  return article;
}

function renderExposures(result) {
  const list = $("exposure-list");
  const note = $("internet-note");
  list.replaceChildren();
  note.hidden = true;
  note.textContent = "";
  const exposures = result.exposures || [];
  const check = result.external_check || {};

  if (exposures.length) {
    exposures.forEach((exp) => list.appendChild(buildFinding(exp)));
    if (check.note) {
      note.hidden = false;
      note.textContent = check.note;
    }
    return;
  }
  if (check.status === "checked") {
    const clear = el("div", null, "all-clear");
    clear.appendChild(svgIcon(ICONS.check));
    clear.appendChild(el("span", "Nothing on your network can be seen from the internet."));
    list.appendChild(clear);
    if (check.note) {
      note.hidden = false;
      note.textContent = check.note;
    }
    return;
  }
  note.hidden = false;
  note.textContent =
    "We couldn't check from the internet this time." + (check.note ? " " + check.note : "");
}

/* ---------- Devices ---------- */

function buildService(device, service) {
  const block = el("div", null, "service");
  block.appendChild(el("h4", service.plain_title || "Something is running", "service-title"));
  if (service.why) block.appendChild(el("p", service.why, "service-why"));

  let metaText = "Info";
  let metaClass = "service-meta info";
  if (service.category === "ai") {
    metaText = "AI service";
    metaClass = "service-meta ai";
  } else if (service.category === "risky") {
    metaText = "Needs attention";
    metaClass = "service-meta risky";
  }
  block.appendChild(el("p", metaText, metaClass));

  const rows = [];
  const address = device.mac ? `${device.ip || ""} (${device.mac})` : device.ip;
  rows.push(["Address", address]);
  if (service.port != null) {
    rows.push(["Port", `${service.port}/${service.protocol || "tcp"}`]);
  }
  rows.push(["Evidence", service.evidence]);
  appendTechRows(rows, service.tech);
  block.appendChild(buildDetails(rows));
  return block;
}

function renderDevices(result) {
  const list = $("device-list");
  list.replaceChildren();
  const devices = result.devices || [];
  if (!devices.length) {
    list.appendChild(
      el("p", "We couldn't find other devices. Make sure you're connected to Wi-Fi.", "device-empty")
    );
    return;
  }
  devices.forEach((device) => {
    const article = el("article", null, "device");
    const head = el("div", null, "device-head");
    head.appendChild(svgIcon(Object.hasOwn(ICONS, device.kind) ? ICONS[device.kind] : ICONS.unknown, "device-icon"));
    head.appendChild(el("h4", device.name || "Unknown device", "device-name"));
    if (device.is_self) head.appendChild(el("span", "This device", "device-tag"));
    article.appendChild(head);

    const services = device.services || [];
    if (!services.length) {
      article.appendChild(el("p", "Nothing notable is running here.", "device-empty"));
    } else {
      services.forEach((service) => article.appendChild(buildService(device, service)));
    }
    list.appendChild(article);
  });
}

/* ---------- Results ---------- */

function verdictText(result) {
  const summary = result.summary || {};
  const dc = summary.device_count || 0;
  const exposures = result.exposures || [];
  const confirmed = exposures.filter((e) => e.status === "confirmed").length;
  const suspected = exposures.length - confirmed;
  const check = result.external_check || {};
  const time = formatTime(check.checked_at);
  const devicesPart = `${dc} ${plural(dc, "device", "devices")} on your Wi-Fi`;

  if (confirmed > 0) {
    const when = check.status === "checked" ? ` · checked from the internet${time ? " at " + time : ""}` : "";
    return {
      heading: `${confirmed} ${plural(confirmed, "problem", "problems")} found`,
      subline: devicesPart + when,
    };
  }
  if (suspected > 0) {
    return {
      heading: `${suspected} ${plural(suspected, "thing", "things")} to double-check`,
      subline: `${devicesPart} · not checked from outside`,
    };
  }
  if (check.status === "checked") {
    return {
      heading: "Nothing can be seen from the internet",
      subline: devicesPart + (time ? ` · checked at ${time}` : ""),
    };
  }
  if (dc === 0) {
    return {
      heading: "No devices found",
      subline: "Make sure you're connected to Wi-Fi and try again.",
    };
  }
  return {
    heading: `${dc} ${plural(dc, "device", "devices")} on your Wi-Fi`,
    subline: "The outside check did not run this time.",
  };
}

function renderResults(result) {
  if (!result) {
    showScreen("error");
    return;
  }
  const verdict = verdictText(result);
  $("results-heading").textContent = verdict.heading;
  $("results-subline").textContent = verdict.subline;
  renderExposures(result);
  renderDevices(result);
}

/* ---------- Wiring ---------- */

$("consent").addEventListener("change", (event) => {
  $("start-btn").disabled = !event.target.checked;
});
$("start-btn").addEventListener("click", startScan);
$("rescan-btn").addEventListener("click", startScan);
$("retry-btn").addEventListener("click", startScan);

initTheme();
setStepState(1);

(async function loadLast() {
  try {
    const res = await fetch("/api/last", { headers: authHeaders() });
    if (!res.ok) return;
    const data = await res.json();
    if (data && (data.summary || data.devices)) {
      renderResults(data);
      showScreen("results");
    }
  } catch {
    // Stay on the welcome screen; the user can start a new check.
  }
})();
