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
let currentResult = null;
let historyActions = [];
let banner = null;
let pendingFix = new Set();
let pendingUndo = new Set();
let failedFixes = {};
let openSteps = new Set();

const ICONS = {
  shieldCheck: '<path d="M12 3 19 5.7v5.4c0 4.2-2.9 7.1-7 8.2-4.1-1.1-7-4-7-8.2V5.7L12 3Z"/><path d="m9 12 2.1 2.1 3.9-4.4"/>',
  checkCircle: '<circle cx="12" cy="12" r="9"/><path d="m8.2 12.4 2.6 2.6 5-5.6"/>',
  alertTriangle: '<path d="M12 4.5 21 19H3L12 4.5Z"/><path d="M12 10v4.5"/><circle cx="12" cy="17" r=".7" fill="currentColor" stroke="none"/>',
  infoCircle: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><circle cx="12" cy="8" r=".8" fill="currentColor" stroke="none"/>',
  check: '<path d="m5 12.5 4.2 4.2L19 6.8"/>',
  close: '<path d="M6 6l12 12M18 6 6 18"/>',
  undo: '<path d="M4 9h9a5 5 0 0 1 0 10H8"/><path d="M8 5 4 9l4 4"/>',
  monitor: '<rect x="3" y="4.5" width="18" height="11.5" rx="1.5"/><path d="M8.5 20h7M12 16v4"/>',
  router: '<rect x="2.5" y="10" width="19" height="7" rx="1.5"/><path d="M6.5 13.5h.01M10 13.5h.01M8.5 7.2a5 5 0 0 1 7 0M6.3 5a8 8 0 0 1 11.4 0"/>',
  camera: '<rect x="3" y="6.5" width="13" height="11" rx="1.5"/><path d="M16 10.5l5-2.5v8l-5-2.5"/><circle cx="9.5" cy="12" r="2.5"/>',
  unknown: '<rect x="4" y="4" width="16" height="16" rx="2"/><path d="M9.6 9.5a2.5 2.5 0 1 1 3.5 2.3c-.7.3-1.1.9-1.1 1.7"/><circle cx="12" cy="16.5" r=".7" fill="currentColor" stroke="none"/>',
};

/* ---------- Small helpers ---------- */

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

function iconTile(iconPaths, tone) {
  const tile = el("span", null, "icon-tile tone-" + tone);
  tile.setAttribute("aria-hidden", "true");
  tile.appendChild(svgIcon(iconPaths));
  return tile;
}

function plural(n, one, many) {
  return n === 1 ? one : many;
}

function formatTime(iso) {
  if (!iso) return "";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  return date.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

function authHeaders(extra) {
  return Object.assign({ "X-Guardian-Token": TOKEN }, extra || {});
}

async function api(path, options) {
  const opts = Object.assign({}, options || {});
  opts.headers = authHeaders(Object.assign({ "Content-Type": "application/json" }, opts.headers || {}));
  const res = await fetch(path, opts);
  let data = null;
  try {
    data = await res.json();
  } catch {
    data = null;
  }
  if (!res.ok) {
    const message = data && data.error ? data.error : "Something went wrong. Please try again.";
    throw new Error(message);
  }
  return data;
}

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

/* ---------- Screens and scanning ---------- */

function showScreen(name) {
  Object.entries(screens).forEach(([key, node]) => {
    node.hidden = key !== name;
  });
  const heading = headings[name];
  if (heading) heading.focus({ preventScroll: false });
}

function clearPoll() {
  if (pollTimer) {
    clearTimeout(pollTimer);
    pollTimer = null;
  }
}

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
  banner = null;
  failedFixes = {};
  openSteps = new Set();
  setStepState(1);
  $("progress-label").textContent = "";
  showScreen("scanning");
  try {
    const data = await api("/api/scan", { method: "POST", body: "{}" });
    pollScan(data.scan_id);
  } catch {
    showScreen("error");
  }
}

