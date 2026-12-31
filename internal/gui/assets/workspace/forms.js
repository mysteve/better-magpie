import {tr,esc,icon,field,select,projectOptions,stage,deliveries,verdicts} from "./parts.js";
import {mcpPanel} from "./integration.js";
import {dateKey} from "./model.js";

const split = value => [...new Set((value||"").split(/[\n,，]/).map(s=>s.trim()).filter(Boolean))];
const clear = data => ["group","repo","feature","next","summary","dueDate","planDate"].filter(key=>data[key]==="");
const permissionLabels = () => ({
  query:tr("查询任务","Read tasks"), create:tr("建立任务","Create tasks"),update:tr("记录进展","Log progress"),
  develop:tr("开发完成","Finish development"),verify:tr("记录验证","Log checks"),pass:tr("验证通过","Pass checks"),
  attach:tr("归档截图","Archive images"),manual:tr("覆盖人工判断","Override manual checks"),
});
function permissions(values={},inherited=false) {
  const choices = {...(inherited?{"":tr("跟随全局","Inherit")} : {}),allow:tr("允许","Allow"),ask:tr("需确认","Ask"),deny:tr("禁止","Deny")};
  return `<details><summary>${tr("AI 权限","AI permissions")}</summary><div class="ws-pair">
    ${Object.entries(permissionLabels()).map(([key,label])=>select("perm-"+key,choices,values[key],label)).join("")}</div></details>`;
}
function readPermissions(data,base={}) {
  const map={...base};
  for (const key of Object.keys(permissionLabels())) {
    if(data["perm-"+key]) map[key]=data["perm-"+key];
    else delete map[key];
    delete data["perm-"+key];
  }
  return map;
}
export function projectForm(p={}) {
  return {
    title:p.id?tr("编辑项目","Edit project"):tr("新建项目","New project"),
    html:field("project",tr("项目名称","Project name"),p.name,"text","required autofocus")+
      field("directory",tr("项目目录","Project directory"),p.directory,"text","required")+
      `<div class="ws-pair">${field("group",tr("分组","Group"),p.group)}${field("tags",tr("标签","Tags"),p.tags?.join(", "))}</div>`+
      field("aliases",tr("项目别名","Aliases"),p.aliases?.join(", "))+field("repo",tr("仓库","Repository"),p.repo)+
      select("deliveryTemplate",{"":tr("默认流程","Default"),personal:tr("个人项目","Personal"),team:tr("团队项目","Team"),"multi-env":tr("多环境项目","Multiple environments"),local:tr("本地项目","Local"),none:tr("非代码项目","No code delivery")},p.deliveryTemplate,tr("交付流程模板","Delivery template"))+
      field("environments",tr("部署环境，逗号分隔","Environments, comma-separated"),p.environments?.join(", "))+
      permissions(p.permissions,true),
    command(data) {
      const perms=readPermissions(data,p.permissions);
      const reset=p.deliveryTemplate && !data.deliveryTemplate?["deliveryTemplate"]:[];
      if(!data.deliveryTemplate) delete data.deliveryTemplate;
      data.environments=split(data.environments);
      if(!p.environments && !data.environments.length) delete data.environments;
      return {op:"project",projectId:p.id,...data,tags:split(data.tags),aliases:split(data.aliases),permissions:perms,clear:[...clear(data),...reset]};
    },
  };
}

export function taskForm({projects,state},projectId,parentId,t={},feature="") {
  const checks=state.settings.templates||{};
  const choices=stage();
  delete choices.fix;delete choices.recheck;delete choices.completed;
  if (!t.id) {delete choices.verifying;delete choices.cancelled;}
  const sub=parentId||t.parentId;
  return {
    title:t.id?tr("更新进展","Update task"):sub?tr("拆分子任务","New subtask"):tr("新建任务","New task"),
    html:(!t.id&&!sub ? select("projectId",projectOptions(projects),projectId,tr("所属项目","Project"),"required"):"")+
      field("title",tr("任务名称","Task name"),t.title,"text","required autofocus")+
      `<div class="ws-pair">${field("feature",tr("关联功能","Feature"),t.feature||feature)}
      ${select("stage",{...choices,developed:tr("开发完成","Development complete")},t.development,tr("开发阶段","Development"))}</div>`+
      (!sub?`<div class="ws-pair">${field("planDate",tr("计划日期","Plan date"),t.id?t.planDate:dateKey(),"date")}
      ${field("dueDate",tr("截止日期","Due date"),t.dueDate,"date")}</div>`:"")+
      field("summary",tr("进展或阻塞原因","Progress or blocker"),t.summary,"textarea")+
      field("next",tr("下一步","Next step"),t.next)+
      `<div class="ws-pair">${select("template",{"":tr("自定义","Custom"),...Object.fromEntries(Object.keys(checks).map(k=>[k,k]))},"",tr("验证模板","Check template"))}
      ${field("checks",tr("新增检查项，逗号分隔","New checks, comma-separated"))}</div>`,
    setup(form) {
      const els=form.elements;
      els.template.onchange=()=>{els.checks.value=checks[els.template.value]?.join(", ")||"";};
      (els.stage.onchange=()=>{els.summary.required=els.stage.value==="blocked";})();
    },
    command(data) {
      delete data.template;
      if (t.id && data.stage===t.development) delete data.stage;
      data.checks=split(data.checks);
      return {op:t.id?"progress":"task",taskId:t.id,parentId,...data,clear:clear(data)};
    },
  };
}

