import {tr,esc,stamp,stage,deliveries,badge,icon,action,iconBtn,heading,empty,folder,count,progress,select,projectOptions,taskRow} from "./parts.js";
import {dateKey,lane,byRecent,latestDeliveries,totals,todayGroups} from "./model.js";

const section = (title,n,extra="") => `<div class="ws-section"><h2>${title} ${n===null?"":count(n)}</h2>${extra}</div>`;
const add = (key,title,id="") => action(key,title,id,"ws-primary","plus");
const go = (key,title) => action("go",title,key,"ws-quiet","arrow");
function projectFilter(projects,picked) {
  return select("projectId",{"":tr("全部项目","All projects"),...projectOptions(projects)},picked);
}
function switchView(items,picked) {
  return `<div class="ws-switch">${Object.entries(items).map(([key,label]) =>
    `<button type="button" data-id="${key}" data-ws="layout" aria-label="${label}" title="${label}" aria-pressed="${key===picked}">${icon(key)}</button>`).join("")}</div>`;
}

export function todayView({projects,mains,project,state}) {
  const {plan,done,alerts,suggestions,concerns} = todayGroups(mains,state.deliveries);
  const recent = [...projects].sort(byRecent).slice(0,4);
  const idea = suggestions[0];
  const labels = {...stage(),...deliveries(),carry:tr("昨日遗留","Carried over"),overdue:tr("已逾期","Overdue"),merged:tr("已合并，待部署","Merged, awaiting deployment")};
  const day = new Date().toLocaleDateString(document.documentElement.lang || undefined,{month:"short",day:"numeric",weekday:"short"});
  const create = projects.length ? add("newTask",tr("安排任务","Plan task")) : add("newProject",tr("新建项目","New project"));
  return heading(tr("今日工作台","Daily workspace"),create,`<small class="ws-line">${icon("date")} ${esc(day)}</small>`) +
    `<div class="ws-dashboard"><section>${section(tr("今日计划","Today's plan"),plan.length,go("tasks",tr("全部任务","All tasks")))}
      <div data-sort>${plan.map(t=>{
        const k = concerns.get(t.id);
        const alert = k && k!==t.stage && k!=="overdue" ? badge(k,labels) : "";
        return taskRow(t,project(t),{draggable:true,extra:`<div class="ws-tail">${alert}${iconBtn("plan",tr("调整排期","Reschedule"),"date",t.id)}</div>`});
      }).join("") || empty(projects.length ? tr("今天还没有安排任务","Nothing planned for today") : tr("添加第一个项目，开始安排工作","Create a project to plan your work"),
        projects.length && mains.some(t=>!["cancelled","completed"].includes(t.stage)) ? action("choose",tr("从已有任务添加","Add existing tasks"),"","ws-quiet","plus") : "","date")}</div>
      ${done.length ? `<details class="ws-done"><summary>${tr("今日已完成","Completed today")} ${count(done.length)}</summary>
        ${done.map(t=>taskRow(t,project(t),{compact:true})).join("")}</details>`:""}
      ${idea?`<div class="ws-idea"><i aria-hidden="true"></i><button data-ws="task" data-id="${idea.id}" class="ws-body"><small>${tr("下一步建议","Suggested next step")}</small><strong>${esc(idea.next||idea.title)}</strong></button>${action("today",tr("加入今天","Add today"),idea.id,"","plus")}</div>`:""}
    </section><aside>
      <section class="ws-panel">${section(tr("需要关注","Needs attention"),alerts.length)}
        ${alerts.map(t=>`<button type="button" class="ws-recent" data-ws="task" data-id="${t.id}">
          <span class="ws-symbol">${icon("alert")}</span><span class="ws-body"><strong>${esc(t.title)}</strong>
          <small>${esc(project(t)?.name)} · ${esc(labels[concerns.get(t.id)])}</small></span>${icon("right")}</button>`).join("") ||
          `<div class="ws-calm">${icon("done")} ${tr("暂无需要关注的事项","Nothing needs attention")}</div>`}
      </section><section class="ws-panel">${section(tr("最近项目","Recent projects"),null)}
        ${recent.map(p=>`<button type="button" class="ws-recent" data-ws="project" data-id="${p.id}">${folder(p.id)}<strong>${esc(p.name)}</strong>${icon("right")}</button>`).join("") ||
          `<div class="ws-calm">${tr("暂无项目","No projects yet")}</div>`}
      </section></aside></div>`;
}

