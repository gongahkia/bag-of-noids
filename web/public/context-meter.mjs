import {element} from './text.mjs';

const number = new Intl.NumberFormat();
const short = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 });
const matches = (policy, state) => policy?.provider === state?.provider && policy?.model === state?.model;

export function contextMeter(trigger) {
  const panel=element('div',undefined,'context-popover');panel.id='context-details';panel.setAttribute('popover','manual');panel.setAttribute('role','dialog');panel.setAttribute('aria-label','Context');panel.tabIndex=-1;
  const title=element('h2','Context'),head=element('div',undefined,'context-head'),used=element('strong'),total=element('span'),bar=element('div',undefined,'context-bar'),rows=element('dl'),foot=element('p','','context-foot'),note=element('p','','context-note');
  bar.setAttribute('aria-hidden','true');head.append(used,total);panel.append(title,head,bar,rows,foot,note);document.body.append(panel);
  trigger.setAttribute('aria-controls',panel.id);trigger.setAttribute('aria-haspopup','dialog');trigger.setAttribute('aria-expanded','false');
  const track=element('span',undefined,'context-track'),fill=element('span',undefined,'context-fill');track.setAttribute('aria-hidden','true');track.append(fill);trigger.append(track);
  let open=false,pinned=false,restoring=false,timer,snapshot,source,signature;
  function place(){const rect=trigger.getBoundingClientRect(),width=panel.getBoundingClientRect().width;panel.style.left=Math.max(8,Math.min(window.innerWidth-width-8,rect.right-width))+'px';panel.style.top=Math.max(8,rect.top-panel.getBoundingClientRect().height-9)+'px';}
  function hide(focus=false){clearTimeout(timer);if(!open)return;open=false;pinned=false;panel.hidePopover();trigger.setAttribute('aria-expanded','false');paint();if(focus){restoring=true;(trigger.hidden?document.getElementById('model-picker'):trigger)?.focus({preventScroll:true});restoring=false;}}
  function show(pin=false){if(trigger.hidden)return;clearTimeout(timer);pinned ||= pin;if(!open){open=true;panel.showPopover();trigger.setAttribute('aria-expanded','true');}place();}
  function deferHide(){clearTimeout(timer);if(!pinned)timer=setTimeout(()=>{if(!panel.matches(':hover')&&!trigger.matches(':hover')&&!panel.contains(document.activeElement)&&document.activeElement!==trigger)hide();},120);}
  // Each part is drawn twice, as a slice of the bar and as a row, in one colour.
  function part(kind,label,tokens,window,first){
    const share=tokens/window*100,slice=element('i');slice.dataset.part=kind;slice.style.width=share+'%';bar.append(slice);
    const line=element('div',undefined,'context-row');line.dataset.part=kind;if(first)line.classList.add('context-row-gap');
    const amount=element('dd',short.format(tokens));amount.title=number.format(tokens)+' tokens';
    line.append(element('dt',label),amount,element('dd',(share>0&&share<.1?'<0.1':share.toFixed(1))+'%'));rows.append(line);
  }
  function paint(){
    const state=snapshot?.state,base=state?.composer?.context;
    source=base?{...base,scope:'Conversation'}:null;
    if(!state?.working&&!state?.running){const task=(snapshot?.tasks||[]).filter(t=>t.active&&matches(t.context?.last?.policy,state)).sort((a,b)=>String(b.context.last.at).localeCompare(String(a.context.last.at)))[0];if(task)source={...task.context,scope:'Active task'};}
    const policy=source?.policy,valid=matches(policy,state)&&Number.isFinite(policy?.window)&&policy.window>=1024;
    const last=valid&&matches(source?.last?.policy,state)?source.last:null;
    const limit=last?.input_limit||Math.min(policy?.max_input||Infinity,(policy?.window||0)-Math.max(256,(policy?.window||0)/16)-(policy?.output_reserve||0));
    const known=last&&Number.isFinite(last.input_tokens)&&last.input_tokens>=0&&limit>0;
    const size=policy?.window||0,tokens=known?last.input_tokens:0;
    const percent=known?Math.min(100,Math.round(tokens/size*100)):0,near=known&&tokens/limit>=.8;
    trigger.hidden=!valid;trigger.disabled=!valid;
    trigger.dataset.known=String(!!known);trigger.dataset.near=String(!!near);fill.style.width=percent+'%';
    trigger.setAttribute('aria-label',known?`Context · about ${percent}% used · ${policy.model}`:`Context · ${policy?.model||'model'} · estimate available after the next request`);
    used.textContent=known?`${percent}% used`:'Not measured yet';total.textContent=known?`${short.format(tokens)} / ${short.format(size)}`:short.format(size);
    bar.replaceChildren();rows.replaceChildren();
    if(known){
      const system=last.system_tokens||0,tools=last.tool_tokens||0;
      // Measurements saved before the split existed only have the total.
      if(system||tools){part('messages','Messages',Math.max(0,tokens-system-tools),size);part('tools','Tools',tools,size);part('system','System prompt',system,size);}
      else part('messages','Used so far',tokens,size);
      part('reserved','Reply space and buffer',Math.max(0,size-limit),size,true);part('free','Free space',Math.max(0,limit-tokens),size);
    }
    foot.textContent=known?`${short.format(Math.max(0,limit-tokens))} until auto-compact`:'Fills in after your next message.';
    note.textContent=[policy?.model||'',known&&source.scope==='Active task'?'Active task':'',known&&last.summarized?'Older messages were summarized':'',policy?.source?.includes('fallback')?'Size is a cautious guess':'',known?'Estimate from the last request':''].filter(Boolean).join(' · ');
    if(open)place();
  }
  trigger.addEventListener('pointerenter',()=>{clearTimeout(timer);timer=setTimeout(()=>show(),160);});trigger.addEventListener('pointerleave',deferHide);
  // Wait a moment: focus can return here while another menu is still closing.
  trigger.addEventListener('focus',()=>{if(restoring||!trigger.matches(':focus-visible'))return;clearTimeout(timer);timer=setTimeout(()=>show(),0);});trigger.addEventListener('blur',deferHide);
  trigger.addEventListener('click',event=>{if(pinned)hide();else{show(true);if(event.detail===0)panel.focus();}});
  panel.addEventListener('pointerenter',()=>clearTimeout(timer));panel.addEventListener('pointerleave',deferHide);panel.addEventListener('focusout',deferHide);panel.addEventListener('keydown',event=>{if(event.key==='Tab')hide(true);});
  document.addEventListener('focusin',event=>{if(open&&!panel.contains(event.target)&&!trigger.contains(event.target))hide();});
  document.addEventListener('pointerdown',event=>{if(open&&!panel.contains(event.target)&&!trigger.contains(event.target))hide();});
  document.addEventListener('keydown',event=>{if(open&&event.key==='Escape'){event.preventDefault();event.stopPropagation();hide(panel.contains(document.activeElement));}},true);
  window.addEventListener('resize',()=>{if(open)place();});window.addEventListener('scroll',()=>{if(open)place();},true);
  return {element:panel,update(value){const changed=snapshot&&snapshot.context!==value.context;snapshot=value;if(changed)hide();const next=JSON.stringify([value.context,value.state?.provider,value.state?.model,value.state?.composer?.context,value.state?.running,value.state?.working,value.state?.dialogueActive,value.tasks?.map(t=>[t.id,t.active,t.context])]);if(signature!==next){signature=next;paint();}if(open&&trigger.disabled)hide();}};
}
