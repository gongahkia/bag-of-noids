import { emptyPage } from './page-noids.mjs';
import { element } from './text.mjs';
import { icon } from './icons.mjs';

// Skills have their own page (Settings → Skills).
const categories = ['Preferences', 'About you', 'Personal context', 'Projects and goals', 'Guidance', 'Suggestions'];
// The Memory plugin's noid (work_plugin_looks.go).
export const memoryLook = { color: '#e0337f', points: 'o 36 27 18 17 / o 64 27 18 17 / o 22 50 17 19 / o 78 50 17 19 / o 36 74 19 17 / 45 12, 64 13, 82 46, 74 82, 50 88, 26 82, 18 46, 36 13 / ~ 50 14, 50 32 / ~ 50 67, 50 85 / ~ 26 68, 33 76, 41 70 / ~ 74 68, 67 76, 59 70 / @ 36 49, 64 49' };
const topicIcons = { Preferences: 'lightbulb', 'About you': 'brain', 'Personal context': 'book-open', 'Projects and goals': 'workflow', Guidance: 'list-checks', Suggestions: 'lightbulb' };
const topicDescriptions = {
  Preferences: 'How you like things: your style, habits, and preferences.',
  'About you': 'Facts you have shared about yourself.',
  'Personal context': 'Decisions and useful context you have chosen to keep.',
  'Projects and goals': 'Your projects and context saved for specific responsibilities. Goal-scoped items stay with their goal.',
  Guidance: 'Learned instructions. Suggestions awaiting review are not active guidance.',
  Suggestions: 'Potentially useful context awaiting your review. Proposals are not active memories.',
};
function categoryName(name) {
  return ({ 'Projects and goals': 'Project context' })[name] || name;
}
function button(label, action, className = 'quiet') {
  const node = element('button', label, className);
  node.type = 'button'; node.addEventListener('click', action); return node;
}
function date(value) {
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? '' : parsed.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
}
export function memoryPane({ request, manage, about, initialCategory = 'Preferences' }) {
  const root = element('section', undefined, 'memory-pane-content');
  root.append(element('p', 'Manage what Bag of Noids remembers across chats. Everything is stored on this computer.', 'hint'));
  const you = element('section', undefined, 'memory-about'); you.hidden = true;
  root.append(you);
  const form = element('form', undefined, 'memory-search');
  const search = element('input');
  search.type = 'search'; search.placeholder = 'Search this section…'; search.setAttribute('aria-label', 'Search memory');
  form.append(search);
  const foot = element('div', undefined, 'settings-foot');
  const add = button('Add memory', () => { creation.hidden = !creation.hidden; if (!creation.hidden) { creation.scrollIntoView({ block: 'nearest' }); creation.querySelector('textarea').focus(); } }, 'settings-add'); add.prepend(icon('plus'));
  foot.append(add);
  const creation = element('form', undefined, 'memory-create'); creation.hidden = true;
  const type = element('select'); type.setAttribute('aria-label', 'Memory type');
  for (const [value, label] of [['fact', 'About you'], ['preference', 'Preference'], ['note', 'Personal context']]) {
    const option = element('option', label); option.value = value; type.append(option);
  }
  const newText = element('textarea'); newText.rows = 3; newText.maxLength = 4096; newText.required = true; newText.placeholder = 'What would you like me to remember?'; newText.setAttribute('aria-label', 'New memory');
  const save = element('button', 'Save memory', 'send'); save.type = 'submit';
  creation.append(element('h3', 'Add a memory'), type, newText, save, button('Cancel', () => { creation.hidden = true; }));
  const warning = element('div', undefined, 'memory-warnings'); warning.setAttribute('role', 'status');
  const error = element('p', undefined, 'issue'); error.setAttribute('role', 'alert'); error.hidden = true;
  const layout = element('div', undefined, 'memory-layout');
  const nav = element('nav', undefined, 'memory-topics'); nav.setAttribute('aria-label', 'Memory topics');
  const content = element('div', undefined, 'memory-content');
  const list = element('div');
  const pages = element('div', undefined, 'memory-pagination');
  content.append(list, pages); layout.append(nav, content);
  root.append(form, warning, error, layout, creation, foot);
  let catalog, category = initialCategory, page = 0, busy = false, initialized = false, showEmpty = false, summed;
  const saved = () => categories.reduce((sum, name) => sum + (catalog.categories[name] || 0), 0);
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
      if (!initialized && saved() && !catalog.categories[category]) {
        category = categories.find(name => catalog.categories[name]) || category;
        catalog = await request({ action: 'list', ...params() });
      }
      initialized = true; render();
    });
    void sumUp();
  }
  // A short text about the person from what is saved, written again when that changes.
  async function sumUp() {
    const now = JSON.stringify([catalog?.categories, catalog?.entries?.map(topic => topic.revision)]);
    if (!about || !catalog || now === summed) return;
    summed = now;
    try {
      const { text } = await about();
      you.replaceChildren(...(text ? [element('h3', 'About you'), element('p', text)] : [])); you.hidden = !text;
    } catch { summed = undefined; } // the memories themselves are still listed
  }
  // Refreshes itself when the window is looked at again, unless something is open.
  const again = () => {
    if (!root.isConnected) { window.removeEventListener('focus', again); return; }
    if (!busy && initialized && creation.hidden && !root.contains(document.activeElement) && !root.querySelector('details[open], .memory-content textarea')) void load();
  };
  window.addEventListener('focus', again);
  function render() {
    page = catalog.page;
    const shown = categories.filter(name => showEmpty || catalog.categories[name] || name === category);
    nav.replaceChildren(...shown.map(name => {
      const choice = button(categoryName(name), () => { category = name; page = 0; void load(); });
      choice.setAttribute('aria-current', String(name === category));
      choice.prepend(icon(topicIcons[name]));
      choice.append(element('span', String(catalog.categories[name] || 0), 'memory-count'));
      choice.title = topicDescriptions[name];
      return choice;
    }));
    const related = shown.findIndex(name => categories.indexOf(name) > 2);
    if (related > 0) nav.children[related].before(element('p', 'Related context', 'hint memory-nav-label'));
    if (showEmpty || shown.length < categories.length) {
      const toggle = button(showEmpty ? 'Hide empty sections' : 'Show empty sections', () => { showEmpty = !showEmpty; render(); nav.querySelector('.memory-empty-toggle')?.focus(); }, 'quiet memory-empty-toggle');
      toggle.setAttribute('aria-expanded', String(showEmpty)); nav.append(toggle);
    }
    warning.replaceChildren(...(catalog.warnings || []).map(text => element('p', text, 'hint')));
    list.replaceChildren();
    const categoryTitle = categoryName(category);
    list.append(element('h3', categoryTitle), element('p', topicDescriptions[category], 'hint memory-category-description'));
    const visibleEntries = catalog.entries.filter(topic => topic.kind !== 'note');
    if (!visibleEntries.length) list.append(search.value ? element('p', 'No matching items in this section.', 'memory-empty hint') : emptyPage('memory',
      'Nothing here yet. Tell Noids in chat, such as “Remember that I prefer mornings”, or choose Add memory.', 'memory-empty'));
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
    } else if (topic.kind === 'note' && topic.recall_issue) actions.append(element('p','Recreate derived context from current sources before using it again.','hint'));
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
    function edit() {
      const editor = element('div'), label = element('label', 'Saved memory');
      const input = element('textarea'); input.value = topic.text; input.rows = 5;
      input.maxLength = topic.kind === 'note' ? 65536 : 4096;
      label.append(input); editor.append(label);
      const controls = element('div', undefined, 'memory-controls');
      controls.append(button('Save', () => void change('correct', input.value)), button('Cancel', () => { editor.replaceWith(text); controls.replaceWith(actions); }));
      text.replaceWith(editor); actions.replaceWith(controls); input.focus();
    }
    function forget() {
      const confirm = element('div', undefined, 'memory-forget');
      confirm.append(element('p', 'Remove this item from future recall? Original chat messages remain.', 'hint'), button('Forget memory', () => void change('forget')), button('Cancel', () => confirm.replaceWith(actions)));
      actions.replaceWith(confirm);
    }
    async function change(action, text = '', extra = {}) {
      await perform(async () => {
        catalog = await request({ action, id: topic.id, revision: topic.revision, text, ...extra, ...params() });
        render();
      });
      void sumUp();
    }
    return node;
  }
  form.addEventListener('submit', event => { event.preventDefault(); page = 0; void load(); });
  // Results follow the typing, as in Settings.
  let typing;
  search.addEventListener('input', () => { clearTimeout(typing); typing = setTimeout(() => form.requestSubmit(), 250); });
  creation.addEventListener('submit', event => {
    event.preventDefault();
    void perform(async () => {
      const nextCategory = { fact: 'About you', preference: 'Preferences', note: 'Personal context' }[type.value];
      const result = await request({ action: 'add', memory_kind: type.value, text: newText.value, query: '', category: nextCategory, page: 0 });
      category = nextCategory; search.value = ''; page = 0; catalog = result;
      creation.hidden = true; newText.value = ''; render();
    }).then(sumUp);
  });
  return { element: root, load };
}
