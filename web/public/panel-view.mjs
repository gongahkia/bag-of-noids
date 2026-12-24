// Backend panels (connections, permissions, memory, usage, forms and
// confirmations) drawn as the detail view's nodes. The caller owns the dialog
// and decides when a panel changed.
import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { brandIcon } from './brands.mjs';
import { panelField } from './fields.mjs';
import { usageView, usageLimits } from './usage.mjs';
import { memorySyncView } from './memory-sync.mjs';
import { permissionsPage, browserPage, pluginsPage, basketPage, laptopsPage, noidsPage, searchPage } from './settings-pages.mjs';

function button(label, action, className = "quiet") {
  const node = element("button", label, className);
  node.type = "button";
  node.addEventListener("click", action);
  return node;
}

// Settings pages drawn from the backend panel use the same grouped lists as
// Settings: rows gather into rounded groups under their headings, with the
// row's state or next step on the right.
const settingsPanels = new Set(['connections', 'permissions', 'browser', 'computer', 'data', 'extensions', 'basket', 'laptops', 'noids', 'recovery']);
export function settingsPanel(nodes, panel) {
  const root = element('div', undefined, 'settings-view settings-panel');
  const rows = panel.rows || [];
  let group, heading, tools;
  const sections = new Map();
  for (const node of nodes) {
    const isRow = node.matches?.('button.option');
    if (node.tagName === 'H3') {
      heading = node.textContent; root.append(node); group = undefined;
      // A section that explains this group becomes its first row: the current
      // setting, then what it means.
      const section = sections.get(heading);
      if (section) {
        sections.delete(heading);
        section.remove();
        const lines = [...section.querySelectorAll(':scope > p')].map(line => line.textContent);
        group = element('div', undefined, 'settings-group');
        const intro = element('div', undefined, 'settings-intro settings-text');
        if (lines.length) intro.append(element('strong', lines[0]));
        // The current setting leads; longer explanations fold away.
        if (lines.slice(1).join(' ').length > 90) {
          const more = element('details', undefined, 'settings-more');
          more.append(element('summary', 'How this works'));
          for (const line of lines.slice(1)) more.append(element('small', line, 'hint'));
          intro.append(more);
        } else for (const line of lines.slice(1)) intro.append(element('small', line, 'hint'));
        for (const extra of section.querySelectorAll(':scope > dl')) intro.append(extra);
        group.append(intro);
        root.append(group);
      }
      continue;
    }
    if (!isRow) {
      const title = node.matches?.('.view-section') && node.querySelector(':scope > h3, :scope > summary')?.textContent;
      if (title) sections.set(title, node);
      root.append(node); group = undefined; continue;
    }
    const item = rows.find(row => row.label === node.dataset.label);
    // A bare command such as Refresh is not a setting; keep it as a quiet action.
    if (item && !item.group && !item.detail && !item.icon && !item.brand && !item.state && !item.state_label) {
      if (!tools) { tools = element('div', undefined, 'settings-tools'); root.prepend(tools); }
      node.className = 'settings-action'; tools.append(node); continue;
    }
    if (!group) { group = element('div', undefined, 'settings-group'); root.append(group); }
    const mark = node.querySelector('.brand-mark, .app-icon');
    const text = element('span', undefined, 'settings-text');
    text.append(element('strong', item?.label || node.dataset.label || ''));
    for (const small of node.querySelectorAll('small:not(.view-state)')) text.append(small);
    const state = node.querySelector('small.view-state');
    const trail = state ? element('span', state.textContent, 'settings-value') :
      panel.kind === 'connections' && item?.group ? element('span', item.group === 'Connected' ? 'View' : 'Connect', 'settings-link') : icon('chevron-right');
    node.replaceChildren(...[mark, text, trail].filter(Boolean));
    node.className = 'view-link settings-row';
    group.append(node);
  }
  // The page's one-line description leads, under any quiet actions.
  const lead = [...root.children].find(node => node.matches('p.hint') && node.textContent === panel.subtitle);
  if (lead) root.querySelector('.settings-tools') ? root.querySelector('.settings-tools').after(lead) : root.prepend(lead);
  // Long lists, such as every service that can be connected, get a filter.
  const all = [...root.querySelectorAll('.settings-row')];
  if (all.length > 8) {
    const label = element('label', undefined, 'settings-search');
    const search = element('input');
    search.type = 'search'; search.placeholder = 'Search'; search.setAttribute('aria-label', 'Search ' + (panel.title || 'settings'));
    search.addEventListener('input', () => {
      const query = search.value.trim().toLowerCase();
      for (const row of all) row.hidden = !!query && !row.textContent.toLowerCase().includes(query);
      for (const box of root.querySelectorAll('.settings-group')) {
        box.hidden = ![...box.children].some(row => !row.hidden);
        if (box.previousElementSibling?.tagName === 'H3') box.previousElementSibling.hidden = box.hidden;
      }
    });
    label.append(search);
    root.querySelector('.settings-tools') ? root.querySelector('.settings-tools').after(label) : root.prepend(label);
  }
  return root;
}
// Returns the panel's nodes, its title, and `act`, which sends a panel action.
export function panelNodes(panel, deps) {
  const { context, external, frame, call, execute, navigate, sharing } = deps;
  const id = panel.id, nodes = [], fields = new Map();
  const customUsage = panel.kind === 'usage' && panel.usage;
  if (customUsage) nodes.push(usageView(panel.usage));
  if (panel.kind === 'browser' && sharing) {
    const link = element('button', undefined, 'quiet option');
    link.type = 'button';
    link.dataset.label = 'Share tabs with the browser extension';
    link.append(icon('globe'), 'Share tabs with the browser extension', element('small', 'Use tabs from your own Chromium through the Bag of Noids side panel.'));
    link.addEventListener('click', sharing.enter);
    nodes.push(element('h3', 'Your browser'), link);
  }
  const controlStart = nodes.length;
  const act = (action, rest = {}, key) => frame({ type: "panel", ...(key ? { key } : {}), panel: { id, action, ...rest } }, context);
  if (panel.subtitle) nodes.push(element("p", panel.subtitle, "hint"));
  if (panel.notice) nodes.push(element("p", panel.notice, "hint"));
  if (panel.summary?.length) {
    const summary = element('dl', undefined, 'view-facts');
    for (const field of panel.summary) {
      if (panel.kind === 'memory' && ['Learn from chats', 'Refer to earlier chats'].includes(field.label)) continue;
      summary.append(element('dt', field.label), element('dd', field.value));
    }
    nodes.push(summary);
  }
  const afterSummary = nodes.length;
  for (const block of customUsage ? [] : panel.blocks || []) {
    const section = element(block.collapsible ? 'details' : 'section', undefined, 'view-section');
    if (block.title) section.append(element(block.collapsible ? 'summary' : 'h3', block.title));
    for (const line of block.lines || []) section.append(element('p', panel.kind === 'followup' ? line.replace('Press N to choose sources', 'Choose New check to select sources') : line));
    if (block.fields?.length) {
      const fields = element('dl', undefined, 'view-facts');
      for (const field of block.fields) fields.append(element('dt', field.label), element('dd', field.value));
      section.append(fields);
    }
    nodes.push(section);
  }
  if (panel.filter?.options) {
    const label = element('label', 'Show'), select = element('select');
    for (const value of panel.filter.options) { const option = element('option', value.label); option.value = value.value; select.append(option); }
    select.value = panel.filter.value; select.addEventListener('change', () => void execute(() => act('filter', { text: select.value })));
    label.append(select); nodes.push(label);
  }
  let group;
  if (panel.catalog) {
    const label = element("label", "Search conversations");
    const search = element("input");
    search.value = panel.query || "";
    search.addEventListener("keydown", event => {
      if (event.key === "Enter") void execute(() => act("query", { text: search.value }));
    });
    label.append(search);
    nodes.push(label, button("Search", () => void execute(() => act("query", { text: search.value }))));
    if (panel.catalog.has_previous) nodes.push(button("Previous", () => void execute(() => act("previous"))));
    if (panel.catalog.has_next) nodes.push(button("Next", () => void execute(() => act("next"))));
  }
  for (const [row, item] of (panel.rows || []).entries()) {
    if (item.group && item.group !== group) { group = item.group; nodes.push(element('h3', group)); }
    if (!item.input) {
      if (item.label === 'Local tracking' && panel.kind === 'followup-form') { nodes.push(element('p', item.detail, 'hint')); continue; }
      const option = button(item.label, () => void execute(() => act("activate", { row })), "quiet option");
      option.dataset.label = item.label;
      if (!['remote_mcp', 'http_json'].includes(item.icon) && !['JSON API', 'Connect JSON API', 'Custom MCP server'].includes(item.label)) {
        if (item.brand) option.prepend(brandIcon(item.brand, item.icon || "link"));
        else if (item.icon) option.prepend(icon(item.icon));
      }
      if (item.detail) option.append(element("small", item.detail));
      if (item.state_label || item.state) option.append(element('small', item.state_label || item.state, 'view-state'));
      for (const field of item.metadata || []) option.append(element('small', field.label + ' · ' + field.value));
      nodes.push(option);
      continue;
    }
    const control = panelField(item.input, item.label);
    if (!item.input.read_only) fields.set(row, control);
    nodes.push(control.element);
  }
  if (fields.size) {
    const hint = panel.hints?.find(item => /ctrl\s*\+\s*(r|enter)/i.test(item.shortcut));
    nodes.push(button(hint?.action || "Review", () => {
      if (![...fields.values()].every(field => field.valid())) return;
      void execute(() => act('key', {
        fields: Object.fromEntries([...fields].filter(([, field]) => field.type !== 'password' || field.value).map(([index, field]) => [index, field.value])),
      }, hint ? 'ctrl+r' : 'enter'));
    }, 'send'));
  } else if (panel.kind === "confirmation") {
    nodes.push(button(panel.hints?.find(hint => /^(enter|y)$/i.test(hint.shortcut))?.action || "Confirm", () => void execute(() => act("key", {}, "enter")), "send approval-primary"));
  }
  if (["connector", "login"].includes(external)) nodes.push(button("Continue sign-in", () => void execute(() => call({ op: "continue-setup", context }))));
  const controlsFrom = nodes.length;
  if (!fields.size && panel.kind !== 'confirmation') {
    const actions = element("div", undefined, "memory-controls");
    const advanced = element('details', undefined, 'view-advanced'); advanced.append(element('summary', 'Advanced controls'));
    const shown = new Set((panel.rows || []).map(row => row.label.toLowerCase()));
    for (const hint of panel.hints || []) if (/^(ctrl\+[a-z]|[a-z])$/i.test(hint.shortcut)) {
      if (panel.kind === 'memory' && hint.shortcut.toLowerCase() === 'k') continue;
      if (shown.has(hint.action.toLowerCase())) continue;
      if (panel.kind === 'memory' && ['a', 'h'].includes(hint.shortcut.toLowerCase())) {
        const name = hint.shortcut.toLowerCase() === 'a' ? 'Learn from chats' : 'Refer to earlier chats';
        const value = panel.summary?.find(field => field.label === name)?.value;
        const toggle = button(name, () => void execute(() => act('key', {}, hint.shortcut.toLowerCase())), 'setting-switch');
        toggle.setAttribute('role', 'switch'); toggle.setAttribute('aria-checked', String(value === 'On'));
        toggle.disabled = !['On', 'Off'].includes(value);
        const status = element('span', value || 'Checking…'); status.append(icon(value === 'On' ? 'check' : 'x')); toggle.append(status); nodes.push(toggle);
        continue;
      }
      const control = button(hint.action.charAt(0).toUpperCase() + hint.action.slice(1), () => void execute(() =>
        panel.kind === 'memory' && hint.shortcut.toLowerCase() === 'c' ? navigate('/model') :
        act('key', {}, hint.shortcut.toLowerCase())));
      (hint.group === 'more' ? advanced : actions).append(control);
    }
    if (actions.childNodes.length) nodes.push(actions);
    if (advanced.childNodes.length > 1) nodes.push(advanced);
  }
  if (panel.kind === 'memory') {
    // Memory switches sit under the summary rather than below every
    // explanation; device sync is a separate, rarer setup and goes last.
    nodes.splice(afterSummary, 0, ...nodes.splice(controlsFrom));
    nodes.push(memorySyncView({request:body=>call({op:'memory-sync',context,...body})}).element);
  }
  for (const link of panel.links || []) if (/^https?:\/\//.test(link.url)) {
    const node = element('a', link.label); node.href = link.url; node.target = '_blank'; node.rel = 'noopener noreferrer'; nodes.push(node);
  }
  if (customUsage) {
    const controls = element('details', undefined, 'usage-controls');
    controls.append(element('summary', 'Limits & controls'), usageLimits(panel.usage), ...nodes.splice(controlStart));
    controls.append(element('p', 'Limits are shared across this computer and reset at midnight UTC (' + new Date(Date.UTC(new Date().getUTCFullYear(), new Date().getUTCMonth(), new Date().getUTCDate() + 1)).toLocaleTimeString(undefined, { hour: 'numeric', minute: '2-digit' }) + ' your time). Token counts include estimates until reported. They are admission limits, not a billing ceiling.', 'hint'));
    nodes.push(controls);
  }
  if (!nodes.length) nodes.push(element('p', 'This view has no items yet.', 'hint'));
  // Permissions and Browser have their own grouped layouts; anything else the
  // page holds (such as advanced controls) follows them.
  const activate = item => void execute(() => act('activate', { row: item.index }));
  const layout = panel.kind === 'permissions' ? permissionsPage(panel, activate)
    : panel.kind === 'browser' && panel.title === 'Browser' ? browserPage(panel, activate, sharing)
    : panel.kind === 'extensions' ? pluginsPage(panel, activate)
    : panel.kind === 'basket' ? basketPage(panel, activate)
    : panel.kind === 'laptops' ? laptopsPage(panel, activate)
    : panel.kind === 'noids' ? noidsPage(panel, activate)
    : panel.kind === 'search' ? searchPage(panel, activate, (action, rest) => void execute(() => act(action, rest))) : undefined;
  if (layout) nodes.splice(0, nodes.length, layout, ...nodes.slice(controlsFrom));
  else if (settingsPanels.has(panel.kind)) nodes.splice(0, nodes.length, settingsPanel(nodes, panel));
  const title = customUsage ? 'Usage' : panel.title === 'Follow-up checks' ? 'Scheduled tasks' : panel.title === 'Set up a follow-up check' ? 'Set up a scheduled task' : panel.title === 'Following' ? 'Ongoing responsibilities' : panel.title;
  return { nodes, title, act };
}
