import {still} from "./shell.js";

const ease="cubic-bezier(.2,.8,.22,1)";
const key=el=>el.dataset.item || "indicator-"+el.dataset.indicator;
const nodes=root=>root.querySelectorAll("[data-item],[data-indicator]");
export function positions(root) {
  if(still()) return;
  return new Map([...nodes(root)].map(el=>[key(el),el.getBoundingClientRect()]));
}
export function morph(root,from,changed=()=>false) {
  if(!from?.size || still()) return;
  const frames=[];
  for(const el of nodes(root)) {
    const to=el.getBoundingClientRect(), id=key(el), start=from.get(id);
    if(!to.width || to.bottom<0 || to.top>innerHeight || !start?.width) continue;
    const dx=start.left-to.left,dy=start.top-to.top;
    if(dx || dy || start.width!==to.width || start.height!==to.height || changed(id)) {
      frames.push([el,{transform:`translate(${dx}px,${dy}px) scale(${start.width/to.width},${start.height/to.height})`,
        backgroundColor:changed(id)?"var(--ws-soft)":getComputedStyle(el).backgroundColor}]);
    }
  }
  for(const [el,initial] of frames) {
    el.style.transformOrigin="top left";
    el.animate?.([initial,{transform:"none"}],{duration:el.dataset.indicator?185:245,easing:ease});
  }
}

// The moving copy never changes the task's stage. Only siblings in the same
// lane (and with the same pinning rule) may trade places with its placeholder.
export function sortEvents(main,start,finish) {
  main.addEventListener("pointerdown",e=>{
    const row=e.target.closest("[data-movable]");
    if(!row || !e.target.closest(".ws-open") || e.button || !e.isPrimary || e.pointerType==="touch") return;
    const group=row.parentElement, bounds=row.getBoundingClientRect();
    let ghost, last=e, idle, angle=0;
    const order=()=>[...group.querySelectorAll("[data-movable]")].map(el=>el.dataset.item);
    const before=order(), next=row.nextSibling;
    const move=m=>{
      if(m.pointerId!==e.pointerId) return;
      const dx=m.clientX-e.clientX,dy=m.clientY-e.clientY;
      if(!ghost) {
        if(Math.hypot(dx,dy)<5) return;
        start();
        row.setPointerCapture(e.pointerId);
        ghost=row.cloneNode(true);
        ghost.classList.add("ws-ghost","ws-main");
        ghost.inert=true;
        Object.assign(ghost.style,{left:bounds.left+"px",top:bounds.top+"px",width:bounds.width+"px"});
        document.body.append(ghost);
        row.classList.add("ws-placeholder");
      }
      const velocity=((m.clientX-last.clientX)+.5*(m.clientY-last.clientY))/Math.max(8,m.timeStamp-last.timeStamp);
      last=m;
      angle=still()?0:Math.max(-5,Math.min(5,velocity*3));
      ghost.style.transform=`translate(${dx}px,${dy}px)`;
      ghost.style.rotate=angle+"deg";
      clearTimeout(idle);
      idle=setTimeout(()=>ghost.style.rotate="0deg",90);
      const view=main.getBoundingClientRect();
      if(m.clientY<view.top+35) main.scrollBy(0,-14);
      else if(m.clientY>view.bottom-35) main.scrollBy(0,14);
      const over=document.elementFromPoint(m.clientX,m.clientY)?.closest("[data-movable]");
      if(!over || over===row || over.parentElement!==group) return;
      if(group.matches(".ws-lane") && over.classList.contains("ws-blocked")!==row.classList.contains("ws-blocked")) return;
      const from=positions(group);
      const down=!!(row.compareDocumentPosition(over)&Node.DOCUMENT_POSITION_FOLLOWING);
      group.insertBefore(row,down?over.nextSibling:over);
      row.setPointerCapture(e.pointerId);
      from?.delete(row.dataset.item);
      morph(group,from);
    };
    const end=m=>{
      if(m.pointerId!==e.pointerId) return;
      document.removeEventListener("pointermove",move);
      document.removeEventListener("pointerup",end);
      document.removeEventListener("pointercancel",end);
      if(!ghost) return;
      clearTimeout(idle);
      const cancelled=m.type==="pointercancel" || !group.isConnected || !group.contains(document.elementFromPoint(m.clientX,m.clientY));
      if(cancelled && group.isConnected) group.insertBefore(row,next);
      const r=ghost.getBoundingClientRect(), t=row.getBoundingClientRect();
      ghost.remove();
      row.classList.remove("ws-placeholder");
      const suppress=ev=>{ev.preventDefault();ev.stopImmediatePropagation();};
      main.addEventListener("click",suppress,true);
      setTimeout(()=>main.removeEventListener("click",suppress,true),0);
      if(!still()) row.animate?.([{transform:`translate(${r.left-t.left}px,${r.top-t.top}px) rotate(${angle}deg)`},{transform:"none"}],{duration:240,easing:"cubic-bezier(.18,.88,.25,1.12)"});
      const after=order();
      finish(!cancelled && after.some((id,i)=>id!==before[i])?after:null);
    };
    document.addEventListener("pointermove",move);
    document.addEventListener("pointerup",end);
    document.addEventListener("pointercancel",end);
  });
}

