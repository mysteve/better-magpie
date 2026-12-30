import {dateKey} from "./model.js";
import {tr,zh,esc,iconBtn,action,field,heading,imageSrc} from "./parts.js";
import {todayView,tasksView,projectsView,deliveryView} from "./views.js";
import {projectDetails,taskDetails,results} from "./details.js";
import {taskForm,projectForm,planForm,deliveryForm,verifyForm,settingsForm} from "./forms.js";

const views={today:todayView,tasks:tasksView,projects:projectsView,delivery:deliveryView};
let current, data, serial=0, timer, drag, day;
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
  const token=++serial, snapshot=await api("workspace");
  if (token!==serial) return;
  if (!force && (drag || stack.length || document.activeElement?.matches(".ws-main :is(select,input,textarea)") || snapshot===data?.state && day===dateKey())) return;
  const previous=data;
  data=context(snapshot);
  day=dateKey();
  if (current && !current.main.hidden) await paint(previous);
}
function updateLater() {
  clearTimeout(timer);
  if(!current) return;
  timer=setTimeout(async ()=>{
    try {
      if (current && !document.hidden && !stack.length && !drag && !current.main.querySelector(".wr-editor,textarea:focus")) await reload();
    } catch(err) {notify(err.message,"err");}
    finally {updateLater();}
  },6000);
}
function getFilter(key) {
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
    const {renderReports}=await import("./reports.js");
    if (main.hidden) return;
    const fresh=document.createElement("div");
    fresh.className="ws-main";
    root.replaceWith(fresh);
    renderReports(fresh,data.state,{openTask:id=>run("task",id),escape:esc,dateKey,notify,zh:zh(),heading});
    return;
  }
  const old=new Map([...root.querySelectorAll("[data-item]")].map(e=>[e.dataset.item,e.getBoundingClientRect()]));
  const open=root.querySelector(".ws-done")?.open;
  const y=main.scrollTop;
  const focused=document.activeElement?.closest("[data-ws]");
  const focus=root.contains(focused) && [focused.dataset.ws,focused.dataset.id];
  root.innerHTML=views[key](data,getFilter(key));
  if(open && root.querySelector(".ws-done")) root.querySelector(".ws-done").open=true;
  main.scrollTop=y;
  if(focus) [...root.querySelectorAll("[data-ws]")].find(el=>el.dataset.ws===focus[0] && el.dataset.id===focus[1])?.focus({preventScroll:true});
  if(!old.size || calm() || !Element.prototype.animate) return;
  const before=new Map(previous?.state.tasks.map(t=>[t.id,t.updatedAt]));
  for(const el of root.querySelectorAll("[data-item]")) {
    const id=el.dataset.item, from=old.get(id), to=el.getBoundingClientRect();
    if(!to.width || to.bottom<0 || to.top>innerHeight) continue;
    const dx=from?.width ? from.left-to.left : 0, dy=from?.width ? from.top-to.top : 5;
    const changed=before.get(id)!==task(id)?.updatedAt;
    if(dx || dy || changed) el.animate([
      {transform:`translate(${dx}px,${dy}px)`,opacity:from?1:0,background:changed?"var(--ws-soft)":""},
      {transform:"none",opacity:1}
    ],{duration:changed?320:210,easing:"cubic-bezier(.2,.75,.25,1)"});
  }
}
function sortEvents(main) {
  main.ondragstart=e=>{
    drag=e.target.closest("[data-item][draggable=true]");
    if (drag) {e.dataTransfer.effectAllowed="move";e.dataTransfer.setData("text/plain",drag.dataset.item);}
  };
  main.ondragover=e=>{if(drag && drag.parentElement===e.target.closest("[data-sort]")) e.preventDefault();};
  main.ondragend=()=>{drag=null;};
  main.ondrop=e=>{
    const el=e.target.closest("[data-item]");
    if (!drag || !el || drag===el || drag.parentElement!==el.parentElement) return;
    e.preventDefault();
    const ids=[...el.parentElement.querySelectorAll("[data-item]")].map(row=>row.dataset.item);
    const dest=ids.indexOf(el.dataset.item);
    ids.splice(ids.indexOf(drag.dataset.item),1);
    ids.splice(dest,0,drag.dataset.item);
    drag=null;
    save({op:"reorder",order:ids}).catch(statusErr);
  };
}
export async function open(main,key) {
  current={main,key};
  if (!main.querySelector(".ws-main")) {
    main.innerHTML='<div class="ws-main"></div>';
    main.addEventListener("click",click);
    main.onchange=e=>{
      if(!e.target.closest(".ws-filters")) return;
      const f=getFilter(key);
      f[e.target.name]=e.target.value;
      keep("filters."+key,f);
      paint(data);
    };
    sortEvents(main);
  }
  await reload(true);
  updateLater();
}
export function leave(key) {
  if (current?.key===key) {
    current=null;
    clearTimeout(timer);
    drag=null;
  }
}
export async function invoke(action) {
  if (action==="reload") {
    await reload(true);
    return tr("工作数据已刷新","Workspace refreshed");
  }
  if(!data || !current) await reload(true);
  await run(action);
}

