import {dateKey} from "./model.js";
import {tr,zh,esc,iconBtn,action,field,heading,imageSrc} from "./parts.js";
import {todayView,tasksView,projectsView,deliveryView} from "./views.js";
import {projectDetails,taskDetails,results} from "./details.js";
import {taskForm,projectForm,planForm,deliveryForm,verifyForm,settingsForm} from "./forms.js";

import {controls,morph,positions,sortEvents} from "./motion.js";
import {feedback,suggestion,reportDivider,dockStatus} from "./shell.js";
import {extension,mcpPanel,mcpTitle} from "./integration.js";

const views={today:todayView,tasks:tasksView,projects:projectsView,delivery:deliveryView};
let current, data, serial=0, reading=false, timer, drag, day;
const filters={};
const stack=[];
const top=()=>stack.at(-1);
const task=id=>data.state.tasks.find(t=>t.id===id);
const project=id=>data.state.projects.find(p=>p.id===id);
const delivery=id=>data.state.deliveries.find(d=>d.id===id);
function pref(key,fallback) {
  try {return JSON.parse(localStorage.getItem("bw."+key)) ?? fallback;} catch {return fallback;}
}
function keep(key,value) {
  try {localStorage.setItem("bw."+key,JSON.stringify(value));} catch {}
}
document.body.dataset.wsDensity=pref("density","normal");
const notify=(msg,kind)=>window.status(msg,kind);

function context(state) {
  const projects=state.projects.filter(p=>!p.archived);
  const map=new Map(projects.map(p=>[p.id,p]));
  const mains=state.tasks.filter(t=>!t.parentId && map.has(t.projectId));
  return {state,projects,mains,project:t=>t && (map.get(t.projectId)||project(t.projectId))};
}
async function reload(force=false) {
  const token=++serial;
  reading=true;
  let snapshot;
  try {
    snapshot=await api("workspace");
  } catch (err) {
    // Rejecting a page hook would replace the last good view with an error.
    if (force) throw err;
    return;
  } finally {
    if (token===serial) reading=false;
  }
  if (token!==serial) return;
  if (!force && (!ready() || !Array.isArray(snapshot?.projects) || !Array.isArray(snapshot.tasks))) return;
  if (!force && sameRead(snapshot,data?.state) && day===dateKey()) return;
  const previous=data;
  data=context(snapshot);
  day=dateKey();
  if (current && !current.main.hidden) await paint(previous);
}
function ready() {
  return current && !current.main.hidden && !drag && !syncing && !stack.length &&
    !current.main.querySelector(".wr-editor,.wr-projects[open]") && canPoll(current.key);
}
export async function poll(key) {
  if (current?.key===key && data && !reading && ready()) await reload();
}
function updateLater() {
  clearTimeout(timer);
  if(!current) return;
  timer=setTimeout(async ()=>{
    if(current) await pollPage(current.key);
    updateLater();
  },6000);
}
function getFilter(key) {
  if (current?.key===key && current.quickFilter) return current.quickFilter;
  const f=filters[key]??=pref("filters."+key,{});
  if (f.projectId && !data.projects.some(p=>p.id===f.projectId)) f.projectId="";
  if (f.feature && !data.mains.some(t=>t.feature===f.feature)) f.feature="";
  return f;
}
async function paint(previous) {
  if(!current) return;
  const {main,key}=current;
  const root=main.querySelector(".ws-main");
  if (key==="records") {
    const page=current;
    const {renderReports}=await import("./reports.js");
    if (main.hidden || page!==current) return;
    const fresh=document.createElement("div");
    fresh.className="ws-main";
    root.replaceWith(fresh);
    renderReports(fresh,data.state,{weekly:page.target==="weekly",openTask:id=>run("task",id),escape:esc,dateKey,notify,zh:zh(),heading,feedback,reportDivider});
    page.target=undefined;
    return;
  }
  const old=positions(root);
  const expanded=new Set([...root.querySelectorAll("[data-remember][open]")].map(el=>el.dataset.remember));
  const y=main.scrollTop;
  const focused=document.activeElement;
  const focus=root.contains(focused);
  const selection=focus && focused.matches(".ws-query input") && [focused.selectionStart,focused.selectionEnd];
  root.innerHTML=views[key](data,getFilter(key));
  if(key==="today") suggestion(root.querySelector(".ws-idea"));
  for(const d of root.querySelectorAll("[data-remember]")) if(expanded.has(d.dataset.remember)) d.open=true;
  main.scrollTop=y;
  if(selection) {
    const input=root.querySelector(".ws-query input");
    input.focus({preventScroll:true});
    input.setSelectionRange(...selection);
  } else if(focus) {
    const {ws,id,pick}=focused.dataset;
    const target=[...root.querySelectorAll("[data-ws],[data-pick]")].find(el=>pick?el.dataset.pick===pick:
      el.dataset.ws===ws && el.dataset.id===id && el.parentElement.dataset.group===focused.parentElement?.dataset.group);
    target?.focus({preventScroll:true});
  }
  const before=new Map(previous?.state.tasks.map(t=>[t.id,t.updatedAt]));
  morph(root,old,id=>before.has(id) && before.get(id)!==task(id)?.updatedAt);
}

