import {tr,esc,action,segments,icon,badge,verdicts,stage,progress,folder,taskRow,timeline,stamp,empty,count} from "./parts.js";
import {totals,latestDeliveries,byRecent} from "./model.js";
import {deliveryRow,deliveryTable,syncButton} from "./delivery.js";

export function projectDetails({state},p,tab) {
  const tasks=state.tasks.filter(t=>t.projectId===p.id && !t.parentId && t.stage!=="cancelled");
  const groups=new Map();
  for (const task of tasks) {
    const group=task.feature || tr("项目任务","Tasks");
    if (!groups.has(group)) groups.set(group,[]);
    groups.get(group).push(task);
  }
  const toggle=(k,on,off)=>action(k,p[k]?on:off,p.id,"ws-quiet");
  const tabs={work:tr("功能进度","Features"),history:tr("工作记录","History"),delivery:tr("交付情况","Delivery"),settings:tr("项目设置","Project settings")};
  const title=`<div class="ws-fixed"><div class="ws-line">${folder(p.id)}<h2>${esc(p.name)}</h2></div>
    ${tab==="settings"?"":`<div class="ws-buttons">
      ${toggle("favorite",tr("取消收藏","Unfavorite"),tr("收藏","Favorite"))}
      ${toggle("pinned",tr("取消置顶","Unpin"),tr("置顶","Pin"))}
      ${toggle("archived",tr("恢复","Restore"),tr("归档","Archive"))}
    </div>${progress(totals(tasks))}`}${segments("project",tabs,tab,tr("项目详情","Project details"),{tabs:true})}</div>`;
  if(tab==="history") return title+timeline(state.records.filter(r=>r.projectId===p.id));
  if(tab==="delivery") return title+`<div class="ws-line">${syncButton(p.id)}<div class="ws-sync-status"></div></div>`+deliveryTable(tasks,state.deliveries,()=>p);
  if(tab==="settings") return title+`<section class="ws-mcp"></section>
    <form class="ws-project-form"><h3>${tr("项目信息","Project information")}</h3></form>`;
  return title+(!p.archived?action("newTask",tr("新建任务","New task"),p.id,"ws-primary","plus"):"")+
    ([...groups].map(([group,items])=>`<section class="ws-feature"><div class="ws-section"><h3>${esc(group)} ${count(items.length)}</h3>
      ${p.archived?"":action("featureTask",tr("新建任务","New task"),items[0].feature||"","ws-quiet","plus")}</div>
      ${progress(totals(items))}${items.map(t=>taskRow(t,null,{compact:true})).join("")}</section>`).join("") || empty(tr("暂无任务","No tasks yet")));
}
function picker(t) {
  const labels={...stage(),developed:tr("开发完成","Development complete")};
  const keys=["planned","analysis","developing","developed","blocked"];
  if(t.devTotal && t.devDone>=t.devTotal) keys.splice(4,0,"verifying");
  return `<details class="ws-picker"><summary aria-label="${tr("调整阶段","Change stage")}">${badge(t.stage)}${icon("down",13)}</summary>
    <div role="menu">${keys.map(k=>`<button type="button" role="menuitemradio" aria-checked="${t.development===k}" data-ws="stage" data-id="${k}">${badge(k,labels)}</button>`).join("")}</div></details>`;
}
export function taskDetails({state,project},t,tab) {
  const subs=state.tasks.filter(item=>item.parentId===t.id);
  const records=state.records.filter(r=>r.taskId===t.id || r.parentId===t.id);
  const main=t.parentId || t.id;
  const tabs={work:tr("工作记录","History"),...(!t.parentId?{subs:tr("子任务","Subtasks")} : {}),
    checks:tr("验证成果","Verification"),linked:tr("关联资料","Links")};
  const title=`<div class="ws-fixed">
    <div class="ws-line"><h2>${esc(t.title)}</h2>${picker(t)}</div>
    <div class="ws-line"><small>${esc([project(t)?.name,t.feature,t.dueDate&&tr("截止 ","Due ")+t.dueDate].filter(Boolean).join(" · "))}</small>
      ${t.parentId?action("task",tr("主任务","Parent"),t.parentId,"ws-quiet"):""}</div>
    ${progress(t)}
    <div class="ws-buttons">${action("edit",tr("更新进展","Update"),t.id,"ws-primary")}
      ${action("verify",tr("记录验证","Log check"),t.id)}
      ${t.parentId?"":action("plan",tr("调整排期","Reschedule"),t.id)}</div>
    ${segments("task",tabs,tab,tr("任务详情","Task details"),{tabs:true})}</div>`;
  if (tab==="checks") {
    const items=t.checks.map((item,i)=>`<button type="button" class="ws-check" data-ws="check" data-id="${i}">
      <span class="ws-body"><strong>${esc(item.name)}</strong><small>${esc(item.evidence)}</small></span>${badge(item.verdict,verdicts())}</button>`).join("");
    return title+`<section>${items || (t.skipReason?esc(t.skipReason):empty(tr("暂无检查项","No checks yet")))}</section>
      <h3>${tr("历次验证","Verification history")}</h3>${timeline(records.filter(r=>r.type==="verify"))}`;
  }
  if (tab==="subs") {
    return title+action("sub",tr("拆分子任务","New subtask"),t.id,"","plus")+
      `<section>${subs.map(task=>taskRow(task,null,{compact:true})).join("") || empty(tr("暂无子任务","No subtasks"))}</section>`;
  }
  if (tab==="linked") {
    const events=state.deliveries.filter(d=>d.taskId===main).sort(byRecent);
    const sessions=[...new Set(records.map(r=>[r.assistant,r.sessionId].filter(Boolean).join(" · ")).filter(Boolean))];
    const latest=latestDeliveries([...events].reverse()).map(d=>`<div class="ws-panel">${deliveryRow(d)}
      <div class="ws-line">${action("deliveryUpdate",tr("更新","Update"),d.id,"ws-quiet")}
      ${action("pause",d.paused?tr("恢复提醒","Resume"):tr("暂停提醒","Pause reminders"),d.id,"ws-quiet")}</div></div>`).join("");
    return title+ action("newDelivery",tr("记录交付","Record delivery"),main,"","plus")+latest+
      (events.length?`<details><summary>${tr("交付历史","Delivery history")}</summary>${events.map(d=>`<small>${stamp(d.at)}</small>${deliveryRow(d)}`).join("")}</details>`:"")+
      (sessions.length?`<h3>${tr("关联会话","Sessions")}</h3>${sessions.map(s=>`<code>${esc(s)}</code>`).join("")}`:"");
  }
  return title+(t.summary?`<section><h3>${tr("最近进展","Progress")}</h3><p>${esc(t.summary)}</p></section>`:"")+
    (t.next?`<section><h3>${tr("下一步","Next step")}</h3><p>${esc(t.next)}</p></section>`:"")+
    `<h3>${tr("时间线","Timeline")}</h3>${timeline(records)}`;
}

