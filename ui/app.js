function bootstrapToken() {
  const match = (location.hash || "").match(/(?:^#|[#&])token=([0-9a-fA-F]+)/);
  if (match) {
    try { sessionStorage.setItem("guardian_token", match[1]); } catch (_) {}
    try { history.replaceState(null, "", location.pathname + location.search); } catch (_) {}
    return match[1];
  }
  try { return sessionStorage.getItem("guardian_token") || ""; } catch (_) { return ""; }
}
const TOKEN = bootstrapToken();
const $ = (id) => document.getElementById(id);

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

const STEP_NAMES = [
  "Looking at your Wi-Fi",
  "Finding devices",
  "Checking what's running on them",
  "Checking for AI servers",
  "Checking your router and openings",
];

let pollTimer = null;
let watchTimer = null;
let watchBusy = false;
let watchPolling = false;
let currentResult = null;
let historyActions = [];
let watchStatus = { running: false, interval_seconds: 900, auto_fix: true, checks: 0, notifications: [] };
let banner = null;
let desktopState = { desktop: false, autostart_available: false, autostart_enabled: false };
let settingsState = { watch_enabled: false, watch_interval_seconds: 900, desktop_notifications: false, notify_url: "", outside_check_enabled: true, probe_url: "" };
let settingsBusy = false;
let settingsQueue = Promise.resolve();
const dirtyFields = {};
let pollFailures = 0;
let lastScanStep = 0;
let errorCanBack = false;
let autostartBusy = false;
let pendingFix = new Set();
let pendingUndo = new Set();
let failedFixes = {};
let openSteps = new Set();
let openTech = new Set();
let bulkFixing = false;
let alertsExpanded = false;
let historyExpanded = false;
const LOG_VISIBLE_LIMIT = 5;

const ICONS = {
  close: '<path d="M6 6l12 12M18 6 6 18"/>',
  check: '<circle cx="12" cy="12" r="9"/><path d="m8.2 12.4 2.6 2.6 5-5.6"/>',
  chevron: '<path d="M6 9l6 6 6-6"/>',
  monitor: '<rect x="3" y="4.5" width="18" height="11.5" rx="1.5"/><path d="M8.5 20h7M12 16v4"/>',
  router: '<rect x="2.5" y="10" width="19" height="7" rx="1.5"/><path d="M6.5 13.5h.01M10 13.5h.01M8.5 7.2a5 5 0 0 1 7 0M6.3 5a8 8 0 0 1 11.4 0"/>',
  camera: '<rect x="3" y="6.5" width="13" height="11" rx="1.5"/><path d="M16 10.5l5-2.5v8l-5-2.5"/><circle cx="9.5" cy="12" r="2.5"/>',
  cpu: '<rect x="6" y="6" width="12" height="12" rx="2"/><rect x="9.5" y="9.5" width="5" height="5" rx="1"/><path d="M9 3v3M15 3v3M9 18v3M15 18v3M3 9h3M3 15h3M18 9h3M18 15h3"/>',
  alert: '<path d="M12 4.5 21 19H3L12 4.5Z"/><path d="M12 10v4.5"/><circle cx="12" cy="17" r=".7" fill="currentColor" stroke="none"/>',
  unknown: '<rect x="4" y="4" width="16" height="16" rx="2"/><path d="M9.6 9.5a2.5 2.5 0 1 1 3.5 2.3c-.7.3-1.1.9-1.1 1.7"/><circle cx="12" cy="16.5" r=".7" fill="currentColor" stroke="none"/>',
};

/* ---------- Helpers ---------- */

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

function iconTile(iconPaths, className) {
  const span = el("span", null, className);
  span.setAttribute("aria-hidden", "true");
  span.appendChild(svgIcon(iconPaths));
  return span;
}

function findingIcon(exp) {
  const name = (exp.service_name || "").toLowerCase();
  if (name.includes("rtsp") || name.includes("camera")) return ICONS.camera;
  if (name.includes("admin") || name.includes("device")) return ICONS.router;
  if (["ollama", "open webui", "litellm", "jupyter", "comfyui", "openclaw", "lm studio"].some((n) => name.includes(n))) return ICONS.cpu;
  return ICONS.alert;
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

function intervalText(seconds) {
  const sec = Number(seconds) || 0;
  if (sec >= 86400 && sec % 86400 === 0) {
    const days = sec / 86400;
    return `${days} ${plural(days, "day", "days")}`;
  }
  if (sec >= 3600 && sec % 3600 === 0) {
    const hours = sec / 3600;
    return `${hours} ${plural(hours, "hour", "hours")}`;
  }
  if (sec >= 60 && sec % 60 === 0) {
    const mins = sec / 60;
    return `${mins} ${plural(mins, "minute", "minutes")}`;
  }
  return `${sec} ${plural(sec, "second", "seconds")}`;
}

function authHeaders(extra) {
  return Object.assign({ "X-Guardian-Token": TOKEN }, extra || {});
}

function routerHost(raw) {
  const parts = String(raw || "").trim().split(".");
  if (parts.length !== 4) return "";
  const nums = parts.map((part) => (/^\d{1,3}$/.test(part) ? Number(part) : NaN));
  if (nums.some((n) => !Number.isInteger(n) || n < 0 || n > 255)) return "";
  const [a, b, c, d] = nums;
  if (a === 169 && b === 254 && c === 169 && d === 254) return "";
  const isPrivate =
    a === 10 ||
    (a === 172 && b >= 16 && b <= 31) ||
    (a === 192 && b === 168) ||
    (a === 169 && b === 254);
  return isPrivate ? nums.join(".") : "";
}

function syncActivityStack() {
  const grid = $("results-grid");
  const historySection = $("history-section");
  const alertsSection = $("alerts-section");
  const stack = $("activity-stack");
  if (!grid || !alertsSection || !stack) return;
  const hasActivity = !alertsSection.hidden;
  stack.hidden = !hasActivity;
  grid.classList.toggle("no-activity", !hasActivity);
}

async function api(path, options) {
  const opts = Object.assign({}, options || {});
  opts.headers = authHeaders(Object.assign({ "Content-Type": "application/json" }, opts.headers || {}));
  const controller = typeof AbortController === "function" ? new AbortController() : null;
  if (controller) opts.signal = controller.signal;
  const timeoutMs = path.startsWith("/api/fix") || path.startsWith("/api/undo") ? 35000 : 15000;
  const timer = controller ? setTimeout(() => controller.abort(), timeoutMs) : null;
  let res;
  try {
    res = await fetch(path, opts);
  } finally {
    if (timer) clearTimeout(timer);
  }
  let data = null;
  try {
    data = await res.json();
  } catch {
    data = null;
  }
  if (!res.ok) {
    const message = data && data.error ? data.error : "Something went wrong. Please try again.";
    const err = new Error(message);
    if (res.status === 401) {
      err.authExpired = true;
      err.message = "Guardian restarted and this window has an old session. Reload the page, or reopen Guardian from the tray icon.";
    }
    throw err;
  }
  return data;
}

function renderTokenNotice() {
  const box = $("token-notice");
  if (!box) return;
  box.replaceChildren();
  if (TOKEN) {
    box.hidden = true;
    return;
  }
  box.hidden = false;
  box.appendChild(el("p", "Guardian could not read its session link on this page. Reopen it from the tray icon (Open Guardian), or reload if you just opened it from the link Guardian gave you.", "notice-text"));
  const actions = el("div", null, "notice-actions");
  const reload = el("button", "Reload page", "btn btn-secondary btn-sm");
  reload.type = "button";
  reload.addEventListener("click", () => location.reload());
  actions.appendChild(reload);
  box.appendChild(actions);
}

/* ---------- Screens and scanning ---------- */

function showScreen(name) {
  Object.entries(screens).forEach(([key, node]) => {
    node.hidden = key !== name;
  });
  const heading = headings[name];
  if (heading) heading.focus({ preventScroll: false });
  renderWelcomeHistory();
  renderHistory();
}

function showErrorScreen(detail, canBack, showReload) {
  errorCanBack = Boolean(canBack && currentResult);
  if (detail) $("error-detail").textContent = detail;
  const back = $("back-to-results-btn");
  if (back) back.hidden = !errorCanBack;
  const reload = $("reload-btn");
  if (reload) reload.hidden = !showReload;
  showScreen("error");
}

function clearPoll() {
  if (pollTimer) {
    clearTimeout(pollTimer);
    pollTimer = null;
  }
}

function initSteps() {
  const track = $("progress-track");
  if (!track) return;
  track.setAttribute("aria-valuemax", String(STEP_NAMES.length));
  track.replaceChildren();
  STEP_NAMES.forEach(() => track.appendChild(el("span", null, "seg")));
}

function setStepState(step) {
  const total = STEP_NAMES.length;
  const clamped = Math.max(1, Math.min(total, step || 1));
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
  $("step-index").textContent = `${String(clamped).padStart(2, "0")} / ${String(total).padStart(2, "0")}`;
  const readingEl = $("scan-reading");
  const next = STEP_NAMES[clamped - 1];
  if (readingEl.textContent !== next) {
    readingEl.textContent = next;
    readingEl.classList.remove("is-swapping");
    void readingEl.offsetWidth;
    readingEl.classList.add("is-swapping");
  }
  if (clamped !== lastScanStep) {
    lastScanStep = clamped;
    const scanDisplay = document.querySelector(".display-scan");
    if (scanDisplay) {
      scanDisplay.classList.remove("is-stepping");
      void scanDisplay.offsetWidth;
      scanDisplay.classList.add("is-stepping");
    }
  }
}

async function startScan() {
  if (!TOKEN) {
    renderTokenNotice();
    return;
  }
  clearPoll();
  banner = null;
  failedFixes = {};
  openSteps = new Set();
  lastScanStep = 0;
  pollFailures = 0;
  setStepState(1);
  $("progress-label").textContent = "";
  const hadResults = Boolean(currentResult) && !screens.results.hidden;
  showScreen("scanning");
  try {
    const data = await api("/api/scan", { method: "POST", body: "{}" });
    pollScan(data.scan_id, hadResults);
  } catch (err) {
    showErrorScreen(err && err.message, false, Boolean(err && err.authExpired));
  }
}

function pollScan(id, hadResults) {
  const tick = async () => {
    try {
      const res = await fetch("/api/scan/" + encodeURIComponent(id), { headers: authHeaders() });
      if (res.status === 401) {
        clearPoll();
        showErrorScreen("Guardian restarted while checking. Press Reload page to reconnect with a fresh session.", false, true);
        return;
      }
      if (!res.ok) throw new Error("poll failed");
      pollFailures = 0;
      const data = await res.json();
      if (data.status === "running") {
        if (data.progress) {
          const step = data.progress.step || 1;
          setStepState(step);
          if (data.progress.label && step > 1) $("progress-label").textContent = data.progress.label;
        }
        pollTimer = setTimeout(tick, 400);
      } else if (data.status === "done") {
        clearPoll();
        currentResult = data.result;
        await Promise.all([loadHistory(), loadWatch()]);
        renderAll();
        showScreen("results");
      } else {
        clearPoll();
        showErrorScreen(null, hadResults, false);
      }
    } catch {
      // Tolerate a few transient local connection hiccups before leaving results.
      pollFailures += 1;
      if (pollFailures < 5) {
        pollTimer = setTimeout(tick, 600);
        return;
      }
      clearPoll();
      showErrorScreen("Guardian stopped answering on this computer. If it restarted, reopen it from the tray icon; otherwise try Check again.", hadResults, true);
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

function buildDetails(rows, key) {
  const details = document.createElement("details");
  details.className = "tech";
  if (key && openTech.has(key)) details.open = true;
  const summary = document.createElement("summary");
  summary.appendChild(el("span", "Technical details"));
  summary.appendChild(svgIcon(ICONS.chevron, "chevron"));
  details.appendChild(summary);
  if (key) {
    summary.dataset.focusKey = "tech-summary:" + key;
    details.addEventListener("toggle", () => {
      if (details.open) openTech.add(key);
      else openTech.delete(key);
    });
  }
  const dl = document.createElement("dl");
  const seen = new Set();
  const add = (rowKey, value) => {
    if (seen.has(rowKey) || value == null || value === "") return;
    seen.add(rowKey);
    addTechRow(dl, rowKey, value);
  };
  rows.forEach(([rowKey, value]) => add(rowKey, value));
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

/* ---------- Banner ---------- */

function renderBanner() {
  const box = $("banner");
  box.replaceChildren();
  if (!banner) {
    box.hidden = true;
    return;
  }
  box.hidden = false;
  box.setAttribute("role", banner.tone === "error" ? "alert" : "status");
  box.className = "notice tone-" + (banner.tone || "success");
  box.appendChild(el("span", null, "notice-dot"));
  box.appendChild(el("p", banner.text, "notice-text"));
  const actions = el("div", null, "notice-actions");
  if (banner.actionId) {
    const undo = el("button", "Undo", "btn btn-secondary btn-sm");
    undo.type = "button";
    undo.dataset.focusKey = "undo-banner:" + banner.actionId;
    undo.disabled = pendingUndo.has(banner.actionId);
    undo.addEventListener("click", () => undoAction(banner.actionId));
    actions.appendChild(undo);
  }
  const dismiss = el("button", null, "btn btn-secondary btn-sm");
  dismiss.type = "button";
  dismiss.dataset.focusKey = "banner-dismiss";
  dismiss.setAttribute("aria-label", "Dismiss message");
  dismiss.appendChild(svgIcon(ICONS.close));
  dismiss.addEventListener("click", () => {
    banner = null;
    renderBanner();
  });
  actions.appendChild(dismiss);
  box.appendChild(actions);
}

/* ---------- Reading (status display) ---------- */

function numberWord(n) {
  const words = ["Zero", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten"];
  return n >= 0 && n < words.length ? words[n] : String(n);
}

function summaryLine(result, confirmed, suspected) {
  const exposures = result.exposures || [];
  const check = result.external_check || {};
  const dc = (result.summary || {}).device_count || 0;
  if (exposures.length) {
    const fixable = exposures.filter((e) => e.fixable).length;
    const manual = exposures.length - fixable;
    const lead = confirmed === 0 && suspected > 0 ? "Not double-checked from outside yet. " : "";
    if (manual === 0) {
      return lead + (fixable === 1 ? "Guardian can close this for you." : "Guardian can close these for you.");
    }
    if (fixable === 0) {
      return lead + (manual === 1 ? "One quick walk-through closes it." : "A quick walk-through closes each one.");
    }
    return `${lead}${fixable} can be closed for you · ${manual} ${plural(manual, "needs", "need")} a quick walk-through.`;
  }
  if (check.status === "checked") return "None of the openings we tested answered from outside. Keep watching can check again on a schedule.";
  if (check.status === "partial") return "Nothing we tested answered from the internet. Services marked Wi-Fi only are only reachable inside your Wi-Fi; see the note below for what wasn't covered.";
  if (check.status === "error") return "The outside check service could not be reached this time. Press Check again to retry.";
  if (dc === 0) return "Make sure you're connected to Wi-Fi and try again.";
  return "Only your local Wi-Fi was checked. The outside check is off or not set up (you can change it under Advanced).";
}

function reading(result) {
  const summary = result.summary || {};
  const dc = summary.device_count || 0;
  const exposures = result.exposures || [];
  const confirmed = exposures.filter((e) => e.status === "confirmed").length;
  const suspected = exposures.length - confirmed;
  const check = result.external_check || {};
  const time = formatTime(check.checked_at);
  const devices = `${dc} ${plural(dc, "device", "devices")} on your Wi-Fi`;

  if (confirmed > 0) {
    let subline = devices + (check.status === "checked" ? ` · checked from the internet${time ? " at " + time : ""}` : "");
    if (suspected > 0) subline += ` · and ${suspected} more to double-check.`;
    return {
      figure: String(confirmed),
      tone: "tone-problem",
      pill: "Needs attention",
      lamp: "lamp-orange",
      caption: confirmed === 1 ? "problem found" : "problems found",
      heading: `${numberWord(confirmed)} ${confirmed === 1 ? "thing is" : "things are"} open to the internet.`,
      subline,
      summary: summaryLine(result, confirmed, suspected),
    };
  }
  if (suspected > 0) {
    return {
      figure: String(suspected),
      tone: "tone-problem",
      pill: "Worth a look",
      lamp: "lamp-orange",
      caption: suspected === 1 ? "thing to double-check" : "things to double-check",
      heading: `${numberWord(suspected)} ${suspected === 1 ? "thing needs" : "things need"} a double-check.`,
      subline: `${devices} · not checked from outside`,
      summary: summaryLine(result, confirmed, suspected),
    };
  }
  if (check.status === "checked") {
    return {
      figure: "0",
      tone: "tone-clear",
      pill: "All clear",
      lamp: "lamp-green",
      caption: "open",
      heading: "None of the tested openings answer from outside.",
      subline: devices + (time ? ` · checked at ${time}` : ""),
      summary: summaryLine(result, confirmed, suspected),
    };
  }
  if (check.status === "partial") {
    return {
      figure: "0",
      tone: "",
      pill: "Outside check partial",
      lamp: "lamp-idle",
      caption: "answered from outside",
      heading: "None of the tested ports answered from outside.",
      subline: devices + (time ? ` · checked at ${time}` : ""),
      summary: summaryLine(result, confirmed, suspected),
    };
  }
  if (check.status === "error") {
    return {
      figure: String(dc),
      tone: "",
      pill: "Outside check failed",
      lamp: "lamp-orange",
      caption: dc === 1 ? "device" : "devices",
      heading: "The outside check could not finish.",
      subline: devices,
      summary: summaryLine(result, confirmed, suspected),
    };
  }
  if (dc === 0) {
    return {
      figure: "0",
      tone: "",
      pill: "No devices",
      lamp: "lamp-idle",
      caption: "found",
      heading: "No devices found.",
      subline: "Make sure you're connected to Wi-Fi and try again.",
      summary: summaryLine(result, confirmed, suspected),
    };
  }
  return {
    figure: String(dc),
    tone: "",
    pill: "Local check",
    lamp: "lamp-idle",
    caption: dc === 1 ? "device" : "devices",
    heading: `${dc} ${dc === 1 ? "device is" : "devices are"} on your Wi-Fi.`,
    subline: "The outside check did not run this time.",
    summary: summaryLine(result, confirmed, suspected),
  };
}

function renderStatus() {
  const result = currentResult;
  const r = reading(result);
  const figure = $("status-figure");
  const previous = figure.textContent;
  const changed = previous !== r.figure;
  figure.classList.remove("tone-problem", "tone-clear");
  if (r.tone) figure.classList.add(r.tone);
  if (changed) {
    figure.textContent = r.figure;
    figure.classList.remove("is-ticking");
    void figure.offsetWidth;
    figure.classList.add("is-ticking");
  }
  $("status-figure-caption").textContent = r.caption;
  $("results-heading").textContent = r.heading;
  $("results-subline").textContent = r.subline;
  $("results-summary").textContent = r.summary;
  $("status-lamp").className = "lamp " + r.lamp;
  $("status-label").textContent = r.pill;
  $("status-pill").className = "status-pill " + (r.tone || "tone-idle");

  const summary = result.summary || {};
  const check = result.external_check || {};
  $("stat-devices").textContent = String(summary.device_count || 0);
  $("stat-outside").textContent = check.status === "checked" ? "Done" : check.status === "partial" ? "Partly done" : check.status === "error" ? "Failed" : "Off";
  const rescan = $("rescan-btn");
  if (rescan) rescan.disabled = bulkFixing || pendingFix.size > 0;
  $("stat-watch").textContent = watchStatus.running ? "On" : "Off";
  $("devices-count").textContent = `${summary.device_count || 0} ${plural(summary.device_count || 0, "device", "devices")}`;
  const fixableCount = (result.exposures || []).filter((e) => e.fixable).length;
  const fixAll = $("fix-all-btn");
  if (fixAll) {
    fixAll.dataset.focusKey = "fix-all";
    fixAll.hidden = fixableCount < 2;
    fixAll.disabled = bulkFixing || pendingFix.size > 0;
  }
}

/* ---------- Findings ---------- */

function severityInfo(severity) {
  if (severity === "high") return { text: "Needs attention", cls: "finding-kicker", icon: "" };
  if (severity === "medium") return { text: "Worth a look", cls: "finding-kicker sev-medium", icon: " sev-medium" };
  return { text: "Info", cls: "finding-kicker sev-low", icon: " sev-low" };
}

function buildFinding(exp) {
  const card = el("article", null, "finding");
  card.dataset.id = exp.id;
  const sev = severityInfo(exp.severity);
  const confirmed = exp.status === "confirmed";

  const top = el("div", null, "finding-top");

  const badges = el("div", null, "finding-badges");
  badges.appendChild(el("span", sev.text, sev.cls));
  const status = el("p", null, "finding-status");
  status.appendChild(el("span", null, "lamp lamp-orange"));
  status.appendChild(el("span", confirmed ? "Checked from the internet" : "Not double-checked from outside"));
  badges.appendChild(status);
  top.appendChild(badges);

  const head = el("div", null, "finding-head");
  head.appendChild(iconTile(findingIcon(exp), "finding-icon" + sev.icon));
  const headText = el("div", null, "finding-headtext");
  headText.appendChild(el("h4", exp.title || "Something can be seen from the internet", "finding-title"));

  if (exp.device_name && exp.device_name !== "Unknown device") {
    headText.appendChild(el("p", exp.device_name, "finding-meta"));
  }

  head.appendChild(headText);
  top.appendChild(head);

  if (exp.why) top.appendChild(el("p", exp.why, "finding-why"));
  card.appendChild(top);

  const bottom = el("div", null, "finding-bottom");

  const steps = Array.isArray(exp.steps) ? exp.steps : [];
  const stepsWell = el("div", null, "steps-well");
  stepsWell.hidden = !openSteps.has(exp.id);
  stepsWell.appendChild(el("h4", "How to close it yourself"));
  const ol = document.createElement("ol");
  steps.forEach((step) => ol.appendChild(el("li", step)));
  stepsWell.appendChild(ol);

  const actions = el("div", null, "key-row");
  if (exp.fixable) {
    const fix = el("button", pendingFix.has(exp.id) ? "Closing it…" : "Fix it for me", "btn btn-primary btn-sm");
    fix.type = "button";
    fix.dataset.focusKey = "fix:" + exp.id;
    fix.dataset.findingId = exp.id;
    fix.disabled = pendingFix.size > 0 || bulkFixing;
    fix.addEventListener("click", () => fixExposure(exp.id));
    actions.appendChild(fix);
  }
  if (steps.length) {
    const toggle = el("button", "Show me how", "btn btn-secondary btn-sm");
    toggle.type = "button";
    toggle.dataset.focusKey = "steps:" + exp.id;
    toggle.dataset.findingId = exp.id;
    toggle.setAttribute("aria-expanded", String(openSteps.has(exp.id)));
    toggle.addEventListener("click", () => {
      if (openSteps.has(exp.id)) openSteps.delete(exp.id);
      else openSteps.add(exp.id);
      stepsWell.hidden = !openSteps.has(exp.id);
      toggle.setAttribute("aria-expanded", String(openSteps.has(exp.id)));
    });
    actions.appendChild(toggle);
  }
  if (!exp.fixable) {
    const gateway = routerHost(currentResult && currentResult.network && currentResult.network.gateway);
    if (gateway) {
      const openRouter = el("a", "Open router settings", "btn btn-secondary btn-sm");
      openRouter.href = `http://${gateway}`;
      openRouter.target = "_blank";
      openRouter.rel = "noopener noreferrer";
      openRouter.dataset.focusKey = "router:" + exp.id;
      openRouter.dataset.findingId = exp.id;
      openRouter.setAttribute("aria-label", "Open router settings in a new tab");
      openRouter.addEventListener("click", (event) => {
        if (!desktopState.desktop) return;
        event.preventDefault();
        openRouterSettings();
      });
      actions.appendChild(openRouter);
    }
    const recheck = el("button", "I closed it, check again", "btn btn-secondary btn-sm");
    recheck.type = "button";
    recheck.dataset.focusKey = "recheck:" + exp.id;
    recheck.dataset.findingId = exp.id;
    recheck.disabled = pendingFix.size > 0 || bulkFixing;
    recheck.addEventListener("click", startScan);
    actions.appendChild(recheck);
  }
  bottom.appendChild(actions);

  if (failedFixes[exp.id]) {
    const err = el("p", failedFixes[exp.id], "fix-error");
    err.setAttribute("role", "alert");
    bottom.appendChild(err);
  }
  if (steps.length) bottom.appendChild(stepsWell);

  const rows = [];
  if (exp.external_port != null) rows.push(["External port", `${exp.external_port}/${exp.protocol || "tcp"}`]);
  if (exp.device_ip) rows.push(["Inside address", `${exp.device_ip}:${exp.internal_port}`]);
  rows.push(["Device", exp.device_name]);
  rows.push(["Service", exp.plain_service || exp.service_name]);
  rows.push(["Evidence", exp.evidence]);
  appendTechRows(rows, exp.tech);
  bottom.appendChild(buildDetails(rows, "exp:" + exp.id));

  card.appendChild(bottom);
  return card;
}

function renderExposures() {
  const list = $("exposure-list");
  const note = $("internet-note");
  const count = $("findings-count");
  list.replaceChildren();
  list.classList.remove("is-single");
  note.hidden = true;
  note.textContent = "";
  const result = currentResult;
  const exposures = result.exposures || [];
  const check = result.external_check || {};
  count.textContent = exposures.length ? `${exposures.length} to review` : check.status === "checked" ? "All clear" : check.status === "partial" ? "Partly checked" : "Not checked";

  if (exposures.length) {
    if (exposures.length === 1) list.classList.add("is-single");
    exposures.forEach((exp) => list.appendChild(buildFinding(exp)));
    if (check.note) {
      note.hidden = false;
      note.textContent = check.note;
    }
    return;
  }
  if (check.status === "checked") {
    list.classList.add("is-single");
    const clear = el("div", null, "all-clear");
    clear.appendChild(svgIcon(ICONS.check));
    clear.appendChild(el("span", "None of the tested openings answer from outside. Keep watching can check again on a schedule."));
    list.appendChild(clear);
    if (check.note) {
      note.hidden = false;
      note.textContent = check.note;
    }
    return;
  }
  note.hidden = false;
  note.textContent = check.note || (check.status === "not_configured" ? "The outside check is off, so Guardian could only check inside your Wi-Fi." : "We couldn't check from outside this time. Press Check again to retry.");
}

/* ---------- Desktop integration ---------- */

function renderDesktop() {
  const row = $("autostart-row");
  const toggle = $("autostart-toggle");
  if (!row || !toggle) return;
  const show = Boolean(desktopState.autostart_available);
  row.hidden = !show;
  if (show) {
    toggle.checked = Boolean(desktopState.autostart_enabled);
    toggle.disabled = autostartBusy;
  }
}

async function loadDesktop() {
  try {
    const data = await api("/api/desktop");
    if (data && typeof data === "object") {
      desktopState = Object.assign({}, desktopState, data);
      renderDesktop();
    }
  } catch {
    // Keep the row hidden outside the desktop shell.
  }
}

async function toggleAutostart(enabled) {
  if (autostartBusy) return;
  autostartBusy = true;
  renderDesktop();
  try {
    const data = await api("/api/autostart", { method: "POST", body: JSON.stringify({ enabled }) });
    if (data && typeof data === "object") desktopState = Object.assign({}, desktopState, data);
    banner = null;
  } catch (err) {
    desktopState.autostart_enabled = !enabled;
    banner = { tone: "error", text: err.message };
  }
  autostartBusy = false;
  renderDesktop();
  renderBanner();
}

/* ---------- Watch settings ---------- */

function renderSettings() {
  const cadence = $("watch-cadence");
  if (cadence) {
    const seconds = Number(settingsState.watch_interval_seconds) || 900;
    const value = String(seconds);
    const dynamic = cadence.querySelector('option[data-dynamic="true"]');
    const hasFixed = Array.from(cadence.options).some((opt) => opt.dataset.dynamic !== "true" && opt.value === value);
    if (hasFixed) {
      if (dynamic) dynamic.remove();
    } else if (!dynamic || dynamic.value !== value) {
      if (dynamic) dynamic.remove();
      const opt = document.createElement("option");
      opt.value = value;
      opt.dataset.dynamic = "true";
      opt.textContent = `Every ${intervalText(seconds)}`;
      cadence.appendChild(opt);
    }
    cadence.value = value;
    cadence.disabled = settingsBusy;
  }
  const desktopToggle = $("desktop-notify-toggle");
  if (desktopToggle) {
    desktopToggle.checked = Boolean(settingsState.desktop_notifications);
    desktopToggle.disabled = settingsBusy;
  }
  const outsideToggle = $("outside-check-toggle");
  if (outsideToggle) {
    outsideToggle.checked = settingsState.outside_check_enabled !== false;
    outsideToggle.disabled = settingsBusy;
  }
  const probeInput = $("probe-url-input");
  if (probeInput) {
    if (!dirtyFields.probe_url) probeInput.value = settingsState.probe_url || "";
    probeInput.disabled = settingsBusy;
  }
  const notifyInput = $("notify-url-input");
  if (notifyInput) {
    if (!dirtyFields.notify_url) notifyInput.value = settingsState.notify_url || "";
    notifyInput.disabled = settingsBusy;
  }
}

function showSettingsError(text) {
  const box = $("settings-error");
  if (!box) return;
  box.hidden = !text;
  box.textContent = text || "";
}

function saveSettings(patch) {
  // Queue patches in order so a fast second click is never dropped or
  // reverted by an earlier save completing out of order.
  const run = settingsQueue.then(() => doSaveSettings(patch));
  settingsQueue = run.then(() => undefined, () => undefined);
  return run;
}

async function doSaveSettings(patch) {
  settingsBusy = true;
  renderSettings();
  const before = Object.assign({}, settingsState);
  settingsState = Object.assign({}, settingsState, patch);
  let ok = false;
  try {
    const data = await api("/api/settings", { method: "POST", body: JSON.stringify(patch) });
    if (data && typeof data === "object") settingsState = Object.assign({}, settingsState, data);
    for (const key of Object.keys(patch)) dirtyFields[key] = false;
    showSettingsError("");
    banner = null;
    ok = true;
  } catch (err) {
    for (const key of Object.keys(patch)) {
      // Restore toggles/selects, but keep the user's typed URL text intact.
      if (key === "probe_url" || key === "notify_url") {
        dirtyFields[key] = true;
      } else if (Object.prototype.hasOwnProperty.call(before, key)) {
        settingsState[key] = before[key];
      }
    }
    showSettingsError(err.message || "Could not save that setting. Try again.");
  }
  settingsBusy = false;
  renderBanner();
  renderSettings();
  if (currentResult && !screens.results.hidden) renderStatus();
  return ok;
}

/* ---------- Watch mode + alerts ---------- */

function renderWatch() {
  const toggle = $("watch-toggle");
  toggle.checked = Boolean(watchStatus.running);
  toggle.disabled = watchBusy;
  const status = $("watch-status");
  const last = formatTime(watchStatus.last_checked);
  if (watchStatus.running) {
    let text = `Watching every ${intervalText(watchStatus.interval_seconds)}.`;
    if (last) text += ` Last check ${last}.`;
    const next = formatTime(watchStatus.next_check);
    if (next) text += ` Next check ${next}.`;
    status.textContent = text;
  } else {
    status.textContent = "Not watching." + (last ? ` Last check ${last}.` : "");
  }
  const chip = $("watch-chip");
  chip.hidden = !watchStatus.running;
  if (watchStatus.running) $("watch-chip-text").textContent = "Watching";
  if ($("stat-watch")) $("stat-watch").textContent = watchStatus.running ? "On" : "Off";
}

function renderAlerts() {
  const section = $("alerts-section");
  const list = $("alert-list");
  list.replaceChildren();
  const notes = Array.isArray(watchStatus.notifications) ? watchStatus.notifications : [];
  $("alerts-count").textContent = notes.length ? String(notes.length) : "";
  if (!notes.length) {
    section.hidden = true;
    syncActivityStack();
    return;
  }
  section.hidden = false;
  const visible = alertsExpanded ? notes : notes.slice(0, LOG_VISIBLE_LIMIT);
  visible.forEach((note) => {
    const item = el("li", null, "log-item");
    let lamp = "lamp-idle";
    if (note.tone === "success") lamp = "lamp-green";
    else if (note.tone === "warning" || note.tone === "danger") lamp = "lamp-orange";
    item.appendChild(el("span", null, "lamp " + lamp));
    const copy = el("div", null, "log-copy");
    copy.appendChild(el("p", note.title || "Alert", "log-title"));
    const when = formatTime(note.at);
    copy.appendChild(el("p", (note.message || "") + (when ? " · " + when : ""), "log-detail"));
    item.appendChild(copy);
    list.appendChild(item);
  });
  if (notes.length > LOG_VISIBLE_LIMIT) {
    const more = el("li", null, "log-more");
    const toggle = el("button", alertsExpanded ? "Show fewer" : "Show older", "btn btn-secondary btn-sm");
    toggle.type = "button";
    toggle.setAttribute("aria-expanded", String(alertsExpanded));
    toggle.addEventListener("click", () => {
      alertsExpanded = !alertsExpanded;
      renderAlerts();
      const next = $("alert-list").querySelector(".log-more button");
      if (next) next.focus({ preventScroll: true });
    });
    more.appendChild(toggle);
    list.appendChild(more);
  }
  syncActivityStack();
}

async function loadWatch() {
  try {
    const data = await api("/api/watch");
    if (data && typeof data === "object") {
      watchStatus = Object.assign({}, watchStatus, data);
      if (!Array.isArray(watchStatus.notifications)) watchStatus.notifications = [];
    }
  } catch {
    // keep the previous status
  }
}

async function toggleWatch(enabled) {
  if (watchBusy) return;
  watchBusy = true;
  renderWatch();
  try {
    const data = await api(enabled ? "/api/watch/start" : "/api/watch/stop", { method: "POST", body: "{}" });
    if (data && typeof data === "object") {
      watchStatus = Object.assign({}, watchStatus, data);
      if (!Array.isArray(watchStatus.notifications)) watchStatus.notifications = [];
    }
    banner = null;
  } catch (err) {
    banner = { tone: "error", text: err.message };
  }
  watchBusy = false;
  renderBanner();
  renderWatch();
  renderAlerts();
  if (currentResult) renderStatus();
}

async function pollWatch() {
  if (watchPolling || document.hidden || !TOKEN) return;
  watchPolling = true;
  try {
    const previous = watchStatus.last_checked;
    const data = await api("/api/watch");
    if (data && typeof data === "object") {
      watchStatus = Object.assign({}, watchStatus, data);
      if (!Array.isArray(watchStatus.notifications)) watchStatus.notifications = [];
      if (watchStatus.last_checked && watchStatus.last_checked !== previous && screens.results && !screens.results.hidden) {
        const [last, hist] = await Promise.all([api("/api/last").catch(() => null), api("/api/history").catch(() => null)]);
        if (last && (last.summary || last.devices)) currentResult = last;
        if (hist && Array.isArray(hist.actions)) historyActions = hist.actions;
        renderAll();
      } else {
        renderWatch();
        renderAlerts();
      }
    }
  } catch {
    // ignore transient poll failures
  }
  watchPolling = false;
}

/* ---------- History ---------- */

function buildHistoryItem(action) {
  const item = el("div", null, "log-item");
  let lamp = "lamp-green";
  if (action.status === "undone") lamp = "lamp-idle";
  else if (action.status === "failed" || action.status === "unverified") lamp = "lamp-orange";
  item.appendChild(el("span", null, "lamp " + lamp));
  const copy = el("div", null, "log-copy");
  copy.appendChild(el("p", action.title || "Change", "log-title"));
  const when = formatTime(action.undone_at || action.at);
  copy.appendChild(el("p", (action.detail || "") + (when ? " · " + when : ""), "log-detail"));
  item.appendChild(copy);
  const canUndo = action.status !== "undone" && (action.status === "fixed" || action.status === "unverified" || action.deleted === true);
  if (canUndo) {
    const undo = el("button", "Undo", "btn btn-secondary btn-sm");
    undo.type = "button";
    undo.dataset.focusKey = "undo-history:" + action.id;
    undo.disabled = pendingUndo.has(action.id);
    undo.addEventListener("click", () => undoAction(action.id));
    item.appendChild(undo);
  }
  return item;
}

function renderHistoryList(listEl, onRender) {
  listEl.replaceChildren();
  const visible = historyExpanded ? historyActions : historyActions.slice(0, LOG_VISIBLE_LIMIT);
  visible.forEach((action) => listEl.appendChild(buildHistoryItem(action)));
  if (historyActions.length > LOG_VISIBLE_LIMIT) {
    const more = el("div", null, "log-more");
    const toggle = el("button", historyExpanded ? "Show fewer" : "Show older", "btn btn-secondary btn-sm");
    toggle.type = "button";
    toggle.setAttribute("aria-expanded", String(historyExpanded));
    toggle.addEventListener("click", () => {
      historyExpanded = !historyExpanded;
      onRender();
    });
    more.appendChild(toggle);
    listEl.appendChild(more);
  }
}

function renderHistory() {
  const section = $("history-section");
  if (!section) return;
  const onResults = screens.results && !screens.results.hidden;
  $("history-count").textContent = historyActions.length ? String(historyActions.length) : "";
  if (!historyActions.length || !onResults) {
    section.hidden = true;
    syncActivityStack();
    return;
  }
  section.hidden = false;
  renderHistoryList($("history-list"), renderHistory);
  syncActivityStack();
}

function renderWelcomeHistory() {
  const section = $("welcome-history");
  if (!section) return;
  const onWelcome = screens.welcome && !screens.welcome.hidden;
  $("welcome-history-count").textContent = historyActions.length ? String(historyActions.length) : "";
  if (!historyActions.length || !onWelcome) {
    section.hidden = true;
    return;
  }
  section.hidden = false;
  renderHistoryList($("welcome-history-list"), renderWelcomeHistory);
}

/* ---------- Devices ---------- */

function openRouterSettings() {
  api("/api/open-router", { method: "POST", body: "{}" }).catch((err) => {
    banner = { tone: "error", text: (err && err.message) || "Could not open router settings in your browser. Try again." };
    renderBanner();
  });
}

function deviceDisplayName(device) {
  const raw = device.name || "";
  if (!raw || raw === "Unknown device") {
    return device.vendor ? `${device.vendor} device` : "Other Wi-Fi device";
  }
  return raw;
}

function exposureMatchesService(e, device, service) {
  if (e.device_ip !== device.ip) return false;
  const sProto = (service.protocol || "tcp").toLowerCase();
  const eProto = (e.protocol || "tcp").toLowerCase();
  if (eProto !== sProto) return false;
  if (e.internal_port != null) return e.internal_port === service.port;
  return e.external_port === service.port;
}

function findExposureForService(device, service) {
  const exposures = (currentResult && currentResult.exposures) || [];
  return exposures.find((e) => e.status === "confirmed" && exposureMatchesService(e, device, service)) || null;
}

function findSuspectedForService(device, service) {
  const exposures = (currentResult && currentResult.exposures) || [];
  return exposures.find((e) => e.status === "suspected" && exposureMatchesService(e, device, service)) || null;
}

function buildService(device, service) {
  const block = el("div", null, "service");
  const head = el("div", null, "service-head");
  head.appendChild(el("h5", service.plain_title || "Something is running", "service-title"));
  const exposed = Boolean(findExposureForService(device, service));
  const suspected = !exposed && Boolean(findSuspectedForService(device, service));
  let tagText = "Info";
  let tagClass = "tag";
  if (exposed) {
    tagText = "Open from internet";
    tagClass = "tag tag-risky";
  } else if (suspected) {
    tagText = "Unconfirmed";
    tagClass = "tag";
  } else if (service.category === "ai") {
    tagText = "AI service";
    tagClass = "tag tag-local";
  } else if (service.category === "risky") {
    const check0 = (currentResult && currentResult.external_check) || {};
    const tested0 = Array.isArray(check0.checked_ports) && check0.checked_ports.includes(service.port) && check0.status !== "error" && check0.status !== "not_configured";
    tagText = tested0 ? "Wi-Fi only" : "On Wi-Fi";
    tagClass = "tag tag-local";
  }
  head.appendChild(el("span", tagText, tagClass));
  block.appendChild(head);
  if (service.why) block.appendChild(el("p", service.why, "service-why"));

  if (service.category === "ai" || service.category === "risky") {
    const check = (currentResult && currentResult.external_check) || {};
    const testedPorts = Array.isArray(check.checked_ports) ? check.checked_ports : [];
    const testedOutside = testedPorts.includes(service.port) && check.status !== "error" && check.status !== "not_configured";
    let whereText;
    if (exposed) {
      whereText = "This service answered from the internet. Use the card above to close it or follow the steps.";
    } else if (suspected) {
      whereText = "Your router lists a rule that may point here, but the outside check has not confirmed whether the internet can reach it. See the card above.";
    } else if (testedOutside) {
      whereText = "Outside check tested this service from the internet and it did not answer. Only devices on your Wi-Fi can reach it right now.";
    } else {
      whereText = "It answers inside your Wi-Fi. Whether the internet can reach it was not fully confirmed this time.";
    }
    block.appendChild(el("p", whereText, "service-where " + (exposed ? "open-internet" : "local-only")));
    if (!exposed && !suspected && device.kind === "router" && service.category === "risky") {
      const actions = el("div", null, "service-actions");
      const openRouter = el("button", "Open router settings", "btn btn-secondary btn-sm");
      openRouter.type = "button";
      openRouter.dataset.focusKey = "router-svc:" + device.ip + ":" + service.port;
      openRouter.addEventListener("click", openRouterSettings);
      actions.appendChild(openRouter);
      block.appendChild(actions);
    }
  }

  const rows = [];
  const address = device.mac ? `${device.ip || ""} (${device.mac})` : device.ip;
  rows.push(["Address", address]);
  if (service.port != null) rows.push(["Port", `${service.port}/${service.protocol || "tcp"}`]);
  rows.push(["Evidence", service.evidence]);
  appendTechRows(rows, service.tech);
  block.appendChild(buildDetails(rows, "svc:" + (device.ip || device.id || "dev") + ":" + (service.port || 0) + ":" + (service.name || "s")));
  return block;
}

function buildDeviceRow(device) {
  const row = el("article", null, "device");
  const head = el("div", null, "device-head");
  const icon = Object.hasOwn(ICONS, device.kind) ? ICONS[device.kind] : ICONS.unknown;
  head.appendChild(iconTile(icon, "device-icon"));
  head.appendChild(el("h4", deviceDisplayName(device), "device-name"));
  if (device.is_self) head.appendChild(el("span", "This device", "tag"));
  row.appendChild(head);
  const services = device.services || [];
  if (!services.length) {
    row.appendChild(el("p", "Guardian didn't find anything running on it.", "device-empty"));
  } else {
    services.forEach((service) => row.appendChild(buildService(device, service)));
  }
  return row;
}

function renderDevices() {
  const list = $("device-list");
  list.replaceChildren();
  const devices = currentResult.devices || [];
  if (!devices.length) {
    list.appendChild(el("p", "We couldn't find other devices. Make sure you're connected to Wi-Fi.", "device-empty"));
    return;
  }
  const quiet = [];
  const featured = [];
  devices.forEach((device) => {
    const services = device.services || [];
    if (device.kind === "unknown" && services.length === 0) quiet.push(device);
    else featured.push(device);
  });
  featured.forEach((device) => list.appendChild(buildDeviceRow(device)));

  if (quiet.length) {
    const details = document.createElement("details");
    details.className = "quiet-devices";
    const summary = document.createElement("summary");
    summary.dataset.focusKey = "quiet-devices-summary";
    const label = quiet.length === 1 ? "1 other Wi-Fi device: nothing open on it" : `${quiet.length} other Wi-Fi devices: nothing open on them`;
    summary.appendChild(el("span", label));
    summary.appendChild(svgIcon(ICONS.chevron, "chevron"));
    details.appendChild(summary);

    const body = el("div", null, "quiet-body");
    body.appendChild(el("p", "These gadgets are connected to your Wi-Fi but did not share a name. Phones, tablets and smart home plugs show up like this for privacy. This is normal and not an alert.", "quiet-note"));
    quiet.forEach((device) => {
      const item = el("div", null, "quiet-item");
      const top = el("div", null, "service-head");
      top.appendChild(el("span", deviceDisplayName(device), "quiet-item-name"));
      top.appendChild(el("span", "Nothing open", "tag tag-local"));
      item.appendChild(top);
      const rows = [];
      rows.push(["Address", device.mac ? `${device.ip || ""} (${device.mac})` : device.ip]);
      rows.push(["Name reason", "No name shared on Wi-Fi"]);
      appendTechRows(rows, device.tech);
      item.appendChild(buildDetails(rows, "quiet:" + (device.ip || device.id || "d")));
      body.appendChild(item);
    });
    details.appendChild(body);
    list.appendChild(details);
  }
}

/* ---------- Render all + actions ---------- */

function captureFocus() {
  const active = document.activeElement;
  if (!active || active === document.body) return null;
  const key = active.dataset ? active.dataset.focusKey : "";
  if (!key) return null;
  const fixes = Array.from(document.querySelectorAll('[data-focus-key^="fix:"]'));
  return {
    key,
    findingId: active.dataset.findingId || "",
    fixIndex: fixes.indexOf(active),
  };
}

function restoreFocus(target) {
  if (!target) return;
  const nodes = Array.from(document.querySelectorAll("[data-focus-key]"));
  let node = nodes.find((n) => n.dataset.focusKey === target.key);
  if (node && !node.disabled) {
    node.focus({ preventScroll: true });
    return;
  }
  if (target.findingId) {
    node = nodes.find((n) => n.dataset.focusKey === "steps:" + target.findingId);
    if (node && !node.disabled) {
      node.focus({ preventScroll: true });
      return;
    }
    const fixes = nodes.filter((n) => n.dataset.focusKey.startsWith("fix:") && !n.disabled);
    if (fixes.length) {
      const index = Math.max(0, Math.min(target.fixIndex, fixes.length - 1));
      fixes[index].focus({ preventScroll: true });
      return;
    }
  }
  if (target.key.startsWith("undo")) {
    node = nodes.find((n) => n.dataset.focusKey.startsWith("undo") && !n.disabled);
    if (node) {
      node.focus({ preventScroll: true });
      return;
    }
  }
  node = $("rescan-btn");
  if (node && !node.disabled) {
    node.focus({ preventScroll: true });
    return;
  }
  const heading = $("results-heading");
  if (heading) heading.focus({ preventScroll: true });
}

function renderAll() {
  if (!currentResult) return;
  const focus = captureFocus();
  renderBanner();
  renderStatus();
  renderExposures();
  renderWatch();
  renderAlerts();
  renderHistory();
  renderDevices();
  syncActivityStack();
  restoreFocus(focus);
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
  if (pendingFix.has(exposureId)) return "skipped";
  pendingFix.add(exposureId);
  delete failedFixes[exposureId];
  if (currentResult) renderAll();
  try {
    const data = await api("/api/fix", {
      method: "POST",
      body: JSON.stringify({ exposure_id: exposureId }),
    });
    if (data.result) currentResult = data.result;
    await Promise.all([loadHistory(), loadWatch()]);
    const action = data.action || {};
    if (action.status === "fixed" || action.status === "unverified") {
      banner = {
        tone: action.status === "fixed" && action.verified !== false ? "success" : "warning",
        text: action.title + ". " + action.detail,
        actionId: action.id,
      };
      return action.status === "fixed" ? "fixed" : "unverified";
    }
    const message = action.detail || "The router did not accept the change. You can close it by hand with the steps below.";
    failedFixes[exposureId] = message;
    openSteps.add(exposureId);
    banner = { tone: "error", text: action.title ? action.title + ". " + message : message, actionId: action.deleted ? action.id : undefined };
    return "failed";
  } catch (err) {
    failedFixes[exposureId] = err.message;
    openSteps.add(exposureId);
    banner = { tone: "error", text: err.message };
    return "failed";
  } finally {
    pendingFix.delete(exposureId);
    if (currentResult && (!screens.results.hidden || pendingFix.size > 0)) renderAll();
    renderBanner();
    renderHistory();
    renderWelcomeHistory();
  }
}

async function fixAllFixable() {
  if (bulkFixing || !currentResult) return;
  const ids = (currentResult.exposures || [])
    .filter((e) => e.fixable && !pendingFix.has(e.id))
    .map((e) => e.id);
  if (ids.length < 2) return;
  bulkFixing = true;
  renderAll();
  const outcomes = [];
  try {
    for (const id of ids) {
      const stillFixable = (currentResult.exposures || []).some((e) => e.id === id && e.fixable);
      if (!stillFixable) continue;
      outcomes.push(await fixExposure(id));
    }
  } finally {
    bulkFixing = false;
  }
  const verifiedClosed = outcomes.filter((s) => s === "fixed").length;
  const unverifiedClosed = outcomes.filter((s) => s === "unverified").length;
  const failed = outcomes.length - verifiedClosed - unverifiedClosed;
  if (failed === 0 && unverifiedClosed === 0) {
    banner = {
      tone: "success",
      text: `Guardian closed and double-checked all ${verifiedClosed} ${plural(verifiedClosed, "opening", "openings")}.`,
    };
  } else if (failed === 0 && unverifiedClosed > 0) {
    banner = {
      tone: "warning",
      text: `Guardian removed ${unverifiedClosed + verifiedClosed} router rules, but ${unverifiedClosed} could not be double-checked from outside. Check Undo in What I did if needed.`,
    };
  } else if (verifiedClosed + unverifiedClosed > 0) {
    banner = {
      tone: "warning",
      text: `Guardian closed ${verifiedClosed + unverifiedClosed} of ${outcomes.length} openings (${unverifiedClosed} not double-checked). ${failed} ${plural(failed, "needs", "need")} a quick walk-through below.`,
    };
  } else {
    banner = {
      tone: "error",
      text: `Guardian couldn't close those this time. The steps below show how to close ${plural(failed, "it", "them")} by hand.`,
    };
  }
  renderAll();
}

async function undoAction(actionId) {
  if (!actionId || pendingUndo.has(actionId)) return;
  pendingUndo.add(actionId);
  if (currentResult) renderAll();
  renderWelcomeHistory();
  try {
    const data = await api("/api/undo", {
      method: "POST",
      body: JSON.stringify({ action_id: actionId }),
    });
    if (data.result) currentResult = data.result;
    await Promise.all([loadHistory(), loadWatch()]);
    const action = data.action || {};
    banner = { tone: "success", text: (action.title || "Put back") + ". " + (action.detail || "") };
  } catch (err) {
    banner = { tone: "error", text: err.message };
  } finally {
    pendingUndo.delete(actionId);
    if (currentResult) renderAll();
    renderBanner();
    renderHistory();
    renderWelcomeHistory();
  }
}

/* ---------- Wiring ---------- */

$("consent").addEventListener("change", (event) => {
  $("start-btn").disabled = !event.target.checked;
});
$("start-btn").addEventListener("click", startScan);
$("rescan-btn").addEventListener("click", startScan);
$("fix-all-btn").addEventListener("click", fixAllFixable);
$("retry-btn").addEventListener("click", startScan);
$("feedback-link").addEventListener("click", (event) => {
  event.preventDefault();
  const url = event.currentTarget.getAttribute("href");
  api("/api/open-link", { method: "POST", body: JSON.stringify({ url }) }).catch((err) => {
    banner = { tone: "error", text: (err && err.message) || "Could not open your browser. Visit github.com/outlander420/guardian/discussions/1" };
    renderBanner();
  });
});
$("back-to-results-btn").addEventListener("click", () => {
  if (currentResult) {
    renderAll();
    showScreen("results");
  }
});
$("reload-btn").addEventListener("click", () => location.reload());
$("watch-toggle").addEventListener("change", (event) => {
  toggleWatch(event.target.checked);
});
$("watch-cadence").addEventListener("change", async (event) => {
  const seconds = Number(event.target.value);
  if (!Number.isFinite(seconds) || seconds <= 0) return;
  const ok = await saveSettings({ watch_interval_seconds: Math.round(seconds) });
  if (ok && watchStatus.running) {
    await loadWatch();
    renderWatch();
    renderAlerts();
  }
});
$("desktop-notify-toggle").addEventListener("change", (event) => {
  saveSettings({ desktop_notifications: event.target.checked });
});
$("outside-check-toggle").addEventListener("change", (event) => {
  saveSettings({ outside_check_enabled: event.target.checked });
});
$("probe-url-input").addEventListener("input", () => {
  dirtyFields.probe_url = true;
});
$("probe-url-input").addEventListener("change", (event) => {
  dirtyFields.probe_url = true;
  saveSettings({ probe_url: event.target.value.trim() });
});
$("probe-url-input").addEventListener("keydown", (event) => {
  if (event.key === "Enter") {
    event.preventDefault();
    event.target.blur();
  }
});
$("notify-url-input").addEventListener("input", () => {
  dirtyFields.notify_url = true;
});
$("notify-url-input").addEventListener("change", (event) => {
  dirtyFields.notify_url = true;
  saveSettings({ notify_url: event.target.value.trim() });
});
$("notify-url-input").addEventListener("keydown", (event) => {
  if (event.key === "Enter") {
    event.preventDefault();
    event.target.blur();
  }
});
$("autostart-toggle").addEventListener("change", (event) => {
  toggleAutostart(event.target.checked);
});

initSteps();
setStepState(1);

(async function loadInitial() {
  renderTokenNotice();
  if (!TOKEN) {
    renderSettings();
    renderHistory();
    renderWelcomeHistory();
    return;
  }
  try {
    const [last, hist, watch, desktop, settingsData] = await Promise.all([
      api("/api/last").catch(() => null),
      api("/api/history").catch(() => ({ actions: [] })),
      api("/api/watch").catch(() => null),
      api("/api/desktop").catch(() => null),
      api("/api/settings").catch(() => null),
    ]);
    historyActions = hist && Array.isArray(hist.actions) ? hist.actions : [];
    if (watch && typeof watch === "object") {
      watchStatus = Object.assign({}, watchStatus, watch);
      if (!Array.isArray(watchStatus.notifications)) watchStatus.notifications = [];
    }
    if (desktop && typeof desktop === "object") {
      desktopState = Object.assign({}, desktopState, desktop);
      renderDesktop();
    }
    if (settingsData && typeof settingsData === "object") {
      settingsState = Object.assign({}, settingsState, settingsData);
    }
    renderSettings();
    renderWatch();
    renderWelcomeHistory();
    if (!settingsData && !watch) {
      showErrorScreen("Guardian restarted and this page has an old session. Press Reload page, or reopen Guardian from the tray icon.", false, true);
      return;
    }
    if (last && (last.summary || last.devices)) {
      currentResult = last;
      renderAll();
      showScreen("results");
    }
  } catch {
    // Stay on the welcome screen.
  }
})();

document.addEventListener("visibilitychange", () => {
  if (!document.hidden && watchStatus.running) pollWatch();
});

watchTimer = setInterval(pollWatch, 4000);
