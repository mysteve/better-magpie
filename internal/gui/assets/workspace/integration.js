import {tr,esc,stamp} from "./parts.js";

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
export function mcpPanel(root) {
  root.innerHTML=`<h3>${tr("编程助手 MCP 接入","Coding assistant MCP setup")}</h3>
    <div></div><div role="status"></div>`;
  const [list,status]=root.querySelectorAll("div");
  const button=(key,label)=>`<button type="button" class="ws-btn" data-mcp="${key}">${label}</button>`;
  function draw(result) {
    const agents=(result.agents||[]).filter(a=>a.installed);
    list.innerHTML=`<small>${esc(result.serverName||"MCP")} · ${result.enabled?tr("已启用","Enabled"):tr("未启用","Disabled")} · Hub ${result.hubEnabled?tr("已开启","On"):tr("未开启","Off")}</small>
      ${agents.map(a=>`<label class="ws-line"><input type="checkbox" value="${esc(a.id)}" ${a.mcpConnected?"checked":""}>${esc(a.name)}
        <small>${a.mcpConnected?tr("已连接","Connected"):tr("未连接","Disconnected")} · ${a.instructionSynced?tr("指令已同步","Instructions synced"):tr("指令未同步","Instructions pending")}</small></label>`).join("")||`<p>${tr("未发现本机编程助手","No installed assistants found")}</p>`}
      <div class="ws-line">${agents.length?button("setup",tr("应用 MCP 与共享指令","Apply MCP and instructions")):""}
        ${button("selftest",tr("运行连接自测","Test connection"))}</div>`;
  }
  async function run(key) {
    if(root.ariaBusy==="true") return;
    const agents=[...list.querySelectorAll("input:checked")].map(el=>el.value);
    if(key==="setup" && !agents.length) {status.textContent=tr("请选择编程助手","Select an assistant");return;}
    root.ariaBusy="true";
    status.textContent=tr("正在检查…","Checking…");
    for(const el of list.querySelectorAll("input,button")) el.disabled=true;
    try {
      const result=await extension("mcp-"+key,key==="status"?undefined:key==="setup"?{agents,applyInstructions:true,enableHub:true}:{});
      if(key==="selftest") {
        status.innerHTML=`<strong class="${result.ok?"":"ws-error"}">${result.ok?tr("连接正常","Connected"):tr("自测失败","Test failed")}</strong> ${stamp(result.checkedAt)}
          ${(result.steps||[]).map(s=>`<p class="${s.ok?"":"ws-error"}">${s.ok?"✓":"×"} ${esc(s.name)} · ${esc(s.detail)}</p>`).join("")}`;
      } else {
        draw(result);
        status.textContent=key==="status"?"":result.instructionApplied?tr("已应用 MCP 与共享指令","MCP and instructions applied"):tr("请检查指令同步状态","Check instruction status");
      }
    } catch(err) {
      status.innerHTML=`<span class="ws-error">${esc(err.message)}</span> ${button(key,tr("重试","Retry"))}`;
    } finally {
      root.ariaBusy="false";
      for(const el of list.querySelectorAll("input,button")) el.disabled=false;
    }
  }
  root.onclick=e=>{if(e.target.dataset.mcp) run(e.target.dataset.mcp);};
  run("status");
}
