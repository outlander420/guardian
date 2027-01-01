/* Small progressive enhancements for the landing page: reduced-motion
 * video handling and latest-release badge from same-origin latest.json. */
(function () {
  "use strict";

  function init() {
    const video = document.getElementById("demo-video");
    if (video && typeof window.matchMedia === "function") {
      const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
      const applyMotion = () => {
        if (mq.matches) {
          video.removeAttribute("autoplay");
          video.pause();
        }
      };
      applyMotion();
      if (mq.addEventListener) mq.addEventListener("change", applyMotion);
      // Play only while visible on screen; pause off-screen to save CPU/battery.
      if (typeof IntersectionObserver === "function") {
        const io = new IntersectionObserver((entries) => {
          entries.forEach((entry) => {
            if (mq.matches) {
              video.pause();
            } else if (entry.isIntersecting) {
              video.play().catch(() => {});
            } else {
              video.pause();
            }
          });
        }, { threshold: 0.25 });
        io.observe(video);
      }
    }

    const badge = document.getElementById("latest-version");
    if (badge && typeof fetch === "function") {
      fetch(new URL("latest.json", document.baseURI).href)
        .then((r) => (r.ok ? r.json() : null))
        .then((data) => {
          if (!data || typeof data.tag !== "string" || !/^v[0-9A-Za-z.-]+$/.test(data.tag)) return;
          if (typeof data.url !== "string" || !data.url.startsWith("https://github.com/outlander420/guardian/releases/tag/")) return;
          badge.setAttribute("href", data.url);
          badge.textContent = "Latest release: " + data.tag;
        })
        .catch(() => {});
    }
  }

  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
  else init();
})();
