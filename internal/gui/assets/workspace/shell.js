import {tr,icon} from "./parts.js";

export const still=()=>calm() || document.body.dataset.wsMotion==="minimal" || document.hidden;
const clamp=(v,min,max)=>Math.max(min,Math.min(max,v));

// One capsule, including inside a modal top layer. Measure its uncut label.
function fluidTooltip() {
  const tip=document.createElement("div");
  tip.className="ws-tooltip";
  tip.setAttribute("role","tooltip");
  const label=document.createElement("span");
  tip.append(label);
  let active, timer;
  const hide=()=>{
    clearTimeout(timer);
    timer=setTimeout(()=>{active=null;tip.classList.remove("shown");},115);
  };
  function show(e) {
    const el=e.target.closest?.("[data-tip],.ws-rail.side-nav :is(#nav button,#prefs)");
    if(!el || e.type==="focusin" && el.closest(".ws-shell>header") && !e.relatedTarget?.closest(".ws-dialog")) return;
    clearTimeout(timer);
    if(el===active) return;
    active=el;
    const rail=el.closest("#side");
    const parent=el.closest("dialog")||document.body;
    if(tip.parentNode!==parent) parent.append(tip);
    label.textContent=el.dataset.tip || el.querySelector("span")?.textContent || el.getAttribute("aria-label");
    const width=label.offsetWidth+22, r=el.getBoundingClientRect();
    const beside=innerWidth<760 && el.closest(".top");
    const x=beside?r.left-width-6:rail?r.right+12:r.left+(r.width-width)/2;
    const y=rail||beside?r.top+(r.height-30)/2:r.bottom+40<innerHeight?r.bottom+7:r.top-37;
    tip.style.width=width+"px";
    tip.style.transform=`translate(${clamp(x,6,innerWidth-width-6)}px,${clamp(y,4,innerHeight-34)}px)`;
    if(!still()) label.animate?.([{opacity:0,transform:"translateY(4px)"},{opacity:1,transform:"none"}],160);
    tip.classList.add("shown");
  }
  for(const event of ["pointerover","focusin"]) document.addEventListener(event,show);
  for(const event of ["pointerout","focusout"]) document.addEventListener(event,e=>{
    if(active?.contains(e.target) && !active.contains(e.relatedTarget)) hide();
  });
  document.addEventListener("click",()=>{active=null;tip.classList.remove("shown");},true);
  for(const event of ["pointerdown","scroll","keydown"]) document.addEventListener(event,hide,true);
}

export function grip(edge) {
  edge.onpointermove=e=>{
    if(edge.id==="sideEdge" && e.buttons===1 && !still()) {
      edge.style.translate=clamp((e.clientX-sideFit(e.clientX))*.15,-5,5)+"px";
    }
    const r=edge.getBoundingClientRect();
    edge.style.setProperty("--grip-y",clamp(e.clientY-r.top,25,r.height-25)+"px");
  };
  edge.onlostpointercapture=()=>{
    edge.style.translate="";
    if(!still()) edge.animate?.([{transform:"scaleX(1.6)"},{transform:"scaleX(.85)"},{transform:"none"}],250);
  };
}

export function reportDivider(el) {
  const parent=el.parentElement;
  let ratio=46;
  try {ratio=Number(localStorage.getItem("bw.split"))||46;} catch {}
  function set(v,save=false) {
    ratio=clamp(v,32,68);
    parent.style.setProperty("--split",ratio+"%");
    el.setAttribute("aria-valuenow",Math.round(ratio));
    if(save) try {localStorage.setItem("bw.split",String(ratio));} catch {}
  }
  set(ratio);
  grip(el);
  el.onpointerdown=e=>{
    if(e.button!==0) return;
    e.preventDefault();
    const r=parent.getBoundingClientRect(), start=ratio;
    el.setPointerCapture(e.pointerId);
    const move=m=>{
      const v=start+(m.clientX-e.clientX)*100/r.width;
      set(v);
      if(!still()) el.style.translate=clamp((v-ratio)*.45,-6,6)+"px";
    };
    const end=m=>{
      el.removeEventListener("pointermove",move);
      el.style.translate="";
      set(m.type==="pointercancel"?start:ratio,true);
      el.onpointercancel=el.onpointerup=null;
    };
    el.addEventListener("pointermove",move);
    el.onpointercancel=el.onpointerup=end;
  };
  el.ondblclick=()=>set(46,true);
  el.onkeydown=e=>{
    if(!["ArrowLeft","ArrowRight","Home"].includes(e.key)) return;
    e.preventDefault();
    set(e.key==="Home"?46:ratio+(e.key==="ArrowRight"?2:-2),true);
  };
}

