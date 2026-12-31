// LeiBox stays out of the tray, startup bundle and data path. The window
// can still refresh if a WebView does not support the canvas renderer.
(() => {
  if (mode !== "window") return;
  const sync = $("#sync");
  const page = $("#view-agents");
  const scene = el("div", "lb-scene");
  const orb = el("span", "lb-orb");
  for (const leaf of [scene, orb]) leaf.setAttribute("aria-hidden", "true");
  sync.prepend(orb);
  let renderer, loading, scanning = false, paused = true, visible = false;
  const check = el("button", "text action lb-check");
  check.type = "button";
  check.onclick = () => sync.click();

  function icon(path) {
    const glyph = svg(path, 15, 1.5);
    glyph.setAttribute("aria-hidden", "true");
    return glyph;
  }

  function update() {
    const busy = sync.classList.contains("spin");
    sync.setAttribute("aria-busy", String(busy));
    check.setAttribute("aria-busy", String(busy));
    if (check.lastChild) check.lastChild.textContent = busy ? t("Checking…") : t("Check again");
    const show = !page.hidden && scene.isConnected && !document.hidden;
    const stop = calm() || document.body.dataset.wsMotion === "minimal";
    const working = busy && !document.querySelector(".ws-page:not([hidden])") && !document.hidden && !stop;
    if (!renderer) {
      if ((show || working) && !loading) {
        loading = import("./vendor/leibox/scenes.js").then((module) => {
          renderer = module;
          update();
        }).catch(() => scene.hidden = true);
      }
      return;
    }
    if (scanning !== working) {
      scanning = working;
      if (working) renderer.searching(orb, getComputedStyle(sync).getPropertyValue("--accent").trim());
      else renderer.destroy(orb);
    }
    const still = stop || !(working || scene.matches(":hover") || document.activeElement === check);
    if (show && (!visible || still !== paused)) renderer.bots(scene, still);
    else if (visible && !show) renderer.destroy(scene);
    visible = show;
    paused = still;
  }

  // A state refresh replaces the list. Reuse the illustration if still empty.
  window.leiBox = {
    empty(container) {
      check.replaceChildren(icon("M13.5 8a5.5 5.5 0 1 1-1.6-3.9M13.5 2v3h-3"), t("Check again"));
      container.prepend(scene);
      container.append(check);
    },
    tools(add, resources, requests) {
      add.prepend(icon(PLUS));
      resources.prepend(icon("M8 2v8m-3-3 3 3 3-3M2.5 10v2.5a1 1 0 0 0 1 1h9a1 1 0 0 0 1-1V10"));
      requests.prepend(icon("M1.5 8h3l2-5 3 10 2-5h3"));
    },
  };
  const paths = {
    groups: "M2 3h11m-11 5h7m-7 5h4m4-2 2 2 2-2m-2-5v7",
    gateway: "M6 4H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h3m4-8h3a1 1 0 0 1 1 1v6a1 1 0 0 1-1 1h-3M5 8h6M9 6l2 2-2 2",
    plugins: "M5.5 1.8v3m5-3v3M3 5h10M4 5v2.5a4 4 0 0 0 8 0V5m-4 7v2",
  };
  for (const b of document.querySelectorAll("#modelTools button")) b.prepend(icon(paths[b.dataset.taskPage]));

  const observer = new MutationObserver(update);
  observer.observe($("#agents"), { childList: true });
  observer.observe(document.body, { attributeFilter: ["data-ws-motion"] });
  observer.observe(sync, { attributeFilter: ["class"] });
  observer.observe(page, { attributeFilter: ["hidden"] });
  observer.observe(document.documentElement, { attributeFilter: ["data-motion"] });
  for (const event of ["pointerenter", "pointerleave"]) scene.addEventListener(event, update);
  for (const event of ["focus", "blur"]) check.addEventListener(event, update);
  document.addEventListener("visibilitychange", update);
  const motion = matchMedia("(prefers-reduced-motion: reduce)");
  if (motion.addEventListener) motion.addEventListener("change", update);
  else motion.addListener(update);
})();