function choose(button) {
  const group=button.parentElement;
  const current=group.querySelector("[aria-checked=true]");
  if(current===button) return;
  const from=positions(group);
  current.setAttribute("aria-checked","false");
  current.tabIndex=-1;
  button.setAttribute("aria-checked","true");
  button.tabIndex=0;
  const indicator=current.querySelector("[data-indicator]");
  indicator.getAnimations().forEach(a=>a.cancel());
  button.prepend(indicator);
  morph(group,from);
  const input=group.querySelector("input");
  input.value=button.dataset.id;
  input.dispatchEvent(new Event("change",{bubbles:true}));
}

export function disclose(d,opening) {
  const from=d.getBoundingClientRect().height;
  d.getAnimations().forEach(a=>a.cancel());
  d.classList.toggle("ws-closing",!opening);
  const finish=()=>{
    d.open=opening;
    d.classList.remove("ws-closing");
    if(opening && d.matches(".ws-disclosure")) d.scrollIntoView({block:"nearest"});
  };
  if(still() || !d.animate) return finish();
  d.open=true;
  const to=opening?d.offsetHeight:d.firstElementChild.offsetHeight;
  const animation=d.animate([{height:from+"px",overflow:"hidden"},{height:to+"px",overflow:"hidden"}],
    {duration:document.body.dataset.wsMotion==="rich"?225:190,easing:ease});
  // A reversal cancels the previous run. Only the finishing run can close it.
  animation.finished.then(finish,()=>{});
}

export function controls(root) {
  root.addEventListener("click",e=>{
    const choice=e.target.closest("[data-choice]");
    if(choice) return choose(choice);
    const chip=e.target.closest("[data-pick]");
    if(chip) {
      if(chip.classList.contains("open")) return closeProtoMenu();
      const items=Object.entries(JSON.parse(chip.dataset.options)).map(([v,name])=>({v,name,literalName:true}));
      openProtoMenu(chip,items,chip.dataset.value,v=>{
        chip.focus({preventScroll:true});
        chip.dataset.value=v;
        chip.dispatchEvent(new Event("change",{bubbles:true}));
      },chip.getAttribute("aria-label"),"ws-options");
    }
    const summary=e.target.closest(".ws-shipment>summary,.ws-done>summary,.ws-disclosure>summary");
    if(!summary) return;
    e.preventDefault();
    const d=summary.parentElement;
    disclose(d,!d.open || d.classList.contains("ws-closing"));
  });
  root.addEventListener("keydown",e=>{
    const chip=e.target.closest("[data-pick]");
    if(chip && /^Arrow(Down|Up)$/.test(e.key)){e.preventDefault();chip.click();return;}
    const group=e.target.closest("[data-group],.ws-picker");
    if(!group || !/^(Arrow(Down|Up|Left|Right)|Home|End)$/.test(e.key)) return;
    e.preventDefault();
    const picker=group.matches(".ws-picker");
    if(picker) group.open=true;
    const buttons=[...group.querySelectorAll("button")], n=buttons.length;
    const rows=group.dataset.group==="deliveryTemplate" && /Up|Down/.test(e.key);
    const step=(/Left|Up/.test(e.key)?-1:1)*(rows?getComputedStyle(group).gridTemplateColumns.split(" ").length:1);
    const index=buttons.indexOf(e.target);
    const i=e.key==="Home"?0:e.key==="End" || index<0 && step<0?n-1:(index+step+n)%n;
    buttons[i].focus({preventScroll:true});
    if(!picker) buttons[i].click();
  });
}