export function results({state,project,mains},q,choose) {
  const matches = (...words) => words.filter(Boolean).join(" ").toLocaleLowerCase().includes(q.trim().toLocaleLowerCase());
  const tasks = choose ? mains.filter(t=>!["cancelled","completed"].includes(t.stage)) : state.tasks;
  const shortcuts = choose ? "" : [
    ["weekly",t("Weekly report"),"周报","週報","weekly report"],
    ["unpushed",t("Not pushed"),"未推送","unpushed","not pushed"],
  ].filter(([,label,...aliases])=>[label,...aliases].some(word=>matches(word)))
    .map(([key,label])=>action(key,label,"","ws-quiet")).join("");
  const links = choose ? "" : [
    ["tasks",tr("任务管理","Task board")],["projects",tr("项目管理","Project overview")],
    ["delivery",tr("交付看板","Delivery board")],["records",tr("工作记录和汇报","Work history and reports")],
    ["agents",tr("编程助手","Agents")],["providers",tr("模型与账号","Models and accounts")],
    ["usage",tr("用量与排错","Usage")],["library",tr("资源库","Library")],
  ].filter(([,name])=>matches(name)).map(([key,label])=>action("go",label,key,"ws-quiet")).join("")+
    action("settings",tr("工作管理设置","Work preferences"),"","ws-quiet")+action("findSettings",tr("查找设置","Find a setting"),"","ws-quiet");
  const matching = new Set(q ? state.records.filter(r=>matches(r.assistant,r.sessionId,r.summary,r.evidence,r.check)).map(r=>r.taskId) : []);
  return (choose?"":`<div class="ws-buttons">${shortcuts}${links}</div>`)+
    (choose?"":state.projects.filter(p=>matches(p.name,p.directory,p.group,...p.aliases||[])).slice(0,10)
      .map(p=>`<button class="ws-recent" data-ws="project" data-id="${p.id}">${folder(p.id)}${esc(p.name)}</button>`).join(""))+
    tasks.filter(t=>matches(t.title,t.feature,t.summary,t.next,project(t)?.name,stage()[t.stage])||matching.has(t.id))
      .sort(byRecent).slice(0,50).map(t=>taskRow(t,project(t),{compact:true,extra:choose?action("today",tr("加入今天","Add today"),t.id):""})).join("");
}