export function planForm(t) {
  return {title:tr("调整排期","Reschedule"),html:`<strong>${esc(t.title)}</strong>`+
    field("planDate",tr("计划日期","Plan date"),t.planDate,"date")+field("dueDate",tr("截止日期","Due date"),t.dueDate,"date")+
    `<div class="ws-line"><button class="ws-btn" type="button" value="${dateKey()}">${tr("今天","Today")}</button>
    <button class="ws-btn" type="button" value="">${tr("移出计划","Remove from plan")}</button></div>`,
    setup(form){for(const b of form.querySelectorAll("button[value]")) b.onclick=()=>{form.elements.planDate.value=b.value;};},
    command:data=>({op:"plan",taskId:t.id,...data,clear:clear(data)})};
}

function asDataURL(file) {
  if (file.size>8*1024*1024) throw new Error(tr("截图不能超过 8 MiB","Image exceeds 8 MiB"));
  return new Promise((resolve,reject)=>{
    const reader=new FileReader();
    reader.onload=()=>resolve(reader.result);
    reader.onerror=()=>reject(reader.error);
    reader.readAsDataURL(file);
  });
}
export function verifyForm(t,item) {
  const outcomes=verdicts();
  if (t.checks.length) delete outcomes.skip;
  if (!item) delete outcomes.recheck;
  return {title:tr("记录验证","Log verification"),
    html:field("check",tr("检查项","Check"),item?.name,"text",item?"readonly":"autofocus required")+
      select("verdict",outcomes,item?"pass":"pending",tr("验证结果","Outcome"))+
      field("evidence",tr("验证依据或原因","Evidence or reason"),"","textarea")+
      `<div class="ws-upload"><label>${icon("upload",22)}<img hidden alt="${tr("验证截图","Screenshot")}">
        <span>${tr("拖入或选择截图","Drop or select a screenshot")}</span><small>PNG / JPEG · ≤ 8 MiB</small>
        <input type="file" name="file" accept="image/png,image/jpeg"></label>
        <button type="button" class="ws-btn" hidden>${tr("移除","Remove")}</button></div>`,
    setup(form) {
      const tile=form.querySelector(".ws-upload"), file=form.elements.file;
      const img=tile.querySelector("img"), remove=tile.querySelector("button");
      const label=tile.querySelector("span");
      let revision=0;
      file.onchange=async()=>{
        const current=++revision, input=file.files[0];
        img.hidden=remove.hidden=true;
        img.removeAttribute("src");
        file.setCustomValidity("");
        label.textContent=tr("拖入或选择截图","Drop or select a screenshot");
        if(!input) return;
        try {
          if(!["image/png","image/jpeg"].includes(input.type)) throw new Error(tr("请选择 PNG 或 JPEG","Select PNG or JPEG"));
          const src=await asDataURL(input);
          if(current!==revision) return;
          img.src=src;
          img.hidden=remove.hidden=false;
          label.textContent=tr("更换截图","Replace");
        } catch(err) {
          if(current!==revision) return;
          file.value="";
          label.textContent=err.message;
          file.setCustomValidity(err.message);
          remove.hidden=false;
        }
      };
      remove.onclick=()=>{file.value="";file.onchange();};
      tile.ondragover=e=>{e.preventDefault();tile.classList.add("over");};
      tile.ondragleave=()=>tile.classList.remove("over");
      tile.ondrop=e=>{
        e.preventDefault();
        tile.ondragleave();
        if(e.dataTransfer.files.length) {file.files=e.dataTransfer.files;file.onchange();}
      };
      const {check,verdict,evidence}=form.elements;
      (verdict.onchange=()=>{
        check.disabled=verdict.value==="skip";
        evidence.required=verdict.value==="skip";
      })();
    },
    async command(data) {
      const {file,...rest}=data;
      return {op:"verify",taskId:t.id,...rest,imageData:file.size?await asDataURL(file):undefined};
    }};
}

