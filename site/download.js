/* Guardian direct OS download helper.
 * Resolves the latest GitHub release asset URLs ONLY on download intent
 * (hover / focus / touch), never on page load — so normal visits make zero
 * third-party requests. Buttons always keep /releases/latest as fallback.
 */
(function () {
  "use strict";

  const API_URL = "https://api.github.com/repos/outlander420/guardian/releases/latest";
  const SUPPORTED_PREFIX = "https://github.com/outlander420/guardian/releases/download/";

  let cachedMap = null;
  let inflight = null;

  function safeAssetUrl(u) {
    if (typeof u !== "string" || !u.startsWith(SUPPORTED_PREFIX)) return "";
    try {
      const p = new URL(u);
      if (p.protocol !== "https:" || p.hostname !== "github.com") return "";
      if (!p.pathname.startsWith("/outlander420/guardian/releases/download/")) return "";
      return u;
    } catch (_) {
      return "";
    }
  }

  function assetNamesFor(version, key) {
    switch (key) {
      case "windows-amd64":
        return ["Guardian-Windows-amd64.exe", `Guardian-Setup-${version}-windows-amd64.exe`];
      case "windows-arm64":
        return ["Guardian-Windows-arm64.exe", `Guardian-Setup-${version}-windows-arm64.exe`];
      case "macos-arm64":
        return ["Guardian-macOS-arm64.dmg", `Guardian-${version}-macos-arm64.dmg`];
      case "macos-amd64":
        return ["Guardian-macOS-amd64.dmg", `Guardian-${version}-macos-amd64.dmg`];
      case "linux-deb-amd64":
        return [`Guardian-${version}-linux-amd64.deb`];
      case "linux-deb-arm64":
        return [`Guardian-${version}-linux-arm64.deb`];
      case "linux-rpm-amd64":
        return [`Guardian-${version}-linux-amd64.rpm`];
      case "linux-rpm-arm64":
        return [`Guardian-${version}-linux-arm64.rpm`];
      default:
        return [];
    }
  }

  function resolveFromRelease(data) {
    if (!data || typeof data.tag_name !== "string") return {};
    const version = data.tag_name.replace(/^v/, "");
    const byName = new Map();
    if (Array.isArray(data.assets)) {
      data.assets.forEach((a) => {
        if (a && typeof a.name === "string") byName.set(a.name, safeAssetUrl(a.browser_download_url));
      });
    }
    const map = {};
    const keys = [
      "windows-amd64", "windows-arm64",
      "macos-arm64", "macos-amd64",
      "linux-deb-amd64", "linux-deb-arm64",
      "linux-rpm-amd64", "linux-rpm-arm64",
    ];
    keys.forEach((k) => {
      const names = assetNamesFor(version, k);
      for (const name of names) {
        const url = byName.get(name);
        if (url) {
          map[k] = url;
          break;
        }
      }
    });
    return map;
  }

  function applyMap(map) {
    cachedMap = map || {};
    document.querySelectorAll("[data-download]").forEach((node) => {
      const url = cachedMap[node.getAttribute("data-download")];
      if (url) node.setAttribute("href", url);
    });
    if (/Windows/i.test(navigator.userAgent || "") && cachedMap["windows-amd64"]) {
      document.querySelectorAll("[data-download-smart]").forEach((node) => {
        node.setAttribute("href", cachedMap["windows-amd64"]);
        if (node.hasAttribute("data-download-smart")) node.textContent = "Download for Windows";
      });
    }
  }

  function loadMap() {
    if (cachedMap) return Promise.resolve(cachedMap);
    if (inflight) return inflight;
    const controller = typeof AbortController === "function" ? new AbortController() : null;
    const timer = controller ? setTimeout(() => controller.abort(), 10000) : null;
    inflight = fetch(API_URL, controller ? { signal: controller.signal } : {})
      .then((r) => (r.ok ? r.json() : null))
      .then((data) => {
        const map = resolveFromRelease(data);
        if (map && Object.keys(map).length > 0) {
          applyMap(map);
          return map;
        }
        // Empty/failed lookup is not cached so next hover retries cleanly.
        return {};
      })
      .catch(() => ({}))
      .finally(() => {
        if (timer) clearTimeout(timer);
        inflight = null;
      });
    return inflight;
  }

  function init() {
    const selector = "[data-download], [data-download-smart]";
    document.querySelectorAll(selector).forEach((node) => {
      node.addEventListener("pointerenter", loadMap, { passive: true, once: false });
      node.addEventListener("focus", loadMap, { passive: true });
      node.addEventListener("touchstart", loadMap, { passive: true });
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
