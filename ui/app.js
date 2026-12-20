const tokenEl = document.querySelector('meta[name="guardian-token"]');
const TOKEN = tokenEl ? tokenEl.getAttribute("content") || "" : "";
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
let pollTimer = null;

function showScreen(name) {
  Object.entries(screens).forEach(([key, el]) => {
    el.hidden = key !== name;
  });
  const heading = headings[name];
  if (heading) heading.focus({ preventScroll: false });
}

function el(tag, text, className) {
  const node = document.createElement(tag);
  if (text != null) node.textContent = text;
  if (className) node.className = className;
  return node;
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

$("consent").addEventListener("change", (event) => {
  $("start-btn").disabled = !event.target.checked;
});
$("start-btn").addEventListener("click", startScan);
$("rescan-btn").addEventListener("click", startScan);
$("retry-btn").addEventListener("click", startScan);

function setStepState(step) {
  document.querySelectorAll(".steps li").forEach((li) => {
    const n = Number(li.dataset.step);
    li.dataset.state = n < step ? "done" : n === step ? "active" : "";
  });
}

async function startScan() {
  clearPoll();
  setStepState(0);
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
          setStepState(data.progress.step || 0);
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

function iconFor(kind) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("fill", "none");
  svg.setAttribute("stroke", "currentColor");
  svg.setAttribute("stroke-width", "1.8");
  svg.setAttribute("stroke-linecap", "round");
  svg.setAttribute("stroke-linejoin", "round");
  const paths = {
    computer: '<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>',
    router: '<rect x="2" y="9" width="20" height="8" rx="2"/><path d="M6 13h.01M18 13h.01M9 5.5a6 6 0 0 1 6 0M11 3.5a9 9 0 0 1 2 0"/>',
    camera: '<path d="M3 8h3l2-2.5h8L18 8h3a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1V9a1 1 0 0 1 1-1Z"/><circle cx="12" cy="13" r="3.5"/>',
    unknown: '<circle cx="12" cy="12" r="9"/><path d="M9.5 9.5a2.5 2.5 0 1 1 3.4 2.3c-.8.3-.9 1-.9 1.7"/><path d="M12 17h.01"/>',
  };
  // Static, hard-coded icon markup only; never API data.
  svg.innerHTML = Object.hasOwn(paths, kind) ? paths[kind] : paths.unknown;
  return svg;
}

function summaryText(result) {
  const summary = result.summary || {};
  const dc = summary.device_count || 0;
  const ac = summary.ai_count || 0;
  const rc = summary.risky_count || 0;
  const exposures = result.exposures || [];
  const confirmed = exposures.filter((e) => e.status === "confirmed").length;
  const suspected = exposures.length - confirmed;
  const check = result.external_check || {};
  if (dc === 0 && exposures.length === 0) return "No devices found yet";
  if (confirmed > 0) {
    return `${confirmed} ${plural(confirmed, "problem", "problems")} found · ${dc} ${plural(dc, "device", "devices")}`;
  }
  if (suspected > 0) {
    return `${suspected} ${plural(suspected, "thing", "things")} to double-check · ${dc} ${plural(dc, "device", "devices")}`;
  }
  if (check.status === "checked") {
    return `${dc} ${plural(dc, "device", "devices")} · Nothing can be seen from the internet`;
  }
  const base = `${dc} ${plural(dc, "device", "devices")} · ${ac} ${plural(ac, "AI service", "AI services")}`;
  if (rc === 0) return `${base} · Nothing to worry about yet`;
  return `${base} · ${rc} ${plural(rc, "thing to look at", "things to look at")}`;
}

function addTechRow(dl, key, value) {
  if (value == null || value === "") return;
  const row = el("div", null, "row");
  row.appendChild(el("dt", key));
  row.appendChild(el("dd", String(value)));
  dl.appendChild(row);
}

function buildServiceBlock(device, service) {
  const block = el("div", null, "service-block");
  const row = el("div", null, "service");
  const body = document.createElement("div");
  body.appendChild(el("h4", service.plain_title || "Something is running"));
  if (service.why) body.appendChild(el("p", service.why));
  row.appendChild(body);

  let chipText = "Info";
  let chipClass = "chip chip-info";
  if (service.category === "ai") {
    chipText = "AI";
    chipClass = "chip chip-ai";
  } else if (service.category === "risky") {
    chipText = "Needs attention";
    chipClass = "chip chip-risky";
  }
  row.appendChild(el("span", chipText, chipClass));
  block.appendChild(row);

  const details = document.createElement("details");
  details.className = "tech";
  details.appendChild(el("summary", "Show technical details"));
  const dl = document.createElement("dl");
  const address = device.mac ? `${device.ip || ""} (${device.mac})` : device.ip;
  addTechRow(dl, "Address", address);
  if (service.port != null) {
    addTechRow(dl, "Port", `${service.port}/${service.protocol || "tcp"}`);
  }
  addTechRow(dl, "Evidence", service.evidence);
  const tech = service.tech || {};
  addTechRow(dl, "Banner", tech.banner);
  addTechRow(dl, "Path", tech.path);
  if (tech.extra && typeof tech.extra === "object") {
    Object.entries(tech.extra).forEach(([key, value]) => addTechRow(dl, key, value));
  }
  details.appendChild(dl);
  block.appendChild(details);
  return block;
}

function severityChip(severity) {
  if (severity === "high") return { text: "Needs attention", cls: "chip chip-risky" };
  if (severity === "medium") return { text: "Worth a look", cls: "chip chip-risky" };
  return { text: "Info", cls: "chip chip-info" };
}

function checkIcon() {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("fill", "none");
  svg.setAttribute("stroke", "currentColor");
  svg.setAttribute("stroke-width", "2");
  svg.setAttribute("stroke-linecap", "round");
  svg.setAttribute("stroke-linejoin", "round");
  svg.innerHTML = '<circle cx="12" cy="12" r="9"/><path d="m8.5 12.5 2.5 2.5 4.5-5.5"/>';
  return svg;
}

function buildExposureCard(exp) {
  const card = el("article", null, "card exposure-card" + (exp.severity === "high" ? " sev-high" : ""));
  const head = el("div", null, "card-head");
  head.appendChild(el("h4", exp.title || "Something can be seen from the internet", "exposure-title"));
  const chip = severityChip(exp.severity);
  head.appendChild(el("span", chip.text, chip.cls));
  card.appendChild(head);
  if (exp.why) card.appendChild(el("p", exp.why, "exposure-why"));
  const status = el("p", null, "status-line " + (exp.status === "confirmed" ? "status-confirmed" : "status-suspected"));
  status.textContent = exp.status === "confirmed" ? "Checked from the internet ✓" : "Not double-checked from outside";
  card.appendChild(status);

  const details = document.createElement("details");
  details.className = "tech";
  details.appendChild(el("summary", "Show technical details"));
  const dl = document.createElement("dl");
  if (exp.external_port != null) {
    addTechRow(dl, "External port", `${exp.external_port}/${exp.protocol || "tcp"}`);
  }
  if (exp.device_ip) addTechRow(dl, "Inside address", `${exp.device_ip}:${exp.internal_port}`);
  addTechRow(dl, "Device", exp.device_name);
  addTechRow(dl, "Service", exp.plain_service || exp.service_name);
  addTechRow(dl, "Evidence", exp.evidence);
  const tech = exp.tech || {};
  addTechRow(dl, "Banner", tech.banner);
  addTechRow(dl, "Path", tech.path);
  if (tech.extra && typeof tech.extra === "object") {
    Object.entries(tech.extra).forEach(([key, value]) => addTechRow(dl, key, value));
  }
  details.appendChild(dl);
  card.appendChild(details);
  return card;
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
    exposures.forEach((exp) => list.appendChild(buildExposureCard(exp)));
    if (check.note) {
      note.hidden = false;
      note.textContent = check.note;
    }
    return;
  }
  if (check.status === "checked") {
    const ok = el("div", null, "all-clear");
    ok.appendChild(checkIcon());
    ok.appendChild(el("span", "Nothing on your network can be seen from the internet."));
    list.appendChild(ok);
    if (check.note) {
      note.hidden = false;
      note.textContent = check.note;
    }
    return;
  }
  note.hidden = false;
  note.textContent = "We couldn't check from the internet this time.";
}

function renderResults(result) {
  if (!result) {
    showScreen("error");
    return;
  }
  $("summary-line").textContent = summaryText(result);
  renderExposures(result);
  const list = $("device-list");
  list.replaceChildren();
  const devices = result.devices || [];
  if (!devices.length) {
    list.appendChild(
      el("p", "We couldn't find other devices. Make sure you're connected to Wi-Fi.", "empty")
    );
    return;
  }
  devices.forEach((device) => {
    const card = el("article", null, "card");
    const head = el("div", null, "card-head");
    head.appendChild(iconFor(device.kind));
    head.appendChild(el("h3", device.name || "Unknown device"));
    if (device.is_self) head.appendChild(el("span", "This device", "chip chip-self"));
    card.appendChild(head);

    const services = device.services || [];
    if (!services.length) {
      card.appendChild(el("p", "Nothing notable is running here.", "empty"));
    } else {
      services.forEach((service) => card.appendChild(buildServiceBlock(device, service)));
    }
    list.appendChild(card);
  });
}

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
    // Stay on the welcome screen; the user can start a new scan.
  }
})();
