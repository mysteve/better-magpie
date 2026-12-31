import {tr,esc,stamp,icon} from "./parts.js";

// These optional routes may not yet exist on the running desktop host.
export async function extension(path,body) {
  const response=await fetch("api/workspace/"+path,body===undefined?{}:{
    method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(body),
  });
  if(response.status===404) throw new Error(path==="sync"?
    tr("当前版本暂不支持远端同步","Remote sync is unavailable in this version"):
    tr("当前版本暂不支持 MCP 接入管理","MCP setup is unavailable in this version"));
  const result=await response.json().catch(()=>null);
  if(!response.ok || !result) throw new Error(result?.error || tr("请求失败","Request failed")+" · "+response.status);
  return result;
}
export const mcpTitle=()=>tr("AI 接入与 MCP 配置","AI and MCP setup");
const button=(key,label,cls="",glyph="")=>`<button type="button" class="ws-btn ${cls}" data-mcp="${key}">${glyph?icon(glyph,14):""}${esc(label)}</button>`;
const missingDir=()=>tr("请先填写并保存项目目录","Enter and save the project directory first");
function projectGuide(p) {
  const scope=JSON.stringify({projectId:p.id,directory:p.directory});
  return tr(`项目 ${p.name} ${scope}
调用 workspace_track（Hub 下为 better-workspace__workspace_track）。开工先 query，创建或接续 task，复用 taskId。阶段进展或阻塞用 progress，验证用 verify 附实测证据，交付用 delivery。只记录变化，重试沿用 eventId。用户要求跳过或服务拒绝时停止记录，不传密钥和对话。`,
    `Project ${p.name} ${scope}
Use workspace_track (better-workspace__workspace_track via Hub). Start with query, create or resume a task and reuse taskId. Use progress for milestones or blockers, verify with evidence and delivery for handoff. Log changes only. Reuse eventId on retry. Skip on refusal or opt-out. Never send secrets or chats.`);
}

function manual(root,result,project) {
  const {serverName,httpEndpoint,stdioCommand,stdioArgs,instructionSnippet}=result;
  const json=spec=>JSON.stringify({mcpServers:{[serverName]:spec}},null,2);
  const text={
    http:serverName && httpEndpoint && json({type:"http",url:httpEndpoint}),
    stdio:serverName && stdioCommand && Array.isArray(stdioArgs) && json({command:stdioCommand,args:stdioArgs}),
    guide:project ? project.directory && projectGuide(project) : instructionSnippet,
  };
  const labels={http:tr("HTTP 配置","HTTP config"),stdio:tr("stdio 配置","stdio config"),guide:tr("AI 接入指令","AI instructions")};
  const tabs=root.querySelector(".ws-segments"), preview=root.querySelector(".ws-preview-code");
  const active=tabs.querySelector('[aria-selected=true]')?.dataset.format;
  const id=project?"project-mcp":"global-mcp";
  tabs.innerHTML=Object.entries(labels).map(([key,label])=>
    `<button type="button" role="tab" id="${id}-${key}" aria-controls="${id}" data-format="${key}">${label}</button>`).join("");
  preview.id=id;
  function select(tab) {
    for(const b of tabs.children) {
      b.ariaSelected=String(b===tab);
      b.tabIndex=b===tab?0:-1;
    }
    const key=tab.dataset.format;
    const copy=key!=="guide"?tr("复制配置","Copy config"):project?tr("复制项目提示词","Copy project prompt"):tr("复制指令","Copy instructions");
    preview.setAttribute("aria-labelledby",tab.id);
    preview.innerHTML=text[key]?`<div class="ws-section"><small>${key==="http"?"Streamable HTTP":key==="stdio"?"stdio":project?tr("项目提示词","Project prompt"):tr("共享指令","Shared instructions")}</small>
      ${button("copy",copy,"ws-quiet","copy")}</div><pre>${esc(text[key])}</pre>`:
      `<small>${key==="guide" && project?missingDir():tr("当前服务未提供此配置","Configuration unavailable")}</small>`;
  }
  tabs.onclick=e=>{
    const tab=e.target.closest("[data-format]");
    if(tab) select(tab);
  };
  select(tabs.querySelector(`[data-format="${active}"]`) || tabs.firstElementChild);
}