function filter(name,value) {
  const f=getFilter(current.key);
  f[name]=value;
  if(name==="status") delete f.stage;
  if(name==="stage") delete f.status;
  if (!current.quickFilter) keep("filters."+current.key,f);
  return paint(data);
}
export async function open(main,key,target) {
  current={main,key,target};
  // A search jump should not inherit a project restriction or overwrite saved filters.
  if (key==="delivery" && target==="unpushed") current.quickFilter={status:"unpushed"};
  if (!main.querySelector(".ws-main")) {
    main.innerHTML='<div class="ws-main"></div>';
    main.addEventListener("click",click);
    controls(main);
    main.onchange=e=>{
      if(e.target.closest(".ws-filters") && e.target.dataset.pick) filter(e.target.dataset.pick,e.target.dataset.value);
    };
    main.oninput=e=>{if(!e.isComposing && e.target.matches(".ws-query input")) filter("q",e.target.value);};
    main.oncompositionend=e=>{if(e.target.matches(".ws-query input")) filter("q",e.target.value);};
    sortEvents(main,()=>{drag=true;},async order=>{
      drag=false;
      if(order) try {await save({op:"reorder",order});} catch(err) {statusErr(err);await paint(data);}
    });
  }
  await reload(true);
  updateLater();
}
export function leave(key) {
  if (current?.key===key) {
    if(key==="today") suggestion(null);
    current=null;
    clearTimeout(timer);
    drag=null;
  }
}
export async function invoke(action) {
  if(!data || !current) await reload(true);
  await run(action);
}