export function deliveryForm({mains,project},t,d={}) {
  const tasks=mains.filter(item=>item.stage!=="cancelled");
  const statuses=deliveries();
  if(d.status!=="committed") delete statuses.committed;
  return {title:tr("记录交付","Record delivery"),
    html:(t?`<strong>${esc(t.title)}</strong>`:select("taskId",Object.fromEntries(tasks.map(x=>[x.id,project(x).name+" · "+x.title])),"",tr("主任务","Task"),"required"))+
      field("repo",tr("仓库","Repository"),d.repo || project(t||tasks[0])?.repo,"text","required")+
      select("deliveryStatus",statuses,d.status,tr("交付状态","Delivery status"))+
      `<div class="ws-pair">${field("branch",tr("分支","Branch"),d.branch)}${field("commit",tr("提交","Commit"),d.commit)}
      ${field("mr",tr("合并请求","MR / PR"),d.mr)}${field("environment",tr("环境","Environment"),d.environment)}</div>`+
      field("version",tr("版本","Version"),d.version)+field("summary",tr("结果","Result"),"","textarea"),
    setup(form) {
      const els=form.elements;
      if (!t) els.taskId.onchange=()=>{els.repo.value=project(tasks.find(x=>x.id===els.taskId.value))?.repo||"";};
      (els.deliveryStatus.onchange=()=>{els.environment.required=els.deliveryStatus.value==="deployed";})();
    },
    command:data=>({op:"delivery",taskId:t?.id,...data})};
}

export function settingsForm({state}) {
  const s=state.settings;
  const template=(name,values)=>`<div class="ws-pair ws-template">${field("templateName",tr("模板","Template"),name)}${field("items",tr("检查项，逗号分隔","Checks, comma-separated"),values.join(", "))}</div>`;
  return {title:tr("工作管理设置","Work preferences"),
    html:`<h3>${tr("外观与动效","Appearance and motion")}</h3><div class="ws-pair">`+
      select("motion",{rich:tr("精致","Rich"),standard:tr("标准","Standard"),minimal:tr("简洁","Minimal")},document.body.dataset.wsMotion,tr("动效强度","Motion"))+
      select("density",{normal:tr("标准","Standard"),roomy:tr("舒适","Comfortable"),compact:tr("紧凑","Compact")},document.body.dataset.wsDensity,tr("信息密度","Density"))+`</div>`+
      `<label class="ws-line"><input name="enabled" type="checkbox" ${s.enabled?"checked":""}>${tr("允许 MCP 自动记录","Allow automatic MCP records")}</label>`+
      '<section class="ws-mcp"></section>'+
      field("excludedDirectories",tr("排除目录，每行一个","Excluded directories, one per line"),(s.excludedDirectories||[]).join("\n"),"textarea")+
      `<details><summary>${tr("排除项目","Excluded projects")}</summary>${state.projects.map(p=>`<label class="ws-line"><input type="checkbox" name="excluded" value="${p.id}" ${s.excludedProjects?.includes(p.id)?"checked":""}>${esc(p.name)}</label>`).join("")}</details>`+
      permissions(s.permissions)+
      `<details open><summary>${tr("验证模板","Check templates")}</summary>${Object.entries(s.templates||{}).map(([k,v])=>template(k,v)).join("")}
      <button type="button" class="ws-btn ws-quiet" id="ws-add-template">+ ${tr("新增模板","New template")}</button></details>`,
    setup(form) {
      mcpPanel(form.querySelector(".ws-mcp"));
      form.elements.motion.onchange=e=>{
        document.body.dataset.wsMotion=e.target.value;
        try {localStorage.setItem("bw.motion",e.target.value);} catch {}
      };
      form.elements.density.onchange=e=>{
        document.body.dataset.wsDensity=e.target.value;
        try {localStorage.setItem("bw.density",JSON.stringify(e.target.value));} catch {}
      };
      const add=form.querySelector("#ws-add-template");
      add.onclick=()=>add.insertAdjacentHTML("beforebegin",template("",[]));
    },
    command(data,all) {
      const names=all.getAll("templateName"), checks=all.getAll("items");
      const templates=Object.fromEntries(names.map((name,i)=>[name.trim(),split(checks[i])]).filter(([name,items])=>name||items.length));
      return {op:"settings",settings:{enabled:!!data.enabled,templates,permissions:readPermissions(data,s.permissions),
        excludedProjects:all.getAll("excluded"),excludedDirectories:data.excludedDirectories.split("\n").map(x=>x.trim()).filter(Boolean)}};
    }};
}
