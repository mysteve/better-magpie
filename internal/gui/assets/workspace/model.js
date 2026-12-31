// All dates in a plan are local calendar days. Event timestamps carry offsets.
export function dateKey(value = new Date()) {
  if (!value) return "";
  const d = new Date(value);
  return [d.getFullYear(), d.getMonth()+1, d.getDate()].map(v => String(v).padStart(2,"0")).join("-");
}
export function lane(t) {
  const key = t.stage === "blocked" ? t.previousStage : t.stage;
  if (key === "planned") return 0;
  if (["developed","verifying","fix","recheck"].includes(key)) return 2;
  return key === "completed" && t.stage !== "blocked" ? 3 : 1;
}
export function byRecent(a,b) {return Date.parse(b.updatedAt || b.at) - Date.parse(a.updatedAt || a.at);}
export function latestDeliveries(events) {
  const latest = new Map();
  for (const item of events) {
    const key = JSON.stringify([item.taskId,item.repo,item.environment || ""]);
    if (!latest.has(key) || byRecent(latest.get(key),item) >= 0) latest.set(key,item);
  }
  return [...latest.values()].sort(byRecent);
}
export function totals(items) {
  const counts = {devDone:0,devTotal:0,verifyDone:0,verifyTotal:0};
  for (const task of items) {
    if (task.parentId || task.stage === "cancelled") continue;
    for (const k in counts) counts[k] += task[k] || 0;
  }
  return counts;
}
export function todayGroups(tasks, deliveries, today = dateKey()) {
  const active = tasks.filter(t => !t.parentId && t.stage !== "cancelled");
  const plan = [], done = [], alerts = [], suggestions = [];
  const concerns = new Map(),pipelineFailures=new Set();
  for (const d of latestDeliveries(deliveries)) {
    const status=deliveryStatus(d);
    if (d.paused || !["failed","uncommitted","unpushed","merged"].includes(status)) continue;
    if(d.pipelineStatus==="failed") pipelineFailures.add(d.taskId);
    if (!concerns.has(d.taskId) || status==="failed") concerns.set(d.taskId,status);
  }
  for (const t of active) {
    const finished = t.stage === "completed";
    if (!finished && t.dueDate && t.dueDate < today) concerns.set(t.id,"overdue");
    if (!finished && t.planDate && t.planDate < today && !concerns.has(t.id)) concerns.set(t.id,"carry");
    if (t.stage === "blocked" || lane(t) === 2 && !concerns.has(t.id)) concerns.set(t.id,t.stage);
    if (!finished && t.planDate === today) plan.push(t);
    else if (concerns.has(t.id)) alerts.push(t);
    else if (!finished && (t.next || t.dueDate === today) && (!t.planDate || t.planDate <= today)) suggestions.push(t);
    if (finished && dateKey(t.completedAt) === today) done.push(t);
  }
  return {plan,done:done.sort(byRecent),alerts:alerts.sort(byRecent),suggestions:suggestions.sort(byRecent),concerns,pipelineFailures};
}

export function deliveryStatus(d) {
  if(d.pipelineStatus==="failed" || d.status==="failed") return "failed";
  if(d.dirty) return "uncommitted";
  if(d.aheadCount>0) return "unpushed";
  return d.status || "unknown";
}

// Count a repo once. An older deployment must not complete a newer revision.
export function repositoryState(events,project) {
  const newest=events[0];
  const status=deliveryStatus(newest);
  const template=project.deliveryTemplate;
  const same=events.filter(d=>d===newest || newest.commit && d.commit===newest.commit);
  const failed=same.some(d=>deliveryStatus(d)==="failed");
  const pushed=["pushed","pending","merged","deployed"].includes(newest.status) && !newest.dirty && !(newest.aheadCount>0);
  const merged=pushed && ["merged","deployed"].includes(newest.status);
  const deployed=status==="deployed" && (project.environments||[]).every(env=>same.some(d=>d.environment===env && deliveryStatus(d)==="deployed"));
  const done=!failed && (template==="personal"?pushed:template==="team"?merged:
    template==="local"?status==="committed" || pushed || status==="unpushed":deployed);
  const filter=failed?"failed":done?"":merged?"merged":pushed?"pending":status;
  return {newest,pushed,merged,done,failed,filter};
}