function closeSelect(dialog,restore=false) {
  const button=dialog.querySelector(".ws-select.open");
  if(!button) return false;
  closeProtoMenu();
  if(restore) button.focus({preventScroll:true});
  return true;
}
function surface(title,kind="") {
  const dialog=document.createElement("dialog");
  dialog.className="ws-dialog "+kind;
  dialog.setAttribute("aria-label",title);
  const trigger=document.activeElement;
  const shell=kind==="ws-editor"?"form":"div";
  dialog.innerHTML=`<${shell} class="ws-shell"><header><h3>${esc(title)}</h3>
    ${kind==="ws-drawer"?iconBtn("expand",tr("展开或收起","Expand or restore"),"expand"):""}
    ${iconBtn("close",tr("关闭","Close"),"close")}</header><div class="ws-content"></div></${shell}>`;
  const panel={dialog,body:dialog.querySelector(".ws-content"),trigger};
  stack.push(panel);
  controls(dialog);
  dialog.addEventListener("click",click);
  dialog.oncancel=e=>{
    e.preventDefault();
    if(closeSelect(dialog,true)) return;
    const picker=dialog.querySelector(".ws-picker[open]");
    if(picker) {picker.open=false;picker.firstElementChild.focus();return;}
    dismiss();
  };
  dialog.onpointerdown=e=>{
    if(e.target===dialog && !closeSelect(dialog,true)) dismiss();
  };
  document.body.append(dialog);
  return panel;
}
function dismiss(all=false) {
  do {
    const p=stack.pop();
    if (!p) return;
    closeSelect(p.dialog);
    p.dialog.close();
    p.dialog.remove();
    dockStatus();
    if(p.trigger?.isConnected) p.trigger.focus({preventScroll:true});
    else if (p.trigger?.dataset.ws) {
      const {ws,id}=p.trigger.dataset;
      const root=top()?.body||current?.main;
      const trigger=[...root?.querySelectorAll("[data-ws]")||[]].find(el=>el.dataset.ws===ws && el.dataset.id===id);
      (trigger||root?.querySelector('[aria-checked=true],[aria-selected=true],.ws-primary'))?.focus({preventScroll:true});
    }
  } while(all && top());
}
function details(kind,id,tab="work") {
  const p=surface(kind==="task"?tr("任务详情","Task details"):tr("项目详情","Project details"),"ws-drawer");
  Object.assign(p,{kind,id,tab,tabId:"ws-panel-"+stack.length});
  drawDetails(p);
  p.dialog.showModal();
}
function drawDetails(p) {
  const scroll=p.body.scrollTop;
  const old=positions(p.body);
  const opened=new Set([...p.body.querySelectorAll("[data-remember][open]")].map(el=>el.dataset.remember));
  const focus=p.body.contains(document.activeElement) && document.activeElement.closest("[data-group],.ws-picker");
  p.body.innerHTML=p.kind==="task"?taskDetails(data,task(p.id),p.tab):projectDetails(data,project(p.id),p.tab);
  const content=document.createElement("div");
  content.className="ws-tab-content";
  content.id=p.tabId;
  content.setAttribute("role","tabpanel");
  content.tabIndex=0;
  const header=p.body.querySelector(".ws-fixed");
  for(const tab of header.querySelectorAll("[role=tab]")) {
    tab.id=p.tabId+"-"+tab.dataset.id;
    tab.setAttribute("aria-controls",content.id);
    if(tab.getAttribute("aria-selected")==="true") content.setAttribute("aria-labelledby",tab.id);
  }
  while(header.nextSibling) content.append(header.nextSibling);
  p.body.append(content);
  for(const el of p.body.querySelectorAll("[data-remember]")) if(opened.has(el.dataset.remember)) el.open=true;
  dockStatus();
  const form=p.body.querySelector(".ws-project-form");
  if(form) {
    mcpPanel(p.body.querySelector(".ws-mcp"),{project:project(p.id),state:data.state,saveSettings});
    bindEditor(form,form,projectForm(project(p.id)),()=>notify(tr("项目已保存","Project saved"),"ok"));
  }
  p.body.scrollTop=scroll;
  if(focus) p.body.querySelector(focus.matches(".ws-picker")?".ws-picker summary":"[aria-selected=true]")?.focus({preventScroll:true});
  morph(p.body,old);
}
// Settings replace the entire policy. Merge into a fresh snapshot and leave
// the project editor mounted so a switch never discards unsaved fields.
async function saveSettings(change) {
  const latest=await api("workspace");
  if(!latest?.settings) throw new Error(tr("无法读取工作管理设置","Could not read work preferences"));
  const settings=change(latest.settings);
  await api("workspace",{op:"settings",settings});
  data={...data,state:{...data.state,settings}};
  return settings;
}
async function save(command) {
  const result=await api("workspace",command);
  await reload(true);
  for (const p of stack) if (p.kind) drawDetails(p);
  return result;
}
function editor(spec,after) {
  const panel=surface(spec.title,"ws-editor");
  bindEditor(panel.body.parentElement,panel.body,spec,result=>{
    if(top()!==panel) return;
    dismiss();
    after?.(result);
  });
  panel.dialog.showModal();
}
function bindEditor(form,body,spec,after) {
  body.insertAdjacentHTML("beforeend",spec.html);
  form.insertAdjacentHTML("beforeend",`<footer class="ws-form-footer"><p role="alert" class="ws-error" hidden></p>
    ${form===body?"":action("close",tr("取消","Cancel"))}<button type="submit" class="ws-btn ws-primary">${tr("保存","Save")}</button></footer>`);
  const prepare=spec.setup?.(form,data.state.projects);
  form.onsubmit=async e=>{
    e.preventDefault();
    const submit=form.querySelector(".ws-form-footer [type=submit]");
    if(submit.disabled) return;
    submit.disabled=true;
    const error=form.querySelector(".ws-form-footer .ws-error");
    error.hidden=true;
    try {
      await prepare?.();
      if(!form.isConnected || !form.reportValidity()) return;
      const all=new FormData(form), values=Object.fromEntries(all);
      const cmd=await spec.command(values,all);
      after(await save(cmd));
    } catch(err) {
      error.hidden=false;
      error.textContent=err.message;
    } finally {submit.disabled=false;}
  };
}
function search(choose) {
  const title=choose?tr("从已有任务添加","Add existing tasks"):tr("搜索工作空间","Search workspace");
  const p=surface(title,"ws-search");
  p.body.innerHTML=field("q",title,"","search","autofocus")+'<div></div>';
  const input=p.body.querySelector("input");
  (input.oninput=()=>{p.body.lastElementChild.innerHTML=results(data,input.value,choose);})();
  input.onkeydown=e=>{
    if(e.key!=="Enter" || e.isComposing) return;
    const query=input.value.trim().toLocaleLowerCase();
    const shortcut=query && p.body.querySelector('[data-ws="weekly"],[data-ws="unpushed"]');
    const result=p.body.querySelector('[data-ws="task"],[data-ws="project"]');
    if(shortcut && (!result || shortcut.textContent.toLocaleLowerCase()===query || query===shortcut.dataset.ws)) {
      shortcut.click();
    } else result?.click();
  };
  p.dialog.showModal();
}
function preview(id) {
  const title=tr("验证截图","Screenshot");
  const p=surface(title,"ws-preview");
  const record=data.state.records.find(r=>r.attachmentId===id);
  const all=data.state.records.filter(r=>r.attachmentId && r.taskId===record?.taskId);
  let i=all.indexOf(record);
  const render=()=>{
    const src=imageSrc(all[i]?.attachmentId || id);
    p.body.innerHTML=`<img alt="${title}" src="${src}"><div class="ws-line">
      ${all.length>1?action("prev",tr("上一张","Previous"))+`${i+1} / ${all.length}`+action("next",tr("下一张","Next")):""}
      <a class="ws-btn" href="${src}" download>${tr("下载原图","Download")}</a></div>`;
  };
  p.move=offset=>{i=(i+offset+all.length)%all.length;render();};
  render();
  p.dialog.showModal();
}
function click(e) {
  const link=e.target.closest(".ws-external");
  if(link) {e.preventDefault();api("open",{url:link.href}).catch(statusErr);return;}
  const picker=top()?.body.querySelector(".ws-picker[open]");
  if(picker && !picker.contains(e.target)) picker.open=false;
  const b=e.target.closest("[data-ws]");
  if(b?.dataset.ws==="segment") {filter(b.parentElement.dataset.group,b.dataset.id);return;}
  if(b) run(b.dataset.ws,b.dataset.id).catch(statusErr);
}
async function run(name,id) {
  const p=top();
  switch(name) {
    case "close":return dismiss();
    case "expand":return p.dialog.classList.toggle("ws-full");
    case "go":dismiss(true);return show(id);
    case "weekly":dismiss(true);return show("records","weekly");
    case "unpushed":dismiss(true);return show("delivery","unpushed");
    case "findSettings":dismiss(true);return findSettings();
    case "image":return preview(id);
    case "prev":return p.move(-1);
    case "next":return p.move(1);
    case "search":case "choose":return search(name==="choose");
    case "mcp":{
      const panel=surface(mcpTitle(),"ws-mcp-dialog");
      panel.body.innerHTML='<section class="ws-mcp"></section>';
      mcpPanel(panel.body.firstElementChild,{state:data.state,saveSettings});
      panel.dialog.showModal();
      return;
    }
    case "settings":
      if(p?.dialog.classList.contains("ws-search")) dismiss();
      return editor(settingsForm(data));
    case "jump":
      filters.tasks=id==="plan"?{range:"today"}:{status:id};
      keep("filters.tasks",filters.tasks);
      return show("tasks");
    case "featureTask":
      return editor(taskForm(data,p.id,null,{},id),r=>details("task",r.taskId));
    case "stage":{
      const target=task(p.id);
      const picker=p.body.querySelector(".ws-picker");
      picker.open=false;
      picker.firstElementChild.focus();
      if(id==="blocked") return editor({title:tr("标记阻塞","Block task"),
        html:field("summary",tr("阻塞原因","Blocker"),target.stage==="blocked"?target.summary:"","text","required autofocus"),
        command:({summary})=>({op:"progress",taskId:p.id,stage:id,summary})});
      if(id!==target.development) return save({op:"progress",taskId:p.id,stage:id});
      return;
    }
    case "sync":return synchronize(id);
    case "tab":
      if(p.tab===id) return;
      p.tab=id;
      p.body.scrollTop=0;
      return drawDetails(p);
    case "task":case "project":
      if(p?.dialog.classList.contains("ws-search")) dismiss();
      return details(name,id);
    case "linked":return details("task",id,"linked");
    case "newProject":return editor(projectForm(),r=>details("project",r.projectId));
    case "archived":case "favorite":case "pinned":
      return save({op:"project",projectId:id,[name]:!project(id)[name]});
    case "newTask":case "sub":
      if (!data.projects.length) return editor(projectForm(),r=>run("newTask",r.projectId));
      return editor(taskForm(data,id || getFilter("tasks").projectId,name==="sub"?id:undefined),r=>details("task",r.taskId));
    case "edit":return editor(taskForm(data,null,null,task(id)));
    case "plan":return editor(planForm(task(id)));
    case "today":
      await save({op:"plan",taskId:id,planDate:dateKey()});
      if (p?.dialog.classList.contains("ws-search")) dismiss();
      return;
    case "verify":case "check":{
      const t=task(name==="check"?p.id:id);
      return editor(verifyForm(t,name==="check"?t.checks[Number(id)]:null),()=>{
        if(p?.kind==="task"){p.tab="checks";drawDetails(p);}
      });
    }
    case "newDelivery":return editor(deliveryForm(data,task(id)));
    case "deliveryUpdate":return editor(deliveryForm(data,task(delivery(id).taskId),delivery(id)));
    case "pause":{
      const {taskId,repo,environment,paused}=delivery(id);
      return save({op:"reminder",taskId,repo,environment,paused:!paused});
    }
  }
}

let syncing=false;
function synchronize(projectId) {
  if(syncing) return;
  const job=async()=>{
    syncing=true;
    const button=document.querySelector("dialog[open] [data-ws=sync]")||current?.main.querySelector("[data-ws=sync]");
    if(button) button.disabled=true;
    try {
      const result=await extension("sync",projectId?{projectId}:{});
      await reload(true);
      for(const panel of stack) if(panel.kind==="project" && panel.tab==="delivery") drawDetails(panel);
      const done=tr("已更新 ","Updated ")+(result.updated||0)+" / "+(result.synced||0);
      const warning=[result.warnings||[]].flat().join(" · ");
      notify([done,warning].filter(Boolean).join(" · "),warning?"warn":"ok");
      return done;
    } finally {
      syncing=false;
      if(button) button.disabled=false;
    }
  };
  return feedback(tr("正在同步","Syncing"),job);
}
