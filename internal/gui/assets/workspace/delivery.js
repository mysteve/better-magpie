import {tr,esc,icon,action,heading,empty,badge,deliveries,stamp,filterChip,projectOptions,segments,count} from "./parts.js";
import {latestDeliveries,repositoryState} from "./model.js";

function link(url,label) {
  try {
    const parsed=new URL(url);
    if(["http:","https:"].includes(parsed.protocol)) {
      return `<a class="ws-external" href="${esc(parsed.href)}" target="_blank" rel="noopener noreferrer">${esc(label)} ${icon("arrow",13)}</a>`;
    }
  } catch {}
  return esc(label);
}
function repoBadge(d) {
  return badge(d.dirty?"uncommitted":d.aheadCount>0?"unpushed":d.status||"unknown",deliveries());
}
function pipeline(d) {
  const labels={running:tr("运行中","Running"),passed:tr("已通过","Passed"),failed:tr("流水线失败","Pipeline failed"),unknown:tr("流水线未知","Pipeline unknown")};
  const key=d.pipelineStatus||"unknown";
  return badge(key,labels);
}
export function deliveryRow(d,controls=false) {
  const mr=d.mrUrl||d.mr;
  const source=[d.syncSource,stamp(d.syncedAt)].filter(Boolean).join(" · ");
  return `<div class="ws-delivery">
    <div><strong>${esc(d.repo || tr("未关联仓库","No repository"))}</strong>
      <div class="ws-line">${repoBadge(d)}${d.paused?count(tr("已暂停","Paused")):""}</div>
      ${d.aheadCount>0?`<small>${tr("领先提交","Ahead")} · ${esc(d.aheadCount)}</small>`:""}</div>
    <div><code>${esc(d.branch||"—")}</code><small>${esc(d.commit||"—")}</small>
      ${mr?link(mr,d.mr&&!/^https?:/i.test(d.mr)?d.mr:tr("合并请求","MR / PR")):""}</div>
    <div>${pipeline(d)} ${d.pipelineUrl?link(d.pipelineUrl,tr("查看","View")):""}
      ${d.pipelineError?`<details class="ws-error" data-remember="pipeline-${esc(d.id)}"><summary>${tr("失败原因","Failure details")}</summary><p>${esc(d.pipelineError)}</p></details>`:""}</div>
    <div>${esc([d.environment,d.version].filter(Boolean).join(" · ")||"—")}
      <small>${esc(source||tr("未同步","Not synced"))}</small>
      ${d.syncWarning?`<small class="ws-warn-note">${esc(d.syncWarning)}</small>`:""}</div>
    ${d.summary?`<p>${esc(d.summary)}</p>`:""}
    ${controls?`<div class="ws-line">${d.id?action("pause",d.paused?tr("恢复提醒","Resume"):tr("暂停提醒","Pause reminders"),d.id,"ws-quiet")+action("deliveryUpdate",tr("更新","Update"),d.id,"ws-quiet"):action("newDelivery",tr("记录交付","Record delivery"),d.taskId)}
      ${action("linked",tr("前往任务详情","Task details"),d.taskId,"ws-quiet","arrow")}</div>`:""}
  </div>`;
}
export const syncButton=(id="")=>action("sync",tr("同步远端状态","Sync remote status"),id,"ws-primary","sync");
function summary(repos) {
  const n=repos.length;
  if(n===1) {
    const {newest:d}=repos[0];
    return repoBadge(d)+(d.pipelineStatus?pipeline(d):"");
  }
  const ratio=key=>repos.filter(r=>r[key]).length+"/"+n;
  return `<span class="ws-rollup">${n} ${tr("仓库","repos")} · ${tr("已推送","Pushed")} ${ratio("pushed")} · ${tr("已合并","Merged")} ${ratio("merged")}</span>`+
    (repos.some(r=>r.failed)?badge("failed",deliveries()):"");
}
export function deliveryTable(tasks,events,project,status="") {
  const pending=[],history=[],grouped=new Map();
  for(const d of latestDeliveries(events)) {
    if(!grouped.has(d.taskId)) grouped.set(d.taskId,new Map());
    const repos=grouped.get(d.taskId);
    if(!repos.has(d.repo)) repos.set(d.repo,[]);
    repos.get(d.repo).push(d);
  }
  const columns=[tr("仓库 / 状态","Repository"),tr("分支 / 提交","Branch / SHA"),tr("流水线","Pipeline"),tr("环境 / 版本","Environment / version")];
  for(const task of tasks) {
    const p=project(task);
    if(task.stage==="cancelled" || p.deliveryTemplate==="none") continue;
    const rows=[...grouped.get(task.id)?.values()||[]];
    if(!rows.length && task.stage==="completed") rows.push([{taskId:task.id,repo:p.repo,status:"unknown"}]);
    const repos=rows.map(items=>repositoryState(items,p));
    if(!repos.length || status && !repos.some(r=>r.filter===status)) continue;
    const target=repos.every(r=>r.done)?history:pending;
    target.push(`<details class="ws-shipment" data-remember="${esc(task.id)}">
      <summary>${icon("right")}<span class="ws-body"><strong>${esc(task.title)}</strong><small>${esc(p.name)}</small></span>
        <span class="ws-line">${summary(repos)}</span></summary>
      <div class="ws-subtable"><div class="ws-columns">${columns.map(label=>`<small>${label}</small>`).join("")}</div>
        ${rows.flat().map(d=>deliveryRow(d,true)).join("")}</div></details>`);
  }
  return `<section class="ws-panel ws-shipments">${pending.join("")||empty(tr("暂无待交付任务","No outstanding deliveries"))}</section>`+
    (history.length?`<details class="ws-done ws-panel" data-remember="history"><summary>${tr("历史已交付","Delivery history")} ${count(history.length)}</summary>${history.join("")}</details>`:"");
}
export function deliveryView({mains,projects,project,state},f) {
  const labels=deliveries();
  const options={"":tr("全部","All"),uncommitted:labels.uncommitted,unpushed:labels.unpushed,pending:labels.pending,merged:tr("待部署","Awaiting deployment"),failed:tr("异常","Issues")};
  const status=Object.hasOwn(options,f.status)?f.status:"";
  return heading(tr("交付看板","Delivery board"),(mains.length?action("newDelivery",tr("记录交付","Record delivery"),"","","plus"):"")+syncButton())+
    `<div class="ws-filters">${segments("status",options,status,tr("交付状态","Delivery status"))}
    ${filterChip("projectId",{"":tr("全部项目","All projects"),...projectOptions(projects)},f.projectId)}</div>`+
    deliveryTable(mains.filter(t=>!f.projectId||t.projectId===f.projectId),state.deliveries,project,status);
}