function agentsView(agents) {
  return `<h3>${tr("本机编程助手","Local coding assistants")}</h3>
    <div class="ws-assistants">${agents.map(a=>`<label><input type="checkbox" value="${esc(a.id)}" ${a.mcpConnected?"checked":""}>
      <span>${esc(a.name)}</span><small>${a.mcpConnected?tr("已连接","Connected"):tr("未连接","Disconnected")} · ${a.instructionSynced?tr("指令已同步","Instructions synced"):tr("指令未同步","Instructions pending")}</small></label>`).join("")||
      `<small>${tr("未发现本机编程助手","No installed assistants found")}</small>`}</div>
    ${agents.length?`<small>${tr("应用后将开启 MCP Hub，仅向勾选的助手分发配置。","Applying turns on MCP Hub and configures only the selected assistants.")}</small>`:""}
    <div class="ws-line">${agents.length?button("setup",tr("一键应用 MCP 与共享指令","Apply MCP and instructions"),"ws-primary","plug"):""}
      ${button("selftest",tr("运行连接自测","Test connection"))}</div>`;
}

async function copyValue(b,value) {
  if(b.disabled) return;
  b.disabled=true;
  b.setAttribute("aria-live","polite");
  const label=b.innerHTML;
  const ok=await copyQuietly(value) || copyByCommand(value);
  b.textContent=ok?tr("已复制","Copied"):tr("复制失败，请手动复制","Copy failed. Copy manually.");
  setTimeout(()=>{b.innerHTML=label;b.disabled=false;},1500);
}

