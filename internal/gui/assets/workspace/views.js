import {tr,esc,stamp,stage,deliveries,badge,icon,action,heading,empty,folder,count,progress,filterChip,segments,projectOptions,taskRow} from "./parts.js";
import {dateKey,lane,byRecent,totals,todayGroups} from "./model.js";

const section = (title,n,extra="") => `<div class="ws-section"><h2>${title} ${n===null?"":count(n)}</h2>${extra}</div>`;
const add = (key,title,id="") => action(key,title,id,"ws-primary","plus");
const mcp = () => action("mcp",tr("MCP 接入","MCP setup"),"","","plug");
const go = (key,title) => action("go",title,key,"ws-quiet","arrow");
function projectFilter(projects,picked) {
  return filterChip("projectId",{"":tr("全部项目","All projects"),...projectOptions(projects)},picked);
}
function switchView(items,picked) {
  return segments("layout",items,picked,tr("视图","Layout"));
}

export function todayView({projects,mains,project,state}) {
  const tracked=new Set(projects.filter(p=>p.deliveryTemplate!=="none").map(p=>p.id));
  const {plan,done,alerts,suggestions,concerns,pipelineFailures} = todayGroups(mains,state.deliveries.filter(d=>!d.projectId||tracked.has(d.projectId)));
  const recent = [...projects].sort(byRecent).slice(0,4);
  const idea = suggestions[0];
  const labels = {...stage(),...deliveries(),failed:tr("交付异常","Delivery issue"),carry:tr("昨日遗留","Carried over"),overdue:tr("已逾期","Overdue"),merged:tr("已合并，待部署","Merged, awaiting deployment")};
  const concern=t=>{
    const key=concerns.get(t.id);
    return badge(key,key==="failed" && pipelineFailures.has(t.id)?{failed:tr("流水线失败","Pipeline failed")}:labels);
  };
  const day = new Date().toLocaleDateString(document.documentElement.lang || undefined,{month:"short",day:"numeric",weekday:"short"});
  const create = projects.length ? add("newTask",tr("安排任务","Plan task")) : add("newProject",tr("新建项目","New project"));
  return heading(tr("今日工作台","Daily workspace"),create,`<small class="ws-line">${icon("date")} ${esc(day)}</small>`) +
    `<div class="ws-summary">${[[plan,"plan",tr("今日计划","Planned")],[mains.filter(t=>t.stage==="blocked"),"blocked",tr("已阻塞","Blocked")],[mains.filter(t=>lane(t)===2 && t.stage!=="blocked"),"checks",tr("待验证与修复","Verify & fix")]].filter(([items])=>items.length).map(([items,id,label])=>action("jump",label+"  "+items.length,id,"ws-quiet")).join("")}</div>
    <div class="ws-dashboard"><section><div class="ws-panel ws-plan">${section(tr("今日计划","Today's plan"),plan.length,go("tasks",tr("全部任务","All tasks")))}
      <div data-sort>${plan.map(t=>{
        const k = concerns.get(t.id);
        const alert = k && k!==t.stage && k!=="overdue" ? concern(t) : "";
        return taskRow(t,project(t),{draggable:true,extra:alert});
      }).join("") || empty(projects.length ? tr("今天还没有安排任务","Nothing planned for today") : tr("添加第一个项目，开始安排工作","Create a project to plan your work"),
        projects.length && mains.some(t=>!["cancelled","completed"].includes(t.stage)) ? action("choose",tr("从已有任务添加","Add existing tasks"),"","ws-quiet","plus") : "","date")}</div>
      ${done.length ? `<details class="ws-done" data-remember="done"><summary>${tr("今日已完成","Completed today")} ${count(done.length)}</summary>
        ${done.map(t=>taskRow(t,project(t),{compact:true})).join("")}</details>`:""}
      </div>${idea?`<div class="ws-idea"><span class="ws-bot" aria-hidden="true">${icon("task",30)}</span><button data-ws="task" data-id="${idea.id}" class="ws-body"><small>${tr("下一步建议","Suggested next step")}</small><strong>${esc(idea.next||idea.title)}</strong></button>${action("today",tr("加入今天","Add today"),idea.id,"ws-primary","plus")}</div>`:""}
    </section><aside>
      <section class="ws-panel">${section(tr("需要关注","Needs attention"),alerts.length)}
        ${alerts.map(t=>`<button type="button" class="ws-recent" data-ws="task" data-id="${t.id}">
          <span class="ws-symbol">${icon("alert")}</span><span class="ws-body"><strong>${esc(t.title)}</strong>
          <small>${esc(project(t)?.name)}</small></span>${concern(t)}${icon("right")}</button>`).join("") ||
          `<div class="ws-calm">${icon("done")} ${tr("暂无需要关注的事项","Nothing needs attention")}</div>`}
      </section><section class="ws-panel">${section(tr("最近项目","Recent projects"),null)}
        ${recent.map(p=>`<button type="button" class="ws-recent" data-ws="project" data-id="${p.id}">${folder(p.id)}<strong>${esc(p.name)}</strong><small>${mains.filter(t=>t.projectId===p.id && !["cancelled","completed"].includes(t.stage)).length} ${tr("未完成","open")}</small>${icon("right")}</button>`).join("") ||
          `<div class="ws-calm">${tr("暂无项目","No projects yet")}</div>`}
      </section></aside></div>`;
}