function pollScan(id) {
  const tick = async () => {
    try {
      const res = await fetch("/api/scan/" + encodeURIComponent(id), { headers: authHeaders() });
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
        currentResult = data.result;
        await loadHistory();
        renderAll();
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

/* ---------- Details disclosure ---------- */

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
  details.appendChild(el("summary", "Technical details"));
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

/* ---------- Banner (fix/undo feedback) ---------- */

function renderBanner() {
  const box = $("banner");
  box.replaceChildren();
  if (!banner) {
    box.hidden = true;
    return;
  }
  box.hidden = false;
  box.className = "banner tone-" + (banner.tone || "success");
  box.appendChild(svgIcon(banner.tone === "success" || !banner.tone ? ICONS.checkCircle : ICONS.alertTriangle));
  box.appendChild(el("p", banner.text, "banner-text"));
  const actions = el("div", null, "banner-actions");
  if (banner.actionId) {
    const undo = el("button", "Undo", "btn btn-secondary btn-sm");
    undo.type = "button";
    undo.disabled = pendingUndo.has(banner.actionId);
    undo.addEventListener("click", () => undoAction(banner.actionId));
    actions.appendChild(undo);
  }
  const dismiss = el("button", null, "btn btn-ghost btn-sm");
  dismiss.type = "button";
  dismiss.setAttribute("aria-label", "Dismiss message");
  dismiss.appendChild(svgIcon(ICONS.close));
  dismiss.addEventListener("click", () => {
    banner = null;
    renderBanner();
  });
  actions.appendChild(dismiss);
  box.appendChild(actions);
}

/* ---------- Status card ---------- */

function verdict(result) {
  const summary = result.summary || {};
  const dc = summary.device_count || 0;
  const exposures = result.exposures || [];
  const confirmed = exposures.filter((e) => e.status === "confirmed").length;
  const suspected = exposures.length - confirmed;
  const check = result.external_check || {};
  const time = formatTime(check.checked_at);
  const devicesPart = `${dc} ${plural(dc, "device", "devices")} on your Wi-Fi`;

  if (confirmed > 0) {
    return {
      tone: "danger",
      icon: ICONS.alertTriangle,
      heading: `${confirmed} ${plural(confirmed, "problem", "problems")} found`,
      subline: devicesPart + (check.status === "checked" ? ` · checked from the internet${time ? " at " + time : ""}` : ""),
    };
  }
  if (suspected > 0) {
    return {
      tone: "warning",
      icon: ICONS.alertTriangle,
      heading: `${suspected} ${plural(suspected, "thing", "things")} to double-check`,
      subline: `${devicesPart} · not checked from outside`,
    };
  }
  if (check.status === "checked") {
    return {
      tone: "success",
      icon: ICONS.checkCircle,
      heading: "All clear",
      subline: `${devicesPart} · nothing can be seen from the internet`,
    };
  }
  if (dc === 0) {
    return {
      tone: "neutral",
      icon: ICONS.infoCircle,
      heading: "No devices found",
      subline: "Make sure you're connected to Wi-Fi and try again.",
    };
  }
  return {
    tone: "neutral",
    icon: ICONS.infoCircle,
    heading: `${dc} ${plural(dc, "device", "devices")} on your Wi-Fi`,
    subline: "The outside check did not run this time.",
  };
}

function renderStatus() {
  const v = verdict(currentResult);
  const icon = $("status-icon");
  icon.className = "status-icon tone-" + v.tone;
  icon.replaceChildren(svgIcon(v.icon));
  $("results-heading").textContent = v.heading;
  $("results-subline").textContent = v.subline;
}

/* ---------- Findings ---------- */

function severityInfo(severity) {
  if (severity === "high") return { text: "Needs attention", cls: "finding-kicker sev-high", tone: "danger" };
  if (severity === "medium") return { text: "Worth a look", cls: "finding-kicker sev-medium", tone: "warning" };
  return { text: "Info", cls: "finding-kicker sev-low", tone: "neutral" };
}

function buildFinding(exp) {
  const card = el("article", null, "card finding");
  card.dataset.id = exp.id;
  const sev = severityInfo(exp.severity);
  const confirmed = exp.status === "confirmed";

  const head = el("div", null, "finding-head");
  head.appendChild(iconTile(confirmed ? ICONS.alertTriangle : ICONS.infoCircle, sev.tone));
  const headText = el("div", null, "finding-headtext");
  headText.appendChild(el("p", sev.text, sev.cls));
  headText.appendChild(el("h4", exp.title || "Something can be seen from the internet", "finding-title"));
  const badges = el("div", null, "badge-row");
  const badge = el("span", null, "badge " + (confirmed ? "badge-success" : "badge-warning"));
  badge.appendChild(svgIcon(confirmed ? ICONS.checkCircle : ICONS.infoCircle));
  badge.appendChild(el("span", confirmed ? "Checked from the internet" : "Not double-checked from outside"));
  badges.appendChild(badge);
  headText.appendChild(badges);
  head.appendChild(headText);
  card.appendChild(head);

  if (exp.why) card.appendChild(el("p", exp.why, "finding-why"));

  const steps = Array.isArray(exp.steps) ? exp.steps : [];
  const stepsPanel = el("div", null, "steps-panel");
  stepsPanel.hidden = !openSteps.has(exp.id);
  stepsPanel.appendChild(el("h5", "How to close it yourself"));
  const ol = document.createElement("ol");
  steps.forEach((step) => ol.appendChild(el("li", step)));
  stepsPanel.appendChild(ol);

  const actions = el("div", null, "finding-actions");
  if (exp.fixable) {
    const fix = el("button", pendingFix.has(exp.id) ? "Closing it…" : "Fix it for me", "btn btn-primary btn-sm");
    fix.type = "button";
    fix.disabled = pendingFix.has(exp.id);
    fix.addEventListener("click", () => fixExposure(exp.id));
    actions.appendChild(fix);
  }
  if (steps.length) {
    const toggle = el("button", "Show me how", "btn btn-secondary btn-sm");
    toggle.type = "button";
    toggle.setAttribute("aria-expanded", String(openSteps.has(exp.id)));
    toggle.addEventListener("click", () => {
      if (openSteps.has(exp.id)) openSteps.delete(exp.id);
      else openSteps.add(exp.id);
      stepsPanel.hidden = !openSteps.has(exp.id);
      toggle.setAttribute("aria-expanded", String(openSteps.has(exp.id)));
    });
    actions.appendChild(toggle);
  }
  card.appendChild(actions);

  if (failedFixes[exp.id]) {
    const err = el("p", failedFixes[exp.id], "fix-error");
    err.setAttribute("role", "alert");
    card.appendChild(err);
  }
  if (steps.length) card.appendChild(stepsPanel);

  const rows = [];
  if (exp.external_port != null) rows.push(["External port", `${exp.external_port}/${exp.protocol || "tcp"}`]);
  if (exp.device_ip) rows.push(["Inside address", `${exp.device_ip}:${exp.internal_port}`]);
  rows.push(["Device", exp.device_name]);
  rows.push(["Service", exp.plain_service || exp.service_name]);
  rows.push(["Evidence", exp.evidence]);
  appendTechRows(rows, exp.tech);
  card.appendChild(buildDetails(rows));
  return card;
}

function renderExposures() {
  const list = $("exposure-list");
  const note = $("internet-note");
  list.replaceChildren();
  note.hidden = true;
  note.textContent = "";
  const result = currentResult;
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
    clear.appendChild(svgIcon(ICONS.checkCircle));
    clear.appendChild(el("span", "Nothing on your network can be seen from the internet."));
    list.appendChild(clear);
    if (check.note) {
      note.hidden = false;
      note.textContent = check.note;
    }
    return;
  }
  note.hidden = false;
  note.textContent = "We couldn't check from the internet this time." + (check.note ? " " + check.note : "");
}

/* ---------- History ---------- */

function renderHistory() {
  const section = $("history-section");
  const list = $("history-list");
  list.replaceChildren();
  if (!historyActions.length) {
    section.hidden = true;
    return;
  }
  section.hidden = false;
  historyActions.forEach((action) => {
    const item = el("div", null, "history-item");
    let tone = "success";
    let icon = ICONS.checkCircle;
    if (action.status === "undone") {
      tone = "neutral";
      icon = ICONS.undo;
    } else if (action.status === "failed") {
      tone = "danger";
      icon = ICONS.alertTriangle;
    } else if (action.status === "unverified") {
      tone = "warning";
      icon = ICONS.checkCircle;
    }
    item.appendChild(iconTile(icon, tone));
    const text = el("div", null, "history-text");
    text.appendChild(el("p", action.title || "Change", "history-title"));
    const when = formatTime(action.at);
    text.appendChild(el("p", (action.detail || "") + (when ? " · " + when : ""), "history-detail"));
    item.appendChild(text);
    if (action.status === "fixed" || action.status === "unverified") {
      const undo = el("button", "Undo", "btn btn-secondary btn-sm");
      undo.type = "button";
      undo.disabled = pendingUndo.has(action.id);
      undo.addEventListener("click", () => undoAction(action.id));
      item.appendChild(undo);
    }
    list.appendChild(item);
  });
}

/* ---------- Devices ---------- */

function buildService(device, service) {
  const block = el("div", null, "service");
  const head = el("div", null, "service-head");
  head.appendChild(el("h5", service.plain_title || "Something is running", "service-title"));
  let badgeText = "Info";
  let badgeClass = "badge badge-neutral";
  if (service.category === "ai") {
    badgeText = "AI service";
    badgeClass = "badge badge-blue";
  } else if (service.category === "risky") {
    badgeText = "Needs attention";
    badgeClass = "badge badge-danger";
  }
  head.appendChild(el("span", badgeText, badgeClass));
  block.appendChild(head);
  if (service.why) block.appendChild(el("p", service.why, "service-why"));

  const rows = [];
  const address = device.mac ? `${device.ip || ""} (${device.mac})` : device.ip;
  rows.push(["Address", address]);
  if (service.port != null) rows.push(["Port", `${service.port}/${service.protocol || "tcp"}`]);
  rows.push(["Evidence", service.evidence]);
  appendTechRows(rows, service.tech);
  block.appendChild(buildDetails(rows));
  return block;
}

function renderDevices() {
  const list = $("device-list");
  list.replaceChildren();
  const devices = currentResult.devices || [];
  if (!devices.length) {
    list.appendChild(el("p", "We couldn't find other devices. Make sure you're connected to Wi-Fi.", "device-empty"));
    return;
  }
  devices.forEach((device) => {
    const row = el("article", null, "device");
    const head = el("div", null, "device-head");
    head.appendChild(iconTile(Object.hasOwn(ICONS, device.kind) ? ICONS[device.kind] : ICONS.unknown, "neutral"));
    head.appendChild(el("h4", device.name || "Unknown device", "device-name"));
    if (device.is_self) head.appendChild(el("span", "This device", "badge badge-neutral"));
    row.appendChild(head);
    const services = device.services || [];
    if (!services.length) {
      row.appendChild(el("p", "Nothing notable is running here.", "device-empty"));
    } else {
      services.forEach((service) => row.appendChild(buildService(device, service)));
    }
    list.appendChild(row);
  });
}

/* ---------- Render all + actions ---------- */

function renderAll() {
  if (!currentResult) return;
  renderBanner();
  renderStatus();
  renderExposures();
  renderHistory();
  renderDevices();
}

async function loadHistory() {
  try {
    const data = await api("/api/history");
    historyActions = Array.isArray(data.actions) ? data.actions : [];
  } catch {
    historyActions = [];
  }
}

async function fixExposure(exposureId) {
  if (pendingFix.has(exposureId)) return;
  pendingFix.add(exposureId);
  delete failedFixes[exposureId];
  renderAll();
  try {
    const data = await api("/api/fix", {
      method: "POST",
      body: JSON.stringify({ exposure_id: exposureId }),
    });
    pendingFix.delete(exposureId);
    if (data.result) currentResult = data.result;
    await loadHistory();
    const action = data.action || {};
    if (action.status === "fixed" || action.status === "unverified") {
      banner = {
        tone: action.status === "fixed" ? "success" : "warning",
        text: action.title + ". " + action.detail,
        actionId: action.id,
      };
    } else {
      const message = action.detail || "The router did not accept the change. You can close it by hand with the steps below.";
      failedFixes[exposureId] = message;
      openSteps.add(exposureId);
      banner = { tone: "error", text: action.title ? action.title + ". " + message : message };
    }
    renderAll();
  } catch (err) {
    pendingFix.delete(exposureId);
    failedFixes[exposureId] = err.message;
    openSteps.add(exposureId);
    banner = { tone: "error", text: err.message };
    renderAll();
  }
}

async function undoAction(actionId) {
  if (!actionId || pendingUndo.has(actionId)) return;
  pendingUndo.add(actionId);
  renderAll();
  try {
    const data = await api("/api/undo", {
      method: "POST",
      body: JSON.stringify({ action_id: actionId }),
    });
    pendingUndo.delete(actionId);
    if (data.result) currentResult = data.result;
    await loadHistory();
    const action = data.action || {};
    banner = { tone: "success", text: (action.title || "Put back") + ". " + (action.detail || "") };
    renderAll();
  } catch (err) {
    pendingUndo.delete(actionId);
    banner = { tone: "error", text: err.message };
    renderAll();
  }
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

(async function loadInitial() {
  try {
    const [last, hist] = await Promise.all([
      api("/api/last").catch(() => null),
      api("/api/history").catch(() => ({ actions: [] })),
    ]);
    historyActions = hist && Array.isArray(hist.actions) ? hist.actions : [];
    if (last && (last.summary || last.devices)) {
      currentResult = last;
      renderAll();
      showScreen("results");
    }
  } catch {
    // Stay on the welcome screen.
  }
})();
