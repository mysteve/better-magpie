// Register the built-in workspace before the shell wires the navigation.
// Only the visible page needs the controller, views and report generator.
(() => {
  if (!document.body.classList.contains("window")) return;
  const nav = document.getElementById("nav");
  const entries = [
    ["today", "Daily workspace", "今日工作台", "M2 3h16v14H2zM2 8h16M8 8v9"],
    ["tasks", "Task board", "任务管理", "M2 3h16v14H2zM7.5 3v14M12.5 3v14"],
    ["projects", "Project overview", "项目管理", "M2 16V4h6l2 2h8v10zM2 9h16"],
    ["delivery", "Delivery board", "交付看板", "M5 5v9m10 1V9c0-4-5-2-5-6M3 3a2 2 0 1 0 4 0 2 2 0 1 0-4 0M3 16a2 2 0 1 0 4 0 2 2 0 1 0-4 0M13 16a2 2 0 1 0 4 0 2 2 0 1 0-4 0"],
    ["records", "Work history", "工作记录", "M2 8a8 8 0 1 1 0 4M2 3v5h5m3-3v5l3 2"],
  ];
  const words = Object.fromEntries(entries.map(([,en,zh]) => [en,zh]));
  Object.assign(words, {"AI utilities":"AI 工具", "Work management and MCP setup":"工作管理与 MCP 接入", "Work area":"工作空间",
    "Search workspace":"搜索工作空间", "Configure":"配置"});
  for (const lang of ["zh","zh-TW"]) {
    magpie.strings({[lang]:Object.fromEntries(Object.entries(words).filter(([en]) => !I18N[lang]?.[en]))});
  }
  const buttons = entries.map(([key,en,,d]) =>
    `<button type="button" data-view="${key}" class="ws-link"><svg class="nav-ic" viewBox="0 0 20 20" width="16" height="16" aria-hidden="true"><path fill="none" stroke="currentColor" stroke-width="1.55" stroke-linejoin="round" stroke-linecap="round" d="${d}"/></svg><span data-t>${en}</span></button>`).join("");
  nav.insertAdjacentHTML("afterbegin", `<span class="ws-label" data-t>Work area</span>${buttons}
    <button type="button" id="ws-tools" aria-labelledby="ws-tools-name"><svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-linecap="round" stroke-width="1.4" aria-hidden="true"><path d="m2 3 5 5-5 5m6 0h6"/></svg><span id="ws-tools-name" data-t>AI utilities</span><i aria-hidden="true">›</i></button>`);
  document.getElementById("setPage-general").insertAdjacentHTML("afterbegin",
    '<div class="list prefs"><div class="row pref"><div class="who"><div class="name" data-t>Work management and MCP setup</div></div><button type="button" class="text" id="ws-pref" data-t>Configure</button></div></div>');
  const tools = document.getElementById("ws-tools");
  document.getElementById("find").title="Search workspace";
  function fold(on) {
    nav.classList.toggle("ws-fold", on);
    tools.setAttribute("aria-expanded", String(!on));
  }
  const compact=matchMedia("(max-width: 760px)");
  let desktopRail=false;
  function rail(on) {
    document.body.classList.toggle("ws-rail",on);
    for (const item of nav.querySelectorAll("button[data-view]")) {
      item.removeAttribute("title");
      if (on) item.setAttribute("aria-label",item.textContent.trim());
      else item.removeAttribute("aria-label");
    }
  }
  const keep = (k,v) => { try {localStorage.setItem("bw."+k, String(v));} catch {} };
  document.body.dataset.wsMotion="standard";
  fold(true);
  try {
    const motion=localStorage.getItem("bw.motion");
    document.body.dataset.wsMotion=["minimal","rich"].includes(motion)?motion:"standard";
    fold(localStorage.getItem("bw.fold") !== "false");
    desktopRail=localStorage.getItem("bw.rail") === "true";
  } catch {}
  rail(compact.matches || desktopRail);
  compact.addEventListener("change",()=>{
    rail(compact.matches || desktopRail);
    renderSideToggle();
    navTopGo(navTopOn(),false);
  });
  window.workspaceTools = () => fold(false);
  if (new URLSearchParams(location.search).get("view")==="agents") fold(false);
  tools.onclick = () => {
    fold(!nav.classList.contains("ws-fold"));
    navTopGo(navTopOn(),true);
    keep("fold",nav.classList.contains("ws-fold"));
  };
  window.workspaceRail = () => {
    const narrow=compact.matches;
    const on = !document.body.classList.contains("ws-rail");
    const change=()=>{
      rail(narrow===compact.matches ? on : compact.matches || desktopRail);
      renderSideToggle();
      sideWidth();
    };
    if (document.body.dataset.wsMotion==="minimal") change();
    else navMorph(change);
    if(!narrow) keep("rail",desktopRail=on);
  };
  const side=document.getElementById("side");
  side.addEventListener("click",e=>{
    if(compact.matches && e.target===side && e.clientX>=side.getBoundingClientRect().right) window.workspaceRail();
  });
  document.addEventListener("DOMContentLoaded",()=>{
    import("./shell.js").then(m=>m.install(nav)).catch(statusErr);
  });
  const load = () => import("./ui.js");
  window.workspaceAction = action => load().then(ui => ui.invoke(action)).catch(statusErr);
  document.getElementById("ws-pref").onclick = () => window.workspaceAction("settings");
  document.addEventListener("keydown", e => {
    if (document.querySelector("dialog.ws-dialog[open]")) {
      if (e.key === "Escape" || (e.ctrlKey || e.metaKey) && ["k","n","f"].includes(e.key)) e.stopImmediatePropagation();
      return;
    }
    if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey || !document.getElementById("modal").hidden) return;
    if (e.key === "n" || e.key === "f" && nav.querySelector(".ws-link.on")) {
      e.preventDefault();
      e.stopImmediatePropagation();
      window.workspaceAction(e.key === "n" ? "newTask" : "search");
    }
  },true);
  magpie.plugin("workspace", ctx => {
    for (const [key,title] of entries) {
      ctx.slots.add("page", {
        key, title,
        mount(main) {
          main.removeAttribute("data-feature");
          main.classList.add("ws-page");
        },
        async open(target) {
          const main = document.getElementById("view-"+key);
          const ui = await load();
          if (!main.hidden) await ui.open(main,key,target);
        },
        poll() { return load().then(ui => ui.poll(key)); },
        leave() { load().then(ui => ui.leave(key)); },
      });
    }
  });
})();