export function tasksView({mains,projects,project},f) {
  const list=f.layout==="list", today=dateKey();
  const filtered=mains.filter(t=>(!f.projectId || t.projectId===f.projectId) && (!f.feature || t.feature===f.feature) &&
    (f.stage ? f.stage===t.stage : t.stage!=="cancelled") && (!f.range || (f.range==="today" ? t.planDate===today :
      f.range==="late" ? t.dueDate && t.dueDate<today && t.stage!=="completed" : dateKey(t.updatedAt)===today)));
  const features=Object.fromEntries(mains.filter(t=>t.feature).map(t=>[t.feature,t.feature]));
  const rows=(arr,card=false)=>arr.map(t=>taskRow(t,project(t),{card,draggable:true,extra:card?
    `<div class="ws-foot"><small>${esc(t.planDate || stamp(t.updatedAt))}</small>${iconBtn("plan",tr("调整排期","Reschedule"),"date",t.id)}</div>`:
    iconBtn("plan",tr("调整排期","Reschedule"),"date",t.id)})).join("");
  const titles=[tr("待开始","Planned"),tr("进行中","In progress"),tr("验证与修复","Verify & fix"),tr("已完成","Completed")];
  const sorted=filtered.sort((a,b)=>Number(b.stage==="blocked")-Number(a.stage==="blocked"));
  const board=titles.map((name,i)=>{
    const items=sorted.filter(t=>lane(t)===i);
    return `<section class="ws-lane" data-sort>${section(name,items.length)}${rows(items,true) ||
      (i===0 ? action("newTask",tr("新建任务","New task"),f.projectId,"ws-quiet","plus") : "")}</section>`;
  }).join("");
  return heading(tr("任务管理","Task board"),add("newTask",tr("新建任务","New task"),f.projectId)) +
    `<div class="ws-filters">${projectFilter(projects,f.projectId)}
      ${select("feature",{"":tr("全部功能","All features"),...features},f.feature)}
      ${select("stage",{"":tr("全部阶段","All stages"),...stage()},f.stage)}
      ${select("range",{"":tr("全部时间","Any date"),today:tr("今日计划","Today's plan"),late:tr("已逾期","Overdue"),changed:tr("今日更新","Updated today")},f.range)}
      ${switchView({board:tr("看板","Board"),list:tr("列表","List")},f.layout||"board")}</div>
      ${list || f.stage==="cancelled" ? `<section data-sort>${rows(sorted) || empty(tr("暂无匹配任务","No matching tasks"))}</section>` : `<div class="ws-board">${board}</div>`}`;
}

export function projectsView({state},f) {
  const projects=state.projects.filter(p=>f.status==="archived"?p.archived:!p.archived && (f.status!=="star" || p.favorite));
  const groups=new Map();
  for (const p of projects.sort((a,b)=>Number(b.pinned)-Number(a.pinned) || Number(b.favorite)-Number(a.favorite) || byRecent(a,b))) {
    const g=p.pinned ? tr("置顶","Pinned") : p.group || tr("未分组","Ungrouped");
    if (!groups.has(g)) groups.set(g,[]);
    groups.get(g).push(p);
  }
  const row=p=>{
    const tasks=state.tasks.filter(t=>t.projectId===p.id && !t.parentId && t.stage!=="cancelled");
    const n=tasks.filter(t=>t.stage!=="completed").length;
    const issues=tasks.filter(t=>["blocked","fix"].includes(t.stage)).length;
    return `<button type="button" data-ws="project" data-id="${p.id}" class="ws-project">
      <span class="ws-line">${folder(p.id)}<span class="ws-body"><strong>${p.favorite?"★ ":""}${esc(p.name)}</strong>
        <small>${n} ${tr("项未完成","open")}${issues ? " · "+issues+" "+tr("项异常","issues"):""}</small></span></span>
      ${progress(totals(tasks))}<small>${stamp(p.updatedAt)}</small></button>`;
  };
  return heading(tr("项目管理","Project overview"),add("newProject",tr("新建项目","New project"))) +
    `<div class="ws-filters">${select("status",{"":tr("活跃项目","Active"),star:tr("收藏","Favorites"),archived:tr("已归档","Archived")},f.status)}
    ${switchView({list:tr("列表","List"),card:tr("卡片","Cards")},f.layout||"list")}</div>`+
    ([...groups].map(([name,arr])=>section(esc(name),arr.length)+
      `<section class="${f.layout==="card"?"ws-grid":""}">${arr.map(row).join("")}</section>`).join("") ||
      empty(tr("暂无项目","No projects yet"),"","work"));
}

export function deliveryRow(d) {
  return `<div class="ws-delivery"><div class="ws-line">${badge(d.status,deliveries())}<strong>${esc(d.repo || tr("未关联仓库","No repository"))}</strong>
    ${d.paused ? count(tr("已暂停","Paused")) : ""}</div><small>${esc([d.branch,d.commit,d.mr,d.environment,d.version].filter(Boolean).join(" · "))}</small>
    ${d.summary ? `<p>${esc(d.summary)}</p>`:""}</div>`;
}
export function deliveryView({mains,projects,project,state},f) {
  const latest=latestDeliveries(state.deliveries);
  const rows=mains.filter(t=>t.stage!=="cancelled" && (!f.projectId || f.projectId===t.projectId)).map(t=>{
    const items=latest.filter(d=>d.taskId===t.id);
    if (!items.length && t.stage==="completed") items.push({status:"unknown",repo:project(t)?.repo});
    if (!items.length || f.status && !items.some(d=>d.status===f.status)) return "";
    return `<button type="button" data-ws="linked" data-id="${t.id}" class="ws-delivery-row"><span class="ws-body"><strong>${esc(t.title)}</strong><small>${esc(project(t)?.name)}</small></span>
      <div>${items.map(deliveryRow).join("")}</div>${icon("right")}</button>`;
  }).join("");
  return heading(tr("交付看板","Delivery board"),mains.length?add("newDelivery",tr("记录交付","Record delivery")):"")+
    `<div class="ws-filters">${projectFilter(projects,f.projectId)}${select("status",{"":tr("全部状态","All statuses"),...deliveries()},f.status)}</div>`+
    (rows || empty(tr("暂无交付记录","No deliveries yet")));
}
