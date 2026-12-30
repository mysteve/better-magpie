let ups = "";
const navBtn = () => mode === "window" && document.querySelector('#nav button[data-view="plugins"]');
const updateDot = () => {
  const b = navBtn();
  if (b) {
    const title = ups;
    b.classList.toggle("has-dot", !!title);
    if (title) b.title = title;
    else b.removeAttribute("title");
  }
};
window.renderPluginDot = async () => {
  if (!navBtn()) return;
  const u = await api("plugins/updates").catch(() => null);
  const n = u?.waiting?.length || 0;
  if (pluginUpdates !== n) {
    pluginUpdates = n;
    navSubs();
  }
  ups = n ? t(n === 1 ? "An update for {name} is out" : "Updates for {n} plugins are out", { n, name: u.waiting[0].package }) : "";
  updateDot();
};

// Discover under Plugins in the sidebar (navSubs): the dot, saying who

renderPluginDot();
window.addEventListener("focus", () => renderPluginDot());
setInterval(() => renderPluginDot(), 15 * 60 * 1000);