// Workspace renderers are requested only while a suggestion or operation is visible.
let renderer,bot,observed,visible=false;
const orb=document.createElement("span");
const activity=document.createElement("div");
const observer=new IntersectionObserver(entries=>{
  for(const entry of entries) if(entry.target===observed) visible=entry.isIntersecting;
  refreshScenes();
});
export function suggestion(node) {
  observer.disconnect();
  observed=node;
  visible=false;
  if(node) {
    observer.observe(node);
    for(const name of ["pointerenter","pointerleave","focusin","focusout"]) node.addEventListener(name,()=>queueMicrotask(refreshScenes));
  }
  refreshScenes();
}
function refreshScenes() {
  const target=visible && observed?.isConnected && !document.hidden && observed.querySelector(".ws-bot");
  const busy=activity.dataset.state==="busy" && !still() && activity.offsetWidth;
  if(!renderer) {
    if(target||busy) import("../vendor/leibox/scenes.js").then(m=>{renderer=m;refreshScenes();}).catch(()=>{});
    return;
  }
  if(bot && bot!==target) renderer.destroy(bot);
  bot=target;
  if(bot) renderer.companion(bot,still() || !observed.matches(":hover,:focus-within"));
  if(busy && !orb.childNodes.length) renderer.searching(orb,getComputedStyle(activity).color);
  if(!busy && orb.childNodes.length) renderer.destroy(orb);
}
let serial=0, reset;
export function dockStatus() {
  const drawer=document.querySelector("dialog[open] .ws-sync-status");
  if(drawer) {
    if(activity.parentNode!==drawer) drawer.append(activity);
  } else if(!activity.closest(".top")) document.querySelector(".ws-theme")?.before(activity);
}
function display(state,text,retry) {
  clearTimeout(reset);
  dockStatus();
  activity.dataset.state=state;
  activity.replaceChildren(orb);
  if(state==="done") activity.insertAdjacentHTML("beforeend",icon("done"));
  const word=document.createElement("span");
  word.textContent=text;
  activity.append(word);
  if(retry) {
    const b=document.createElement("button");
    b.textContent=tr("重试","Retry");
    b.onclick=retry;
    activity.append(b);
  }
  refreshScenes();
  if(state==="done") reset=setTimeout(()=>display("idle",tr("就绪","Ready")),2300);
}
export async function feedback(label,job) {
  const token=++serial;
  display("busy",label);
  try {
    const message=await job();
    if(token===serial) display("done",message);
    return message;
  } catch(err) {
    if(token===serial) display("error",err.message,()=>feedback(label,job).catch(statusErr));
    throw err;
  }
}

export function install(nav) {
  fluidTooltip();
  const edge=document.getElementById("sideEdge");
  grip(edge);
  edge.tabIndex=0;
  edge.ondblclick=()=>sideKeep(216);
  const tools=document.getElementById("ws-tools");
  for(const entry of nav.querySelectorAll("button[data-view]")) {
    if(document.body.classList.contains("ws-rail")) entry.setAttribute("aria-label",entry.textContent.trim());
  }
  tools.addEventListener("click",()=>{
    if(still()) return;
    const opening=!nav.classList.contains("ws-fold");
    for(const b of nav.querySelectorAll("button[data-view]:not(.ws-link,[hidden],[data-secondary])")) {
      b.getAnimations?.().filter(a=>a.id==="ws-fold").forEach(a=>a.cancel());
      if(!opening) b.style.display="flex";
      else b.style.removeProperty("display");
      const frames=[{height:"0px",opacity:0,overflow:"hidden"},{height:"var(--lb-nav-h)",opacity:1,overflow:"hidden"}];
      const anim=b.animate?.(opening?frames:frames.reverse(),{id:"ws-fold",duration:180,easing:"ease-out"});
      if(anim) anim.onfinish=()=>b.style.removeProperty("display");
      else b.style.removeProperty("display");
    }
  });
  const button=document.createElement("button");
  button.className="icon ws-theme";
  button.type="button";
  button.dataset.tip=tr("切换明暗主题","Toggle theme");
  button.setAttribute("aria-label",button.dataset.tip);
  button.innerHTML=icon("moon",17);
  button.onclick=async()=>{
    const root=document.documentElement;
    const dark=root.dataset.theme?root.dataset.theme==="dark":matchMedia("(prefers-color-scheme:dark)").matches;
    const theme=dark?"light":"dark";
    try {
      prefs??=await api("settings");
      paintTheme(themePicked=theme);
      savePrefs({}, {theme});
    } catch(err) {statusErr(err);}
  };
  activity.className="ws-activity";
  activity.setAttribute("role","status");
  document.getElementById("sync").before(activity,button);
  display("idle",tr("就绪","Ready"));
  const watch=new MutationObserver(refreshScenes);
  watch.observe(document.body,{attributeFilter:["data-ws-motion"]});
  watch.observe(document.documentElement,{attributeFilter:["data-motion"]});
  document.addEventListener("visibilitychange",refreshScenes);
  matchMedia("(prefers-reduced-motion: reduce)").addEventListener("change",refreshScenes);
}