export function mcpPanel(root,{project,state,saveSettings}={}) {
  const label=project?tr("允许 AI 通过 MCP 更新本项目任务","Allow AI to update this project via MCP"):tr("全局 MCP 自动记录","Automatic MCP recording");
  const allowed=settings=>project?!settings.excludedProjects?.includes(project.id):settings.enabled;
  root.innerHTML=`${project || !saveSettings?`<h3 class="ws-line">${icon("plug",17)}${mcpTitle()}</h3>`:""}
    <div class="ws-mcp-head"></div>
    ${saveSettings?`<div class="ws-mcp-policy"><button type="button" role="switch" aria-checked="${!!allowed(state.settings)}">${label}</button>
      ${project?`<div class="ws-line"><small>projectId <code>${esc(project.id)}</code></small>
        <small>${tr("项目目录","Directory")} <code>${esc(project.directory||missingDir())}</code></small></div>
        <small class="ws-warn-note" hidden>${tr("全局记录已关闭，请在页头的 MCP 接入中启用。","Turn on recording in MCP setup at the top of the page.")}</small>`:""}
      <div role="status"></div></div>`:""}
    <div class="ws-mcp-local"></div><div role="status"></div>
    <div class="ws-mcp-manual" hidden>
      <div class="ws-segments" data-group="mcp" role="tablist" aria-label="${tr("手动配置","Manual configuration")}"></div>
      <div class="ws-preview-code" role="tabpanel" tabindex="0"></div>
    </div>`;
  const head=root.querySelector(".ws-mcp-head"),local=root.querySelector(".ws-mcp-local");
  const status=local.nextElementSibling, config=root.querySelector(".ws-mcp-manual");
  const toggle=root.querySelector('[role="switch"]');
  function busy(on) {
    root.ariaBusy=String(on);
    for(const el of root.querySelectorAll(".ws-mcp-local input,.ws-mcp-local button,[role=switch]")) el.disabled=on;
  }
  function recording(enabled) {
    const tag=head.querySelector(".ws-tag");
    if(tag) {
      tag.className="ws-tag "+(enabled?"ws-green":"ws-orange");
      tag.textContent=enabled?tr("全局记录已启用","Recording on"):tr("全局记录已关闭","Recording off");
    }
    if(toggle && !project) toggle.ariaChecked=String(enabled);
    if(project) root.querySelector(".ws-warn-note").hidden=enabled;
  }
  function draw(result) {
    const {enabled,hubEnabled,httpEndpoint}=result;
    head.innerHTML=`<div class="ws-line"><strong>${esc(result.serverName||"better-workspace")}</strong>
      <span class="ws-tag"></span>
      <span class="ws-tag ${hubEnabled?"ws-green":"ws-gray"}">MCP Hub ${hubEnabled?tr("已开启","On"):tr("未开启","Off")}</span></div>
      ${httpEndpoint?`<div class="ws-section"><code>${esc(httpEndpoint)}</code>${button("url",tr("复制地址","Copy URL"),"ws-quiet","copy")}</div>`:""}`;
    recording(enabled);
    local.innerHTML=agentsView((result.agents||[]).filter(a=>a.installed));
    manual(config,result,project);
    config.hidden=false;
  }
  if(toggle) toggle.onclick=async()=>{
    const note=toggle.parentElement.querySelector('[role="status"]');
    const on=toggle.ariaChecked!=="true";
    busy(true);
    note.textContent=tr("正在保存…","Saving…");
    try {
      const settings=await saveSettings(s=>{
        if(!project) return {...s,enabled:on};
        const ids=new Set(s.excludedProjects);
        if(on) ids.delete(project.id);
        else ids.add(project.id);
        return {...s,excludedProjects:[...ids]};
      });
      toggle.ariaChecked=String(allowed(settings));
      recording(settings.enabled);
      note.textContent=tr("已保存","Saved");
    } catch(err) {
      note.innerHTML=`<span class="ws-error">${esc(err.message)}</span>`;
    } finally {busy(false);}
  };
  async function run(key) {
    if(root.ariaBusy==="true") return;
    const agents=[...local.querySelectorAll("input:checked")].map(el=>el.value);
    if(key==="setup" && !agents.length) {status.textContent=tr("请选择编程助手","Select an assistant");return;}
    busy(true);
    status.textContent=key==="setup"?tr("正在应用…","Applying…"):tr("正在检查…","Checking…");
    try {
      const result=await extension("mcp-"+key,key==="status"?undefined:key==="setup"?{agents,applyInstructions:true,enableHub:true}:{});
      if(key==="selftest") {
        status.innerHTML=`<strong class="${result.ok?"":"ws-error"}">${result.ok?tr("自测通过","Test passed"):tr("自测失败","Test failed")}</strong> ${stamp(result.checkedAt)}
          ${(result.steps||[]).map(s=>`<p class="${s.ok?"":"ws-error"}">${s.ok?"✓":"×"} ${esc(s.name)} · ${esc(s.detail)}</p>`).join("")}`;
      } else {
        draw(result);
        status.textContent="";
        if(key==="setup") {
          status.innerHTML=result.instructionApplied?
            `<strong>${tr("已应用 MCP 与共享指令","MCP and instructions applied")}</strong> ${tr("请重启助手或重新连接 MCP。","Restart the assistant or reconnect MCP.")}`:
            `<span class="ws-error">${tr("请检查指令同步状态","Check instruction status")}</span>`;
        }
      }
    } catch(err) {
      status.innerHTML=`<span class="ws-error">${esc(err.message)}</span> ${button(key,tr("重试","Retry"))}`;
    } finally {busy(false);}
  }
  root.onclick=e=>{
    const b=e.target.closest("[data-mcp]");
    if(!b) return;
    if(b.dataset.mcp==="url") return copyValue(b,head.querySelector("code").textContent);
    if(b.dataset.mcp==="copy") return copyValue(b,config.querySelector("pre").textContent);
    run(b.dataset.mcp);
  };
  run("status");
}
