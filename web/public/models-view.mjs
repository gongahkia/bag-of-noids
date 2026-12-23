import { element } from './text.mjs';
import { brandIcon, modelSource, providerBrand, providerLabel, specialistBrand } from './brands.mjs';
import { viewTransition } from './surface-motion.mjs';
import { icon } from './icons.mjs';

export function modelsView({ state, request, choose, providers, assign, composeTeam, voice, subscriptions, initialTab = 'orchestrator' }) {
  // Coding subscriptions this computer is signed in to (web/coding-clis.mjs).
  let subs, subsTimer, subsIssue = '', subsLoading = false;
  async function loadSubs() {
    if (!subscriptions || subsLoading) return;
    clearTimeout(subsTimer); subsLoading = true;
    try { subs = (await subscriptions.list()).tools || []; subsIssue = ''; } catch (error) { subsIssue = error.message; } finally { subsLoading = false; }
    if (subs?.some(tool => tool.signing_in)) subsTimer = setTimeout(() => { if (root.isConnected) void loadSubs(); }, 3000);
    if (selected === 'cli') render();
  }
  const subscriptionBrands = { codex: 'codex', claude: 'claude-code', pi: 'pi' };
  const subscriptionStatus = tool => (tool.signed_in ? 'Signed in' : tool.signing_in ? 'Waiting for you to finish signing in…' : tool.installed ? 'Not signed in' : 'Not installed') + ' · ' + tool.plan;
  function signInButton(tool) {
    if (!tool.installed || tool.signed_in) return [];
    const signIn = button(tool.signing_in ? 'Open sign-in again' : 'Sign in', async event => {
      event.preventDefault(); signIn.disabled = true; notice.hidden = true;
      try { const result = await subscriptions.signIn(tool.kind); notice.textContent = result.how; notice.hidden = false; await loadSubs(); }
      catch (error) { notice.textContent = error.message; notice.hidden = false; signIn.disabled = false; }
    }, 'model-catalog-backup');
    signIn.setAttribute('aria-label', 'Sign in to ' + tool.name);
    return [signIn];
  }
  // Coding agents: one row per tool, in the same row style as everywhere
  // else. A tool Noids also runs as an agent opens to that agent's details.
  function codingAgentRows(agents) {
    const rows = [], shown = new Set();
    if (subscriptions && !subs) { if (!subsIssue) queueMicrotask(() => void loadSubs()); if (!subsIssue) rows.push(element('p', 'Checking which subscriptions are signed in…', 'hint')); }
    for (const tool of subs || []) {
      const agent = agents.find(item => item.name === tool.kind);
      if (agent) { shown.add(agent); rows.push(agentRow(agent, tool)); continue; }
      const row = element('div', undefined, 'model-detail-row'); row.dataset.subscription = tool.kind;
      const head = element('div', undefined, 'model-detail-head');
      const title = element('span', undefined, 'model-detail-label'); title.append(element('strong', tool.name), element('small', subscriptionStatus(tool), 'hint'));
      head.append(brandIcon(subscriptionBrands[tool.kind] || '', 'bot'), title, ...signInButton(tool), element('span', 'Local CLI', 'hint'));
      row.append(head); rows.push(row);
    }
    for (const agent of agents) if (!shown.has(agent)) rows.push(agentRow(agent));
    if (subsIssue) rows.push(element('p', subsIssue, 'hint'));
    return rows;
  }
  const root = element('section', undefined, 'models-dashboard');
  const overview = element('details', undefined, 'models-overview');
  const currentModel = element('summary');
  const modelFacts = element('dl', undefined, 'view-facts');
  overview.append(currentModel, modelFacts);
  const tabs = element('div', undefined, 'models-tabs'); tabs.setAttribute('role','tablist'); tabs.setAttribute('aria-label','Model categories');
  const body = element('section'); body.id = 'models-content'; body.setAttribute('role','tabpanel');
  const notice = element('p','','issue'); notice.hidden = true; notice.setAttribute('role','status');
  const buttons = new Map(), expanded = new Set();
  let inventory, selected = voice && initialTab === 'voice' ? 'voice' : 'orchestrator', busy = false, loadingInventory = false, signature;
  let query = '';
  const catalog = element('div', undefined, 'models-catalog');
  const toolbar = element('div', undefined, 'models-catalog-toolbar');
  const searchField = element('div', undefined, 'models-search');
  const search = element('input'); search.type = 'search'; search.placeholder = 'Search models or providers'; search.setAttribute('aria-label', 'Search models or providers');
  const results = element('div', undefined, 'models-catalog-results'); results.setAttribute('role', 'region'); results.setAttribute('aria-label', 'Orchestrator model catalog'); results.tabIndex = 0;
  search.addEventListener('input', () => { query = search.value; results.scrollTop = 0; renderCatalog(); });
  const motion = viewTransition(body);
  function button(label, run, className='quiet') { const node=element('button',label,className);node.type='button';node.addEventListener('click',run);return node; }
  function facts(values) { const list=element('dl',undefined,'view-facts');for(const [key,value] of values) if(value!==undefined&&value!=='')list.append(element('dt',key),element('dd',String(value)));return list; }
  function heading(title,note) { const section=element('div',undefined,'models-section-head');section.append(element('h3',title));if(note)section.append(element('p',note,'hint'));return section; }
  const matches = (...values) => values.join(' ').toLowerCase().includes(query.trim().toLowerCase());
  function modelRow(model, setup = false) {
    const current = state(), active = current.provider === model.provider && current.model === model.model;
    const row = element('div', undefined, 'orchestrator-model-row');
    if (active) row.dataset.selected = 'true';
    const name = element('span', undefined, 'model-catalog-name');
    const provider = element('small', undefined, 'model-catalog-provider');
    const source = modelSource(model);
    provider.append(brandIcon(source.brand, source.fallback), document.createTextNode(source.provider));
    name.append(element('strong', source.title), provider);
    if (model.unavailable) name.append(element('small', model.unavailable, 'hint'));
    const select = button(undefined, () => setup ? providers(model.provider, model.model) : void selectModel(model), 'model-catalog-select');
    select.disabled = busy || !setup && (active || !!model.unavailable || !!current.composer?.disabled);
    select.setAttribute('aria-label', (setup ? 'Set up ' : active ? 'Selected ' : 'Use ') + (model.label || model.model) + ' · ' + providerLabel(model.provider));
    const mark = element('span', undefined, 'model-catalog-mark'); mark.setAttribute('aria-hidden', 'true');
    if (active) mark.append(icon('check'));
    else if (setup) mark.append(icon('plus'));
    select.append(mark, name, element('span', setup ? 'Set up' : active ? 'Selected' : 'Use model', 'model-catalog-action'));
    row.append(select);
    const backups = inventory?.fallbacks;
    if (assign && backups && !setup && !active && !model.unavailable) {
      const listed = backups.some(item => item.provider === model.provider && item.model === model.model);
      const backup = button(listed ? 'Backup' : 'Add as backup', () => void saveBackups(listed
        ? backups.filter(item => item.provider !== model.provider || item.model !== model.model)
        : [...backups, { provider: model.provider, model: model.model }]), 'quiet model-catalog-backup');
      backup.disabled = busy || !listed && backups.length >= 3;
      backup.setAttribute('aria-pressed', String(listed));
      backup.setAttribute('aria-label', (listed ? 'Remove backup ' : 'Add backup ') + (model.label || model.model) + ' · ' + providerLabel(model.provider));
      row.append(backup);
    }
    // Approved models found on this computer can be rejected again.
    if (['pi', 'acp'].includes(model.provider) && !setup && !active && inventory?.agent_models?.some(item => item.provider === model.provider && item.model === model.model)) {
      const reject = button('Reject', () => void saveAgentModels(model, false), 'quiet model-catalog-backup');
      reject.setAttribute('aria-label', 'Reject ' + (model.label || model.model) + ' · ' + providerLabel(model.provider)); reject.disabled = busy;
      row.append(reject);
    }
    return row;
  }
  const sameChoice = (a, b) => a.provider === b.provider && a.model === b.model;
  // One-click approval for a model found on this computer. Approved models
  // reach the model picker; rejected ones stop asking until approved here.
  function foundRow(model) {
    const row = element('div', undefined, 'orchestrator-model-row');
    const name = element('span', undefined, 'model-catalog-name');
    const provider = element('small', undefined, 'model-catalog-provider');
    const source = modelSource(model);
    provider.append(brandIcon(source.brand, source.fallback), document.createTextNode(source.provider));
    name.append(element('strong', source.title), provider);
    if (model.unavailable) name.append(element('small', model.unavailable, 'hint'));
    const title = (model.label || model.model) + ' · ' + providerLabel(model.provider);
    const actions = element('span', undefined, 'models-found-actions');
    const ready = !busy && !!inventory?.agent_models && !!inventory?.rejected_agent_models;
    const approve = button(model.review === 'rejected' ? 'Approve again' : 'Approve', () => void saveAgentModels(model, true), 'model-catalog-backup');
    approve.setAttribute('aria-label', 'Approve ' + title); approve.disabled = !ready;
    actions.append(approve);
    if (model.review !== 'rejected') {
      const reject = button('Reject', () => void saveAgentModels(model, false), 'quiet model-catalog-backup');
      reject.setAttribute('aria-label', 'Reject ' + title); reject.disabled = !ready;
      actions.append(reject);
    }
    // Same layout as a configured model row: an empty mark, then the name.
    const body = element('div', undefined, 'model-catalog-found');
    const mark = element('span', undefined, 'model-catalog-mark'); mark.setAttribute('aria-hidden', 'true');
    body.append(mark, name, actions);
    row.append(body);
    return row;
  }
  async function saveAgentModels(model, approve) {
    if (busy || !inventory?.agent_models || !inventory?.rejected_agent_models) return;
    const choice = { provider: model.provider, model: model.model };
    const approved = inventory.agent_models.filter(item => !sameChoice(item, choice));
    const rejected = inventory.rejected_agent_models.filter(item => !sameChoice(item, choice));
    (approve ? approved : rejected).push(choice);
    busy = true; notice.hidden = true; render();
    try { await assign({ action: 'agent_models', approved, rejected }); inventory.agent_models = approved; inventory.rejected_agent_models = rejected; }
    catch (error) { notice.textContent = error.message; notice.hidden = false; }
    finally { busy = false; render(); (results.querySelector('.models-found-actions button:not(:disabled)') || search).focus?.({ preventScroll: true }); }
  }
  async function saveBackups(next) {
    if (busy) return;
    // The list redraws; keep keyboard focus on the same control, or the list.
    const label = document.activeElement?.getAttribute('aria-label');
    busy = true; notice.hidden = true; render();
    try { await assign({ action: 'fallbacks', fallbacks: next }); inventory.fallbacks = next; }
    catch (error) { notice.textContent = error.message; notice.hidden = false; }
    finally {
      busy = false; render();
      const same = label && [...root.querySelectorAll('button[aria-label]')].find(node => node.getAttribute('aria-label') === label);
      (same || root.querySelector('.models-backups button') || root.querySelector('.models-backups'))?.focus?.();
    }
  }
  // Backups run a step when the chosen model's provider is unavailable.
  function backupSection() {
    const backups = inventory?.fallbacks || [];
    const section = element('section', undefined, 'models-backups');
    section.tabIndex = -1;
    const label = item => {
      const known = (state().composer?.models || []).find(model => model.provider === item.provider && model.model === item.model);
      return (known?.label || item.model) + ' · ' + providerLabel(item.provider);
    };
    section.append(element('strong', 'Backup models'), element('p', backups.length
      ? 'If the chat model’s provider is unavailable, Noids tries these in order and says when it switched.'
      : 'None yet. Add up to three from the list below; Noids uses them only when the chat model’s provider is unavailable.', 'hint'));
    if (backups.length) {
      const list = element('ol');
      backups.forEach((item, index) => {
        const entry = element('li');
        entry.append(element('span', label(item)));
        if (index > 0) {
          const up = button(undefined, () => void saveBackups([...backups.slice(0, index - 1), item, backups[index - 1], ...backups.slice(index + 1)]), 'quiet icon-button');
          up.append(icon('arrow-up')); up.setAttribute('aria-label', 'Try ' + label(item) + ' earlier'); up.disabled = busy;
          entry.append(up);
        }
        const remove = button(undefined, () => void saveBackups(backups.filter((_, at) => at !== index)), 'quiet icon-button');
        remove.append(icon('x')); remove.setAttribute('aria-label', 'Remove backup ' + label(item)); remove.disabled = busy;
        entry.append(remove);
        list.append(entry);
      });
      section.append(list);
    }
    return section;
  }
  function renderCatalog() {
    const choices = state().composer?.models || [];
    for (const detail of results.querySelectorAll('details[data-provider]')) {
      if (detail.dataset.filtered) continue;
      if (detail.open) expanded.add(detail.dataset.provider); else expanded.delete(detail.dataset.provider);
    }
    results.replaceChildren();
    const shown = choices.filter(model => matches(model.label, model.model, model.provider, providerLabel(model.provider)));
    const available = shown.filter(model => !model.review);
    if (available.length) {
      results.append(element('h4', 'Configured models'));
      for (const model of available) results.append(modelRow(model, !!model.unavailable && model.provider !== 'codex-cli' && model.provider !== 'pi'));
    }
    // Models found from sign-ins already on this computer (Pi, agent CLIs)
    // reach the model picker only after one-click approval here.
    const pending = shown.filter(model => model.review === 'pending'), rejected = shown.filter(model => model.review === 'rejected');
    if (pending.length) {
      results.append(element('h4', 'Found on this computer'), element('p', 'You’re already signed in to these elsewhere. Approve the ones you want in the model picker.', 'hint'));
      for (const model of pending) results.append(foundRow(model));
    }
    if (rejected.length) {
      const detail = element('details', undefined, 'model-detail-row'); detail.dataset.provider = 'rejected-agent-models';
      detail.open = expanded.has('rejected-agent-models') || !!query.trim(); if (query.trim()) detail.dataset.filtered = 'true';
      const summary = element('summary'); summary.append(element('span', 'Rejected · ' + rejected.length, 'model-detail-label'), icon('chevron-down'));
      detail.append(summary, ...rejected.map(model => foundRow(model)));
      results.append(detail);
    }
    const providersList = (inventory?.providers || []).filter(provider => matches(provider.id, providerLabel(provider.id), ...(provider.models || [])));
    if (providersList.length) results.append(element('h4', 'Browse providers'));
    for (const provider of providersList) {
      const detail = element('details', undefined, 'model-detail-row'); detail.dataset.provider = provider.id;
      if (query.trim()) detail.dataset.filtered = 'true';
      detail.open = expanded.has(provider.id) || !!query.trim();
      const summary = element('summary'), name = element('span', undefined, 'model-detail-label');
      name.append(element('strong', providerLabel(provider.id)));
      name.title = provider.id;
      summary.append(brandIcon(providerBrand(provider.id)), name, element('span', provider.ready ? 'Configured' : 'Needs setup', 'hint'), icon('chevron-down'));
      detail.append(summary);
      for (const model of provider.models || []) {
        if (!matches(provider.id, providerLabel(provider.id), model)) continue;
        if (choices.some(choice => choice.provider === provider.id && choice.model === model)) continue;
        detail.append(modelRow({ provider: provider.id, model }, true));
      }
      const add = button('Add a model', () => providers(provider.id)); add.disabled = busy;
      detail.append(element('p', provider.issue || (provider.ready ? 'Model availability and billing depend on your provider account.' : 'Connect your API key and any required endpoint to use this provider.'), 'hint'), add);
      results.append(detail);
    }
    if (!inventory) results.append(element('p', 'Loading provider catalog…', 'hint'));
    else if (!available.length && !providersList.length) results.append(element('p', 'No models or providers match your search.', 'hint'));
  }
  function agentRow(agent, tool) {
    const row=element('details',undefined,'model-detail-row'), summary=element('summary');row.dataset.agent=agent.kind+':'+agent.name;row.open=expanded.has(row.dataset.agent);
    const source=agent.inherits ? state() : agent;
    const title=element('span',undefined,'model-detail-label');title.append(element('strong',tool?tool.name:agent.name.replaceAll('_',' ')),element('small',tool?subscriptionStatus(tool)+' · '+(agent.model||'CLI default'):agent.inherits ? 'Uses the orchestrator model' : agent.model || 'CLI default','hint'));
    const brand=agent.kind==='cli' ? specialistBrand('cli_'+agent.name) : providerBrand(source.provider);
    summary.append(brandIcon(brand,agent.kind==='cli'?'bot':'cpu'),title,...(tool?signInButton(tool):[]),element('span',agent.kind==='cli'?'Local CLI':'Native specialist','hint'));row.append(summary);
    row.append(facts([['Provider',source.provider ? providerLabel(source.provider) : 'CLI default'],['Model',source.model || 'CLI default'],['Authentication',agent.auth],['Continuation',agent.continuation],['Live guidance',agent.steering?'Supported':'Unavailable'],['Structured questions',agent.questions?'Supported':'Unavailable'],['Edits',agent.kind==='cli'?(agent.allow_edits?'Reviewable patches when task scope permits':'Read only'):(agent.name==='code'?'Isolated coding when enabled':'Read only')],['Step limit',agent.max_steps||undefined],['Timeout',agent.timeout_seconds?agent.timeout_seconds+' seconds':undefined]]));
    if(agent.kind!=='cli' && agent.name!=='code' && assign) {
      const form=element('form'), label=element('label','Model for this specialist'),select=element('select');select.setAttribute('aria-label','Model for '+agent.name.replaceAll('_',' '));
      const choices=[{provider:'',model:'',label:'Use orchestrator model'},...(state().composer?.models||[]).filter(model=>!model.unavailable&&!model.review)];
      for(const [index,model] of choices.entries()){const option=element('option',model.label||model.model);option.value=String(index);option.selected=agent.inherits?index===0:model.provider===agent.provider&&model.model===agent.model;select.append(option)}
      const stepsLabel=element('label','Step limit'),steps=element('input');steps.type='number';steps.min='1';steps.max='32';steps.value=String(agent.max_steps||8);steps.setAttribute('aria-label','Step limit for '+agent.name.replaceAll('_',' '));
      const preview=element('div'),submit=element('button','Review assignment');submit.type='submit';label.append(select);stepsLabel.append(steps);form.append(label,stepsLabel,submit,preview);
      form.addEventListener('submit',async event=>{event.preventDefault();if(busy)return;busy=true;submit.disabled=true;preview.replaceChildren();try{const model=choices[Number(select.value)];const result=await assign({action:'specialist_review',role:agent.name,provider:model.provider,model:model.model,max_steps:Number(steps.value),inherit:Number(select.value)===0});if(!result.review?.id)throw Error('Assignment review is unavailable.');preview.append(element('p',(model.label||model.model)+' · '+steps.value+' steps. Applies to future tasks, including subsequent scheduled runs. Existing permissions and CLI login stay the same.'));const save=button('Save assignment',async()=>{save.disabled=true;try{const saved=await assign({action:'specialist_save',reviewId:result.review.id});if(!saved.confirmed)throw Error('Assignment was not saved.');await load();}catch(error){notice.textContent=error.message;notice.hidden=false;save.disabled=false;}});preview.append(save);}catch(error){notice.textContent=error.message;notice.hidden=false;}finally{busy=false;submit.disabled=false;}});
      select.addEventListener('change',()=>preview.replaceChildren());steps.addEventListener('input',()=>preview.replaceChildren());row.append(form);
    }
    return row;
  }
  function teamPicker() {
    const panel = element('details', undefined, 'model-detail-row');
    const form = element('form');
    const choices = [
      ['source_researcher', 'Source researcher'],
      ['spreadsheet_analyst', 'Spreadsheet analyst'],
      ['claim_verifier', 'Claim verifier'],
    ];
    const fields = choices.map(([name, title], index) => {
      const label = element('label');
      const check = element('input');
      check.type = 'checkbox';
      check.value = name;
      check.checked = index < 2;
      label.append(check, document.createTextNode(' ' + title));
      form.append(label);
      return check;
    });
    const start = element('button', 'Compose team request', 'primary');
    const hint = element('p', 'Each specialist reviews the selected source with its assigned model. The main assistant combines their findings.', 'hint');
    const error = element('p', '', 'issue');
    error.setAttribute('role', 'status');
    form.append(start, error);
    form.addEventListener('submit', event => {
      event.preventDefault();
      const selected = fields.filter(field => field.checked).map(field => field.value);
      if (selected.length < 2) {
        error.textContent = 'Choose at least two specialists.';
        return;
      }
      try {
        composeTeam(selected);
      } catch (err) {
        error.textContent = err.message;
      }
    });
    panel.append(element('summary', 'Run a specialist team'), hint, form);
    return panel;
  }
  function render() {
    const current=state(), composer=current.composer;
    const searchFocused = document.activeElement === search;
    for(const row of body.querySelectorAll('details[data-agent]')) { if(row.open)expanded.add(row.dataset.agent);else expanded.delete(row.dataset.agent); }
    const label = composer?.models?.find(model => model.provider === current.provider && model.model === current.model)?.label || current.model;
    const currentSource = modelSource({ provider: current.provider, model: current.model, label });
    currentModel.replaceChildren(brandIcon(currentSource.brand, currentSource.fallback), element('span', label || 'No model selected'),
      element('small', 'Chat model', 'hint'), icon('chevron-down'));
    modelFacts.replaceChildren(...facts([['Provider',current.provider?providerLabel(current.provider):'Not configured'],['Processing',composer?.readiness?.processing?.description],['Access',composer?.readiness?.issue || 'Configured'],['Task length',composer?.budget?'Up to '+composer.budget.work_steps+' steps a task':undefined]]).childNodes);
    for(const [id,node] of buttons){node.setAttribute('aria-selected',String(selected===id));node.tabIndex=selected===id?0:-1;node.disabled=busy;}
    const voiceSelected = selected === 'voice';
    overview.hidden = voiceSelected;
    footer.hidden = selected === 'orchestrator' || voiceSelected;
    providerSetup.hidden = selected !== 'orchestrator' && !voiceSelected;
    body.setAttribute('aria-labelledby','models-tab-'+selected);
    if (voiceSelected) {
      if (body.firstElementChild !== voice.settings) body.replaceChildren(voice.settings);
      return;
    }
    body.replaceChildren();
    if(selected==='orchestrator') {
      body.append(element('h3', 'Chat models you can use', 'sr-only'));
      body.append(catalog); renderCatalog();
      if (assign && inventory?.fallbacks) body.append(backupSection());
      if(composer?.disabled)body.append(element('p',composer.disabled,'hint'));
      if (searchFocused) search.focus({ preventScroll: true });
    } else {
      const cli=selected==='cli';const agents=inventory?.agents?.filter(agent=>(agent.kind==='cli')===cli)||[];
      body.append(heading(cli?'Coding agents':'Helpers',cli?'Coding tools installed on this computer, such as Codex or Claude Code. They use their own sign-in and billing.':'Helpers take on parts of a task, such as research or files. They use the chat model unless you pick another.'));
      if (!cli && composeTeam) body.append(teamPicker());
      if(!inventory)body.append(element('p','Loading model assignments…','hint'));
      else if(!agents.length&&!(cli&&subs?.length))body.append(element('p',cli?'No coding agents set up yet.':'No helpers available.','hint'));
      if(cli)body.append(...codingAgentRows(agents));
      else for(const agent of agents)body.append(agentRow(agent));
      if(cli)body.append(element('p','Sign-in is checked here; the installed version is checked when a task starts.','hint'));
    }
  }
  async function selectModel(model) { if(busy)return;busy=true;notice.hidden=true;render();try{await choose(model); }catch(error){notice.textContent=error.message;notice.hidden=false;}finally{busy=false;render();} }
  const categories = [['orchestrator', 'Chat model'], ['native', 'Helpers'], ['cli', 'Coding agents']];
  if (voice) categories.push(['voice', 'Voice']);
  for(const [id,label] of categories) {
    const tab=button(label,()=>{notice.hidden=true;selected=id;render();buttons.get(id).focus();motion.reveal();if (id === 'voice' || !inventory) void load();});tab.id='models-tab-'+id;tab.setAttribute('role','tab');tab.setAttribute('aria-controls',body.id);buttons.set(id,tab);tabs.append(tab);
    tab.addEventListener('keydown',event=>{if(!['ArrowLeft','ArrowRight','Home','End'].includes(event.key))return;event.preventDefault();const values=[...buttons.values()],at=values.indexOf(tab),next=event.key==='Home'?0:event.key==='End'?values.length-1:(at+(event.key==='ArrowLeft'?-1:1)+values.length)%values.length;values[next].click();});
  }
  async function load() {
    if (selected === 'voice') return voice.load();
    if (selected === 'cli') void loadSubs();
    if (loadingInventory) return;
    loadingInventory = true;
    notice.hidden = true;
    root.setAttribute('aria-busy', 'true');
    try {
      const result = await request();
      inventory = result.inventory;
      if (!inventory) throw Error('Model assignments are unavailable. Refresh to try again.');
      render();
    } catch (error) {
      notice.textContent = error.message;
      notice.hidden = selected === 'voice';
    } finally {
      loadingInventory = false;
      root.removeAttribute('aria-busy');
    }
  }
  const refresh = button(undefined, () => void load(), 'quiet models-refresh');
  refresh.append(icon('refresh-cw')); refresh.setAttribute('aria-label', 'Refresh'); refresh.title = 'Refresh models';
  searchField.append(icon('search'), search); toolbar.append(searchField, refresh); catalog.append(toolbar, results);
  const providerSetup = button('Provider setup', () => providers());
  const header = element('div', undefined, 'models-header'); header.append(tabs, providerSetup);
  const footer = element('div', undefined, 'review-actions'); footer.append(button('Refresh', () => void load()));
  root.append(overview, header, notice, body, footer);render();
  return {element:root,load,update(){const current=state(),next=JSON.stringify([current.provider,current.model,current.composer]);if(signature!==next){signature=next;render();}}};
}