export function tasksView({mains,projects,project},f) {
  const list=f.layout==="list", today=dateKey();
  const filtered=mains.filter(t=>(!f.projectId || t.projectId===f.projectId) && (!f.feature || t.feature===f.feature) &&
    (f.stage ? f.stage===t.stage : t.stage!=="cancelled") &&
    (!f.status || (f.status==="blocked"?t.stage==="blocked":t.stage!=="blocked" && lane(t)==={active:1,checks:2,complete:3}[f.status])) &&
    (!f.q || [t.title,t.next,t.summary,t.feature,project(t)?.name].join(" ").toLocaleLowerCase().includes(f.q.toLocaleLowerCase())) && (!f.range || (f.range==="today" ? t.planDate===today :
      f.range==="late" ? t.dueDate && t.dueDate<today && t.stage!=="completed" : dateKey(t.updatedAt)===today)));
  const features=Object.fromEntries(mains.filter(t=>t.feature).map(t=>[t.feature,t.feature]));
  const rows=(arr,card=false)=>arr.map(t=>taskRow(t,project(t),{card,draggable:true})).join("");
  const titles=[tr("待开始","Planned"),tr("进行中","In progress"),tr("验证与修复","Verify & fix"),tr("已完成","Completed")];
  const sorted=filtered.sort((a,b)=>Number(b.stage==="blocked")-Number(a.stage==="blocked"));
  const board=titles.map((name,i)=>{
    const items=sorted.filter(t=>lane(t)===i);
    return `<section class="ws-lane" data-sort>${section(name,items.length)}${rows(items,true) ||
      (i===0 ? action("newTask",tr("新建任务","New task"),f.projectId,"ws-quiet","plus") : "")}</section>`;
  }).join("");
  return heading(tr("任务管理","Task board"),mcp()+add("newTask",tr("新建任务","New task"),f.projectId)) +
    `<div class="ws-filters">${segments("status",{"":tr("全部","All"),active:tr("进行中","In progress"),checks:tr("待验证与修复","Verify & fix"),blocked:tr("已阻塞","Blocked"),complete:tr("已完成","Completed")},f.status||"",tr("任务状态","Task status"))}
      ${switchView({board:tr("看板","Board"),list:tr("列表","List")},f.layout||"board")}</div>
    <div class="ws-filters">${projectFilter(projects,f.projectId)}
      ${filterChip("feature",{"":tr("全部功能","All features"),...features},f.feature)}
      ${filterChip("stage",{"":tr("全部阶段","All stages"),...stage()},f.stage)}
      ${filterChip("range",{"":tr("全部时间","Any date"),today:tr("今日计划","Today's plan"),late:tr("已逾期","Overdue"),changed:tr("今日更新","Updated today")},f.range)}
      <label class="ws-query">${icon("search")}<input type="search" value="${esc(f.q)}" aria-label="${tr("搜索任务","Search tasks")}" placeholder="${tr("搜索任务","Search tasks")}"></label></div>
      ${list || f.stage==="cancelled" ? `<section class="ws-panel" data-sort>${rows(sorted) || empty(tr("暂无匹配任务","No matching tasks"))}</section>` : `<div class="ws-board">${board}</div>`}`;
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
    return `<button type="button" data-ws="project" data-id="${p.id}" class="ws-project" data-item="project-${esc(p.id)}">
      <span class="ws-line">${folder(p.id,n)}<span class="ws-body"><strong>${p.pinned?"◆ ":""}${p.favorite?"★ ":""}${esc(p.name)}</strong>
        <small>${n} ${tr("项未完成","open")}${issues ? " · "+issues+" "+tr("项异常","issues"):""}</small></span></span>
      ${progress(totals(tasks))}<small>${stamp(p.updatedAt)}</small></button>`;
  };
  return heading(tr("项目管理","Project overview"),mcp()+add("newProject",tr("新建项目","New project"))) +
    `<div class="ws-filters">${segments("status",{"":tr("活跃项目","Active"),star:tr("收藏","Favorites"),archived:tr("已归档","Archived")},f.status||"",tr("项目状态","Project status"))}
    ${switchView({list:tr("列表","List"),card:tr("卡片","Cards")},f.layout||"list")}</div>`+
    ([...groups].map(([name,arr])=>section(esc(name),arr.length)+
      `<section class="${f.layout==="card"?"ws-grid":"ws-panel ws-projects"}">${arr.map(row).join("")}</section>`).join("") ||
      empty(tr("暂无项目","No projects yet"),"","work"));
}

export {deliveryView} from "./delivery.js";