function surface(title,kind="") {
  const dialog=document.createElement("dialog");
  dialog.className="ws-dialog "+kind;
  dialog.setAttribute("aria-label",title);
  const trigger=document.activeElement;
  dialog.innerHTML=`<div class="ws-shell"><header><h3>${esc(title)}</h3>
    ${kind==="ws-drawer"?iconBtn("expand",tr("展开或收起","Expand or restore"),"expand"):""}
    ${iconBtn("close",tr("关闭","Close"),"close")}</header><div class="ws-content"></div></div>`;
  const panel={dialog,body:dialog.querySelector(".ws-content"),trigger};
  stack.push(panel);
  dialog.addEventListener("click",click);
  dialog.oncancel=e=>{e.preventDefault();dismiss();};
  dialog.onpointerdown=e=>{if(e.target===dialog) dismiss();};
  document.body.append(dialog);
  return panel;
}
function dismiss(all=false) {
  do {
    const p=stack.pop();
    if (!p) return;
    p.dialog.close();
    p.dialog.remove();
    if(p.trigger?.isConnected) p.trigger.focus({preventScroll:true});
    else if (current && p.trigger?.dataset.ws) {
      const {ws,id}=p.trigger.dataset;
      [...current.main.querySelectorAll("[data-ws]")].find(el=>el.dataset.ws===ws && el.dataset.id===id)?.focus({preventScroll:true});
    }
  } while(all && top());
}
function details(kind,id,tab="work") {
  const p=surface(kind==="task"?tr("任务详情","Task details"):tr("项目详情","Project details"),"ws-drawer");
  Object.assign(p,{kind,id,tab});
  drawDetails(p);
  p.dialog.showModal();
}
function drawDetails(p) {
  const scroll=p.body.scrollTop;
  p.body.innerHTML=p.kind==="task"?taskDetails(data,task(p.id),p.tab):projectDetails(data,project(p.id));
  p.body.scrollTop=scroll;
}
async function save(command) {
  const result=await api("workspace",command);
  await reload(true);
  for (const p of stack) if (p.kind) drawDetails(p);
  return result;
}
function editor(spec,after) {
  const panel=surface(spec.title);
  panel.body.innerHTML=`<form>${spec.html}<p role="alert" class="ws-error" hidden></p><footer>
    ${action("close",tr("取消","Cancel"))}<button type="submit" class="ws-btn ws-primary">${tr("保存","Save")}</button></footer></form>`;
  const form=panel.body.firstElementChild;
  spec.setup?.(form);
  form.onsubmit=async e=>{
    e.preventDefault();
    const submit=form.querySelector('[type="submit"]');
    if(submit.disabled) return;
    submit.disabled=true;
    const error=form.querySelector(".ws-error");
    try {
      const all=new FormData(form), values=Object.fromEntries(all);
      const cmd=await spec.command(values,all);
      const result=await save(cmd);
      if(cmd.op==="settings") {
        keep("density",values.density);
        document.body.dataset.wsDensity=values.density;
      }
      if(top()!==panel) return;
      dismiss();
      after?.(result);
    } catch(err) {
      error.hidden=false;
      error.textContent=err.message;
      error.scrollIntoView({block:"nearest"});
    } finally {submit.disabled=false;}
  };
  panel.dialog.showModal();
}
function search(choose) {
  const title=choose?tr("从已有任务添加","Add existing tasks"):tr("搜索工作空间","Search workspace");
  const p=surface(title,"ws-search");
  p.body.innerHTML=field("q",title,"","search","autofocus")+'<div></div>';
  const input=p.body.querySelector("input");
  (input.oninput=()=>{p.body.lastElementChild.innerHTML=results(data,input.value,choose);})();
  input.onkeydown=e=>{if(e.key==="Enter") p.body.querySelector('[data-ws="task"],[data-ws="project"]')?.click();};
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
  const b=e.target.closest("[data-ws]");
  if(b) run(b.dataset.ws,b.dataset.id).catch(statusErr);
}
async function run(name,id) {
  const p=top();
  switch(name) {
    case "close":return dismiss();
    case "expand":return p.dialog.classList.toggle("ws-full");
    case "go":dismiss(true);return show(id);
    case "findSettings":dismiss(true);return findSettings();
    case "image":return preview(id);
    case "prev":return p.move(-1);
    case "next":return p.move(1);
    case "search":case "choose":return search(name==="choose");
    case "settings":
      if(p?.dialog.classList.contains("ws-search")) dismiss();
      return editor(settingsForm(data));
    case "layout":{
      const f=getFilter(current.key);
      f.layout=id;
      keep("filters."+current.key,f);
      return paint(data);
    }
    case "tab":p.tab=id;p.body.scrollTop=0;return drawDetails(p);
    case "task":case "project":
      if(p?.dialog.classList.contains("ws-search")) dismiss();
      return details(name,id);
    case "linked":return details("task",id,"linked");
    case "newProject":return editor(projectForm(),r=>details("project",r.projectId));
    case "editProject":return editor(projectForm(project(id)));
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
