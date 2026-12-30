// Enhance the window only. Without Web Animations, keep the original page
// entrance and native details toggles (including on older WebKit).
(() => {
  if (mode !== "window" || !Element.prototype.animate || !window.Animation || !("finished" in Animation.prototype)) return;
  document.body.classList.add("lei-motion");
  const root = document.documentElement;
  const folds = new Map();
  const collapsed = new WeakMap();
  let entrance;

  function timing(id, token, fallback) {
    const style = getComputedStyle(root);
    const value = style.getPropertyValue("--lb-duration-" + token).trim();
    const duration = value.endsWith("ms") ? parseFloat(value) : value.endsWith("s") ? parseFloat(value) * 1000 : NaN;
    const easing = style.getPropertyValue("--lb-ease-out").trim();
    return {
      id,
      duration: duration >= 0 ? duration : fallback,
      easing: easing && CSS.supports("animation-timing-function", easing) ? easing : "cubic-bezier(.2,.75,.25,1)",
    };
  }
  window.leiTiming = timing;

  function settle(d, move) {
    if (folds.get(d) !== move) return;
    folds.delete(d);
    d.classList.remove("closing");
    if (!move.open) d.open = false;
    move.animation.cancel();
  }

  function stop() {
    entrance?.cancel();
    entrance = null;
    for (const [d, move] of folds) settle(d, move);
  }

  // show() has already exposed the destination and restored its scroll.
  // A transformed ancestor would pull the sidebar layout's fixed tools
  // out of the title bar. Keep that layout in place throughout.
  window.leiNavigate = (page, direction) => {
    stop();
    if (!page || page.hidden || document.hidden || calm()) return;
    const from = { opacity: .68 }, to = { opacity: 1 };
    if (!sideNav()) {
      from.transform = direction === "switch" ? "translateY(4px)"
        : direction === "back" ? "translateX(-8px)" : "translateX(8px)";
      to.transform = "none";
    }
    entrance = page.animate([from, to], timing("lei-page", "normal", 200));
  };

  // Editor disclosures have their own save and animation logic. Handle only
  // these simple groups, leaving lazy (summary-only) ones to load on toggle.
  document.addEventListener("click", (e) => {
    const d = e.target.closest?.("summary")?.parentElement;
    if (!d?.matches("details.profile-more, details.task-details, details.task-options, details.rt-global-settings")) return;
    if (e.defaultPrevented || e.button !== 0 || e.target.closest("a, button, input, select, textarea")
      || d.children.length < 2 || document.hidden || calm()) return;

    const prior = folds.get(d);
    const open = prior ? !prior.open : !d.open;
    const from = d.offsetHeight;
    if (!d.open) collapsed.set(d, { height: from, width: d.offsetWidth });
    const small = collapsed.get(d);
    if (!open && small?.width !== d.offsetWidth) return;
    e.preventDefault();
    folds.delete(d);
    prior?.animation.cancel();
    d.open = true;
    d.classList.toggle("closing", !open);
    const to = open ? d.offsetHeight : small.height;
    const frames = [from, to].map((h) => ({ height: h + "px", overflow: "hidden" }));
    const animation = d.animate(frames, timing("lei-disclosure", "quick", 160));
    const move = { animation, open };
    folds.set(d, move);
    // A second click already measured the current, partially open height.
    const done = () => settle(d, move);
    animation.finished.then(done, done);
  });

  function preferencesChanged() {
    if (!document.hidden && !calm()) return;
    stop();
    const modal = document.getElementById("modal");
    for (const a of modal.getAnimations({ subtree: true })) {
      if (a.id === "lei-dialog") a.finish();
    }
  }
  const system = matchMedia("(prefers-reduced-motion: reduce)");
  if (system.addEventListener) system.addEventListener("change", preferencesChanged);
  else system.addListener(preferencesChanged);
  new MutationObserver(preferencesChanged).observe(root, { attributes: true, attributeFilter: ["data-motion"] });
  document.addEventListener("visibilitychange", preferencesChanged);
})();
