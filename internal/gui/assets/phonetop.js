// Fit a phone header to its actions.
const bar = $(".top"), acts = $(".actions"), c = bar.classList;
const BARE = "ph-bare", MARK = "ph-mark", NONE = "ph-none", FEW = "ph-few";
function fit() {
  c.remove(BARE, MARK, NONE, FEW);
  if (!phoneWeb()) return;
  const edge = bar.getBoundingClientRect().right - parseFloat(getComputedStyle(bar).paddingRight) + 0.5;
  c.add("ph-fit"); // nothing shrinks while it is measured
  for (const gone of [[], [BARE], [MARK], [MARK, BARE], [MARK, BARE, NONE], [MARK, BARE, NONE, FEW]]) {
    c.remove(BARE, MARK);
    c.add(...gone);
    if (acts.getBoundingClientRect().right <= edge) break;
  }
  c.remove("ph-fit");
}

// on the next frame: in the observer's call WebKit reports a ResizeObserver
// loop (quotaFit too); until then the css alone keeps the buttons in
let soon = 0;
const sized = new ResizeObserver(() => { soon ||= requestAnimationFrame(() => { soon = 0; fit(); }); });
for (const x of [bar, acts, $(".brand")]) sized.observe(x);
matchMedia(PHONE_NAV).addEventListener?.("change", fit);
fit();
