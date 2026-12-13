import { element } from './text.mjs';
import { icon } from './icons.mjs';

const categories = ['Preferences', 'About you', 'Personal context', 'Projects and goals', 'Guidance', 'Suggestions', 'Routines'];
const topicIcons = { Preferences: 'lightbulb', 'About you': 'brain', 'Personal context': 'book-open', 'Projects and goals': 'workflow', Guidance: 'list-checks', Suggestions: 'lightbulb', Routines: 'book-open' };
const topicDescriptions = {
  Preferences: 'How you like things: your style, habits, and preferences.',
  'About you': 'Facts you have shared about yourself.',
  'Personal context': 'Decisions and useful context you have chosen to keep.',
  'Projects and goals': 'Your projects and context saved for specific responsibilities. Goal-scoped items stay with their goal.',
  Guidance: 'Learned instructions. Suggestions awaiting review are not active guidance.',
  Suggestions: 'Potentially useful context awaiting your review. Proposals are not active memories.',
  Routines: 'Save instructions once and use them in any chat. Routines can also ask for inputs and a separate review.',
};
function categoryName(name) {
  return ({ 'Projects and goals': 'Project context', Routines: 'Skills and routines' })[name] || name;
}
const skillHint = 'Saved across chats. Using a skill fills a draft. Access, approvals and schedules stay separate.';
function skillName(value = '') {
  const input = element('input');
  input.placeholder = 'Skill name'; input.setAttribute('aria-label', 'Skill name'); input.maxLength = 256; input.value = value;
  return input;
}
function button(label, action, className = 'quiet') {
  const node = element('button', label, className);
  node.type = 'button'; node.addEventListener('click', action); return node;
}
function date(value) {
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? '' : parsed.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
}
export function memoryPane({ request, manage, useSkill, initialCategory = 'Preferences', newSkill }) {
  const root = element('section', undefined, 'memory-pane-content');
  root.append(element('p', 'Manage what Hot Cross Buns remembers across chats.', 'hint'));
  const form = element('form', undefined, 'memory-search');
  const search = element('input');
  search.type = 'search'; search.placeholder = 'Search this section…'; search.setAttribute('aria-label', 'Search memory');
  const submit = element('button', 'Search', 'quiet'); submit.type = 'submit';
  form.append(search, submit);
  const tools = element('div', undefined, 'memory-tools');
  const add = button('Add memory', () => {
    creation.hidden = !creation.hidden;
    if (!creation.hidden) {
      if (!newText.value && !name.value) type.value = category === 'Routines' ? 'skill' : 'fact';
      showFields();
      (type.value === 'skill' ? name : newText).focus();
    }
  });
  add.prepend(icon('plus'));
  tools.append(add, button('Memory & privacy', () => manage('/memory')), button('Refresh', () => void load()));
  const creation = element('form', undefined, 'memory-create'); creation.hidden = true;
  const type = element('select'); type.setAttribute('aria-label', 'Memory type');
  for (const [value, label] of [['fact', 'About you'], ['preference', 'Preference'], ['note', 'Personal context'], ['skill', 'Skill']]) {
    const option = element('option', label); option.value = value; type.append(option);
  }
  const name = skillName(), guidance = element('p', skillHint, 'hint');
  const newText = element('textarea'); newText.required = true;
  const save = element('button', 'Save memory', 'send'); save.type = 'submit';
  creation.append(element('h3', 'Add a memory'), type, name, newText, guidance, save, button('Cancel', () => { creation.hidden = true; add.focus(); }));
  function showFields() {
    const skill = type.value === 'skill';
    name.hidden = guidance.hidden = !skill;
    name.required = skill;
    newText.rows = skill ? 5 : 3;
    newText.maxLength = skill ? 32768 : 4096;
    newText.placeholder = skill ? 'What should this skill do?' : 'What would you like me to remember?';
    newText.setAttribute('aria-label', skill ? 'Skill instructions' : 'New memory');
    save.textContent = skill ? 'Save skill in Memory' : 'Save memory';
  }
  type.addEventListener('change', showFields);
  if (typeof newSkill === 'string') {
    creation.hidden = false; type.value = 'skill'; newText.value = newSkill;
  }
  showFields();
  const warning = element('div', undefined, 'memory-warnings'); warning.setAttribute('role', 'status');
  const error = element('p', undefined, 'issue'); error.setAttribute('role', 'alert'); error.hidden = true;
  const layout = element('div', undefined, 'memory-layout');
  const nav = element('nav', undefined, 'memory-topics'); nav.setAttribute('aria-label', 'Memory topics');
  const content = element('div', undefined, 'memory-content');
  const list = element('div');
  const pages = element('div', undefined, 'memory-pagination');
  content.append(list, pages); layout.append(nav, content);
  root.append(form, tools, creation, warning, error, layout);
  let catalog, category = initialCategory, page = 0, busy = false, initialized = false;
  async function perform(operation) {
    if (busy) return;
    busy = true; error.hidden = true;
    root.setAttribute('aria-busy', 'true');
    for (const node of root.querySelectorAll('button, input, textarea, select')) node.disabled = true;
    try { await operation(); }
    catch (issue) { error.textContent = issue.message; error.hidden = false; }
    finally {
      busy = false; root.removeAttribute('aria-busy');
      for (const node of root.querySelectorAll('button, input, textarea, select')) node.disabled = node.dataset.unavailable === 'true';
    }
  }
  const params = () => ({ query: search.value.trim(), category, page });
  async function load() {
    await perform(async () => {
      catalog = await request({ action: 'list', ...params() });
      if (!initialized && category !== 'Routines' && catalog.total && !catalog.categories[category]) {
        category = categories.find(name => catalog.categories[name]) || category;
        catalog = await request({ action: 'list', ...params() });
      }
      initialized = true; render();
    });
  }
  function render() {
    page = catalog.page;
    nav.replaceChildren(...categories.map(name => {
      const choice = button(categoryName(name), () => { category = name; page = 0; void load(); });
      choice.setAttribute('aria-current', String(name === category));
      choice.prepend(icon(topicIcons[name]));
      choice.append(element('span', String(catalog.categories[name] || 0), 'memory-count'));
      choice.title = topicDescriptions[name];
      return choice;
    }));
    nav.children[3].before(element('p', 'Related context', 'hint memory-nav-label'));
    warning.replaceChildren(...(catalog.warnings || []).map(text => element('p', text, 'hint')));
    list.replaceChildren();
    const categoryTitle = categoryName(category);
    list.append(element('h3', categoryTitle), element('p', topicDescriptions[category], 'hint memory-category-description'));
    const localFile = catalog.markdown_files?.find(file => file.category === category);
    if (localFile) {
      const file = element('details', undefined, 'memory-source');
      file.append(element('summary', 'Local Markdown file'), element('code', localFile.path), element('p', category === 'Routines' ? 'This index is read-only. Edit skills here in Memory.' : 'Edit existing memory between its markers. Refresh Memory to import changes.', 'hint'));
      list.append(file);
    }
    const visibleEntries = catalog.entries.filter(topic => topic.kind !== 'note');
    if (!visibleEntries.length) list.append(element('p', search.value ? 'No matching items in this section.' : 'Nothing here yet.', 'memory-empty hint'));
    for (const name of categories) {
      const entries = visibleEntries.filter(topic => topic.category === name);
      if (!entries.length) continue;
      const section = element('section', undefined, 'memory-section');
      for (const topic of entries) section.append(topicView(topic));
      list.append(section);
    }
    pages.replaceChildren();
    if (catalog.pages > 1) {
      const previous = button('Previous', () => { page--; void load(); });
      const next = button('Next', () => { page++; void load(); });
      previous.dataset.unavailable = String(page === 0); next.dataset.unavailable = String(page + 1 >= catalog.pages);
      pages.append(previous, element('span', `${page + 1} / ${catalog.pages} · ${catalog.matched} topics`, 'hint'), next);
    }
  }
  function topicView(topic) {
    const node = element('details', undefined, 'memory-topic');
    const summary = element('summary');
    const heading = element('span', undefined, 'memory-topic-heading');
    const derivedTitle = /^(Fact|Preference|Note|Decision)$/i.test(topic.title);
    const title = derivedTitle ? topic.text.split('\n')[0].slice(0, 90) : topic.title;
    heading.append(element('span', title, 'memory-topic-title'));
    if (!derivedTitle && title !== topic.text) heading.append(element('span', topic.text.slice(0, 100), 'memory-excerpt'));
    if (!['Active', 'Saved'].includes(topic.status)) heading.append(element('small', topic.status, 'memory-status'));
    const chevron = icon('chevron-right'); chevron.classList.add('disclosure-icon');
    summary.append(icon(topic.icon || topicIcons[topic.category]), heading, chevron);
    const body = element('div', undefined, 'memory-topic-body');
    const text = element('p', topic.text, 'memory-text');
    text.hidden = title === topic.text;
    const source = element('details', undefined, 'memory-source');
    source.append(element('summary', 'Source details'));
    for (const [label, value] of [['Why saved', topic.why_saved], ['Source', topic.source], ['Exact source statement', topic.source_quote], ['Updated', date(topic.updated_at)], ['Source chat', topic.conversation_id], ['Record', topic.id]]) if (value) source.append(element('p', label + ' · ' + value));
    if (topic.memory_context) {
      const context = topic.memory_context;
      source.append(element('p', 'State · ' + context.state));
      for (const [label,value] of [['Applies to',context.applies_to?.join(', ')],['Entity',context.entity],['Valid from',context.valid_from],['Valid until',context.valid_until],['Timezone',context.timezone]]) if(value)source.append(element('p',label+' · '+value));
    }
    for (const dependency of topic.dependencies || []) source.append(element('p','Depends on · '+dependency.id+' · revision '+dependency.revision));
    for (const prior of topic.related || []) source.append(element('p','Existing memory under review · '+prior));
    if (topic.recall_issue) source.append(element('p',topic.recall_issue,'hint'));
    const actions = element('div', undefined, 'memory-controls');
    if (topic.editable) {
      const editButton = button('Edit', edit), forgetButton = button('Forget', forget);
      editButton.prepend(icon('pencil')); forgetButton.prepend(icon('trash-2'));
      actions.append(editButton, forgetButton);
    } else if (topic.kind === 'candidate') {
      if (topic.reviewable) actions.append(button('Review and save', () => {
        const confirmation=element('div');
        confirmation.append(element('p','Save this exact statement and its shown applicability for future chats? Any listed existing memories will be reconciled with it.','hint'),element('p',topic.text,'memory-text'),element('p',topic.why_saved,'hint'));
        if(topic.memory_context)confirmation.append(element('p','State: '+topic.memory_context.state+' · '+(topic.memory_context.applies_to?.join(', ')||'No task-topic restriction'),'hint'));
        for(const prior of topic.related||[])confirmation.append(element('p','Existing: '+prior,'memory-text'));
        confirmation.append(button('Accept memory',()=>void change('accept')),button('Cancel',()=>confirmation.replaceWith(actions)));
        actions.replaceWith(confirmation);
      }));
      actions.append(button('Decline suggestion',()=>void change('reject')));
    } else if (topic.kind === 'skill') {
      if (useSkill && topic.status === 'Enabled') actions.append(button('Add to draft', () => void inspectSkill(true)));
      actions.append(button('View or edit skill', () => void inspectSkill(false)), button('Manage availability', () => manage('/routines')));
    } else if (topic.kind === 'routine') actions.append(button('Manage routine',()=>manage('/routines')));
    else if (topic.kind === 'note' && topic.recall_issue) actions.append(element('p','Recreate derived context from current sources before using it again.','hint'));
    else if (topic.kind === 'guidance') actions.append(button('Manage guidance', () => manage('/learnings')));
    else actions.append(button('Manage goal', () => manage('/goals')));
    if (topic.can_manage_recall) {
      const controls=element('div',undefined,'memory-controls');
      controls.append(button(topic.recall_policy?.pinned?'Unpin':'Pin for recall',()=>void change(topic.recall_policy?.pinned?'unpin':'pin')));
      const snoozed=topic.recall_policy?.snoozed_until && new Date(topic.recall_policy.snoozed_until)>new Date();
      controls.append(button(snoozed?'Resume recall':'Snooze for 7 days',()=>void change(snoozed?'unsnooze':'snooze','',snoozed?{}:{until:new Date(Date.now()+7*86400000).toISOString()})));
      const excluded=catalog.excluded_ids?.includes(topic.id);
      controls.append(button(excluded?'Include for next task':'Not useful here · omit next task',()=>void change(excluded?'include':'exclude')));
      body.append(controls);
    }
    body.append(text, source, actions); node.append(summary, body);
    async function inspectSkill(insert) {
      const identity = { id: topic.id, revision: topic.revision };
      await perform(async () => {
        const [skill] = (await request({ action: 'skill_read', ...identity })).skills;
        if (!skill || skill.id !== topic.id || skill.revision !== topic.revision || !skill.text) throw Error('Refresh Memory and reopen this skill.');
        if (insert) {
          if (!skill.enabled) throw Error('This skill is disabled.');
          return useSkill(skill.text);
        }
        const form = element('form', undefined, 'memory-create');
        const title = skillName(skill.name); title.required = true;
        const input = element('textarea'); input.setAttribute('aria-label', 'Skill instructions');
        input.value = skill.text; input.rows = 6; input.maxLength = 32768; input.required = true;
        const update = element('button', 'Save changes', 'send'); update.type = 'submit';
        const controls = element('div', undefined, 'memory-controls');
        const remove = button('Forget skill', () => {
          const confirmation = element('div', undefined, 'memory-forget');
          confirmation.append(element('p', 'Forget “' + skill.name + '” across all chats? Existing messages and drafts will remain.', 'hint'),
            button('Confirm removal', () => void perform(() => changeSkill({ action: 'skill_forget', ...identity }))),
            button('Cancel', () => confirmation.replaceWith(controls)));
          controls.replaceWith(confirmation);
        });
        controls.append(update, remove, button('Cancel', () => form.replaceWith(actions)));
        form.append(title, input, element('p', skillHint, 'hint'), controls);
        form.addEventListener('submit', event => {
          event.preventDefault();
          if (!controls.isConnected) return;
          void perform(() => changeSkill({ action: 'skill_edit', ...identity, name: title.value, text: input.value }));
        });
        actions.replaceWith(form);
        title.focus();
      });
    }
    function edit() {
      const label = element('label', 'Saved memory');
      const input = element('textarea'); input.value = topic.text; input.rows = 5; input.maxLength = topic.kind === 'note' ? 65536 : 4096; label.append(input);
      const controls = element('div', undefined, 'memory-controls');
      controls.append(button('Save', () => void change('correct', input.value)), button('Cancel', () => { label.replaceWith(text); controls.replaceWith(actions); }));
      text.replaceWith(label); actions.replaceWith(controls); input.focus();
    }
    function forget() {
      const confirm = element('div', undefined, 'memory-forget');
      confirm.append(element('p', 'Remove this item from future recall? Original chat messages remain.', 'hint'), button('Forget memory', () => void change('forget')), button('Cancel', () => confirm.replaceWith(actions)));
      actions.replaceWith(confirm);
    }
    async function change(action, text = '', extra = {}) {
      await perform(async () => {
        catalog = await request({ action, id: topic.id, revision: topic.revision, text, ...params(), ...extra });
        render();
      });
    }
    return node;
  }
  async function changeSkill(action) {
    await request(action);
    if (action.action === 'skill_create') {
      category = 'Routines'; search.value = ''; page = 0;
      creation.hidden = true; name.value = ''; newText.value = '';
    }
    list.replaceChildren(); pages.replaceChildren();
    catalog = await request({ action: 'list', ...params() });
    render();
  }
  form.addEventListener('submit', event => { event.preventDefault(); page = 0; void load(); });
  creation.addEventListener('submit', event => {
    event.preventDefault();
    void perform(async () => {
      if (type.value === 'skill') return changeSkill({ action: 'skill_create', name: name.value, text: newText.value });
      const nextCategory = { fact: 'About you', preference: 'Preferences', note: 'Personal context' }[type.value];
      const result = await request({ action: 'add', memory_kind: type.value, text: newText.value, query: '', category: nextCategory, page: 0 });
      category = nextCategory; search.value = ''; page = 0; catalog = result;
      creation.hidden = true; newText.value = ''; render();
    });
  });
  return { element: root, load };
}
