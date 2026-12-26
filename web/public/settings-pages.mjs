// Permissions and Browser drawn as grouped settings lists. The backend sends
// each page as rows (by label) and text blocks; these layouts only regroup
// them. Every row the backend sends stays reachable: a row a layout does not
// place is drawn under its own group at the end.
import { emptyPage, worriedNoid } from './page-noids.mjs';
import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { brandIcon } from './brands.mjs';
import { taskNoid } from './task-identity.mjs';
import { lookFor } from './noid-look.mjs';
import { mountNoid, noidElement } from './noid.mjs';
import { wordsBox } from './saved-words.mjs';
import { settingsRow, settingsSection, rowAction, rowSelect, rowSwitch, statusDot } from './settings-list.mjs';

function rowsOf(panel) {
  const rows = (panel.rows || []).map((row, index) => ({ ...row, index }));
  const used = new Set();
  const take = test => rows.filter(row => !used.has(row.index) && test(row)).map(row => { used.add(row.index); return row; });
  const one = label => take(row => row.label === label)[0];
  const lines = title => panel.blocks?.find(block => block.title === title)?.lines || [];
  return { take, one, lines, rest: () => take(() => true) };
}

// Refresh and similar commands sit at the top right, then the page's lead.
function page(panel, tools) {
  const root = element('div', undefined, 'settings-view settings-panel');
  const bar = element('div', undefined, 'settings-tools');
  bar.append(...tools.filter(Boolean));
  if (bar.childElementCount) root.append(bar);
  if (panel.subtitle) root.append(element('p', panel.subtitle, 'hint'));
  if (panel.notice) root.append(element('p', panel.notice, 'hint settings-notice'));
  return root;
}
function tool(row, run, text = row?.label) {
  if (!row) return;
  const node = element('button', text, 'settings-action');
  node.type = 'button'; node.dataset.label = row.label;
  node.addEventListener('click', () => run(row));
  return node;
}
// A note under a card, with any longer explanation folded away.
function note(first, more = []) {
  if (!first && !more.length) return;
  const node = element('div', undefined, 'settings-note');
  if (first) node.append(element('span', first));
  if (more.length) {
    const fold = element('details', undefined, 'settings-more');
    fold.append(element('summary', 'How this works'), ...more.map(line => element('small', line, 'hint')));
    node.append(fold);
  }
  return node;
}
// Rows no layout placed, under their own headings.
function leftovers(root, rows, run) {
  const groups = new Map();
  for (const row of rows) {
    if (!groups.has(row.group || 'More')) groups.set(row.group || 'More', []);
    groups.get(row.group || 'More').push(settingsRow({ glyph: row.icon, title: row.label, detail: row.detail || row.state_label || row.state, run: () => run(row), label: row.label }));
  }
  for (const [title, items] of groups) settingsSection(root, title, items);
}
const linkRow = (row, run, title, noid) => row && settingsRow({ noid, title, tone: 'link', run: () => run(row), label: row.label });
const dangerRow = (row, run, title = row?.label, noid) => row && settingsRow({ noid, title, tone: 'danger', run: () => run(row), label: row.label });

// The button under a list that starts making another one in the chat.
function addButton(text, prompt, compose) {
  const foot = element('div', undefined, 'settings-foot'), node = element('button', undefined, 'settings-add');
  node.type = 'button'; node.append(icon('plus'), text); node.addEventListener('click', () => compose?.(prompt));
  foot.append(node); return foot;
}
// The noid of one thing, large. Its eyes follow the pointer and it reacts to a click.
function noidStage(id, look, name, drawing) {
  const root = element('div', undefined, 'noid-stage'), button = element('button'), svg = noidElement();
  button.type = 'button'; button.setAttribute('aria-label', 'Play with ' + name); svg.setAttribute('class', 'noid-icon');
  const noid = mountNoid(svg, { look: look?.line || look?.points ? look : lookFor(id), motion: !matchMedia('(prefers-reduced-motion: reduce)').matches });
  button.addEventListener('click', () => noid.poke(['wink', 'hop', 'startle', 'spin']));
  if (drawing) setTimeout(() => noid.setBecoming(true), 400); // a quick save never shows it
  button.append(svg); root.append(button); return root;
}
// A text saved on the page itself: one box under a heading.
function wordsSection(root, row, say, readOnly) {
  if (!row?.input) return;
  const box = wordsBox({ label: row.label, value: row.input.value, limit: row.input.limit, readOnly: row.input.read_only, rows: 6, save: text => say(row, text) });
  const card = settingsSection(root, row.label, [box]); card.classList.add('settings-box');
}

// One row with a menu, from a row per choice ("Name: choice", the current one chosen).
function choiceRow(rows, run, extra = {}) {
  if (!rows.length) return;
  const at = rows[0].label.lastIndexOf(': '), title = rows[0].label.slice(0, at), current = rows.find(row => row.state === 'chosen') || rows[0];
  const select = rowSelect(title, rows.map(row => [String(row.index), row.label.slice(at + 2)]), String(current.index), value => {
    select.value = String(current.index); // a choice that needs a yes first has not changed anything yet
    run(rows.find(row => String(row.index) === value));
  });
  const row = settingsRow({ title, trail: select, label: title, ...extra });
  if (rows.some(row => row.label.length - at > 18)) row.classList.add('settings-long');
  return row;
}

// Permissions: what Noids may do without asking.
export function permissionsPage(panel, run) {
  const { take, one, lines, rest } = rowsOf(panel);
  one('Refresh'); // the page loads fresh each time it opens
  const root = page(panel, []);
  const checkOn = one('Turn the second check on'), checkOff = one('Turn the second check off');
  if (checkOn || checkOff) settingsSection(root, 'Second check', [
    settingsRow({ noid: 'watch', title: 'Check small steps for me', detail: 'Asks you less, and says why when it does',
      trail: rowSwitch('Check small steps for me', !!checkOff, () => run(checkOff || checkOn)) }),
    ...lines('Second check').slice(1, 6).map(line => settingsRow({ noid: 'tick', title: line.split(' · ')[0], detail: line.split(' · ').slice(1).join(' · ') || 'Allowed' })),
  ]);

  const folders = take(row => row.label.startsWith('Revoke ') && row.label !== 'Revoke all filesystem access');
  settingsSection(root, 'Allowed folders', [
    ...folders.map(row => settingsRow({ noid: 'folder', title: row.label.slice('Revoke '.length), detail: row.detail,
      trail: rowAction('Remove', row.label, () => run(row), 'danger'), label: row.label })),
    linkRow(one('Add folder permission'), run, 'Add folder', 'add'),
    linkRow(one('Allow a scheduled task to read a folder'), run, 'Let a scheduled run read a folder', 'scheduled'),
  ]);

  const on = one('Turn full filesystem access off'), off = one('Enable full filesystem access'), all = one('Revoke all filesystem access');
  settingsSection(root, 'All files', [
    settingsRow({ noid: 'drive', title: 'Use any file or folder', detail: on ? 'On. Your noid doesn’t ask first.' : 'Off. Your noid asks before using a folder that isn’t listed above.',
      trail: on ? rowAction('Turn off', on.label, () => run(on), 'danger') : off ? rowAction('Turn on', off.label, () => run(off)) : undefined }),
    on || folders.length ? dangerRow(all, run, 'Remove all file access', 'never') : null,
  ]);

  const always = one('Always allow scheduling'), ask = one('Ask before schedule changes');
  if (always || ask) settingsSection(root, 'Scheduled runs', [
    settingsRow({ noid: 'scheduled', title: 'Change scheduled runs', detail: 'Create, edit, pause and cancel them',
      trail: rowSelect('Change scheduled runs', [['ask', 'Ask'], ['always', 'Always allow']], ask ? 'always' : 'ask',
        value => run(value === 'always' ? always : ask)) }),
  ]);

  const allowed = take(row => row.label.startsWith('Ask again: '));
  settingsSection(root, 'Always allowed', allowed.length ? [
    ...allowed.map(row => settingsRow({ noid: 'tick', title: row.label.slice('Ask again: '.length),
      trail: rowAction('Ask again', row.label, () => run(row)), label: row.label })),
    dangerRow(one('Ask again for everything in Allowed'), run, 'Ask again for everything', 'watch'),
  ] : [element('p', 'Nothing yet', 'settings-line')]);

  const refused = take(row => row.label.startsWith('Ask again instead of refusing: '));
  if (refused.length) settingsSection(root, 'Never allowed', refused.map(row =>
    settingsRow({ noid: 'never', title: row.label.slice('Ask again instead of refusing: '.length), trail: rowAction('Ask again', row.label, () => run(row)), label: row.label })));

  const servers = take(row => row.label.startsWith('Ask before calls to ')), mcp = lines('MCP servers');
  settingsSection(root, 'MCP servers', servers.length ? servers.map(row => {
    const name = row.label.slice('Ask before calls to '.length);
    return settingsRow({ noid: 'server', title: name, detail: mcp.find(line => line.startsWith(name + ' · '))?.slice(name.length + 3),
      trail: rowAction('Ask again', row.label, () => run(row)), label: row.label });
  }) : [settingsRow({ noid: 'server', title: 'Always asks', detail: 'No server is always allowed.' })]);

  const computer = choiceRow(take(row => row.group === 'Computer'), run, { noid: 'computer', detail: 'Your noid can click and type in an app you share. It asks for each task.' });
  if (computer) settingsSection(root, 'Computer', [computer]);
  for (const [label, heading, noid, title, detail] of [
    ['Browser permissions', 'Browser', 'browser', 'Browse websites', 'Your noid can read and use websites in its own browser, or in tabs you share.'],
    ['Connected account permissions', 'Connected accounts', 'accounts', 'Mail, calendar and other accounts', 'See which accounts your noid can use, and disconnect any of them.']]) {
    const row = one(label);
    if (row) settingsSection(root, heading, [settingsRow({ noid, title, detail, run: () => run(row), label })]);
  }
  leftovers(root, rest(), run);
  return root;
}

// Data & backups: a copy to keep, how long things stay, and what they take up.
export function dataPage(panel, run, copies) {
  const { take, one, rest } = rowsOf(panel), root = page(panel, []);
  const noids = { 'Back up now': 'backup', 'Restore a backup': 'restore', history: 'chats', knowledge: 'memory', snapshots: 'folder' };
  const open = row => settingsRow({ noid: noids[row.label] || 'data', title: row.label, detail: row.detail, run: () => run(row), label: row.label });
  settingsSection(root, 'Backups', take(row => row.group === 'Backups').map(open));
  const restored = take(row => row.group === 'Restored copies');
  if (copies && restored.length) settingsSection(root, 'Restored copies', restored.map(row => settingsRow({ noid: 'folder', title: row.label, detail: row.detail, run: () => copies.open(row.identity), label: row.label })));
  for (const group of ['Missing folders', 'This restored copy']) { const rows = take(row => row.group === group); if (rows.length) settingsSection(root, group, rows.map(open)); }
  const keep = Map.groupBy(take(row => row.group === 'Keep'), row => row.identity);
  settingsSection(root, 'Keep', [...keep].map(([id, rows]) => choiceRow(rows, run, { noid: noids[id] })));
  settingsSection(root, 'On this computer', [settingsRow({ noid: 'drive', title: 'Storage used', trail: panel.summary?.find(field => field.label === 'Storage used')?.value }),
    dangerRow(one('Delete chats and memory'), run, 'Delete chats and memory', 'delete')]);
  leftovers(root, rest(), run);
  return root;
}
// Keeping things for less time deletes the older ones, so it says how much first.
export function keepReviewPage(panel, run) {
  const { rest } = rowsOf(panel), root = element('section', undefined, 'reset-view');
  root.append(...(panel.blocks || []).flatMap(block => block.lines).map(line => element('p', line)));
  for (const row of rest()) { const button = element('button', row.label, 'reset-button'); button.type = 'button'; button.addEventListener('click', () => { button.disabled = true; run(row); }); root.append(button); }
  return root;
}
export function deleteChatsPage(panel, run) {
  const { one, lines } = rowsOf(panel), root = element('section', undefined, 'reset-view'), go = one('Delete chats and memory');
  if (panel.notice) root.append(element('p', panel.notice, 'hint'));
  if (!go) { root.append(element('p', 'There are no chats or memories to delete.')); return root; }
  const list = element('ul', undefined, 'reset-list'); list.append(...lines('Goes').map(line => element('li', line)));
  const button = element('button', go.label, 'reset-button'); button.type = 'button'; button.addEventListener('click', () => { button.disabled = true; run(go); });
  root.append(worriedNoid('delete'), element('p', 'This permanently deletes every chat and everything Bag of Noids has remembered from them. It can’t be undone.'), list,
    element('p', 'Your scheduled runs, connections, settings and saved passwords stay. Your own files and any backups are not touched.', 'hint'), button);
  return root;
}

// Browser: the extension and the private browser on this computer, then what
// the open window may do, and the next task's browser.
export function browserPage(panel, run, sharing) {
  const { take, one, lines, rest } = rowsOf(panel);
  const root = page(panel, [tool(one('All browsers'), run), tool(one('Refresh'), run)]);
  const access = lines('Current access');
  const value = prefix => access.find(line => line.startsWith(prefix))?.slice(prefix.length);
  const setup = lines('Setup');
  const browsers = [];
  if (sharing) {
    const extension = settingsRow({ noid: 'plugins', title: 'Bag of Noids extension', detail: 'Share tabs from the browser you already use.',
      run: sharing.enter, label: 'Share tabs with the browser extension' });
    sharing.status?.().then(state => {
      if (state.paired) extension.querySelector('small').replaceWith(statusDot(state.paused ? 'Connected · sharing paused' : 'Connected', state.paused ? 'paused' : 'on'));
    }, () => {});
    browsers.push(extension);
  }
  const install = one('Install browser'), open = one('Open private browser');
  if (install || open) browsers.push(settingsRow({ noid: 'window', title: 'Private browser',
    detail: install ? 'A separate browser for your noid. Install it once.' : 'A separate window that forgets everything when it closes.',
    trail: rowAction(install ? 'Install' : 'Open', (install || open).label, () => run(install || open)), label: (install || open).label }));
  const known = new Set(['Resume agent access', 'Pause for private takeover', 'Use for next task', 'Add allowed site', 'Choose shared tab',
    'Turn screenshots off', 'Allow screenshots', 'Stop browser', 'Revoke browser access', 'Clear next-task browser']);
  for (const row of take(row => row.group === 'Browser window' && !known.has(row.label) && !row.label.startsWith('Remove '))) {
    browsers.push(settingsRow({ noid: 'window', title: 'Private window', detail: row.detail ? row.label + ' · ' + row.detail : row.label, run: () => run(row), label: row.label }));
  }
  const pause = one('Pause for private takeover'), resume = one('Resume agent access');
  const agent = value('Agent access: ');
  if (agent) browsers.push(settingsRow({ noid: 'window', title: 'This browser window',
    detail: statusDot('Agent access ' + agent.toLowerCase(), /paused/i.test(agent) ? 'paused' : 'on'),
    trail: pause ? rowAction('Pause', pause.label, () => run(pause)) : resume ? rowAction('Resume', resume.label, () => run(resume)) : undefined }));
  const stopped = [...lines('Browser unavailable'), ...lines('Browser stopped')];
  settingsSection(root, 'Browsers on this device', browsers, note([...setup.slice(1), ...stopped].join(' ')));

  if (access.length) {
    const visual = one('Turn screenshots off') || one('Allow screenshots');
    const shots = value('Model-visible screenshots: ') === 'true';
    settingsSection(root, 'Shared tabs and screenshots', [
      settingsRow({ noid: 'camera', title: 'Screenshots to the model', detail: 'Page text stays readable while access is on.',
        trail: visual ? rowSelect('Screenshots to the model', [['allow', 'Allow'], ['off', 'Off']], shots ? 'allow' : 'off', () => run(visual)) : shots ? 'Allow' : 'Off' }),
      ...access.filter(line => line.startsWith('Selected tab: ')).map(line => {
        const [id, title, url] = line.slice('Selected tab: '.length).split(' — ');
        return settingsRow({ noid: 'window', title: title || id, detail: url || 'Shared tab' });
      }),
      linkRow(one('Choose shared tab'), run, 'Choose shared tab', 'add'),
    ], 'Only the tabs you choose are shared.');
    const removals = take(row => row.label.startsWith('Remove '));
    settingsSection(root, 'Allowed sites', [
      ...access.filter(line => line.startsWith('Allowed site: ')).map(line => {
        const site = line.slice('Allowed site: '.length), remove = removals.find(row => row.label === 'Remove ' + site);
        return settingsRow({ noid: 'browser', title: site, detail: 'The whole site, including what its pages load',
          trail: remove ? rowAction('Remove', remove.label, () => run(remove), 'danger') : undefined });
      }),
      linkRow(one('Add allowed site'), run, 'Add allowed site', 'add'),
    ], access.at(-2));
  }

  const next = lines('Next task in this chat');
  const use = one('Use for next task'), clear = one('Clear next-task browser');
  const selected = next[0]?.match(/^Selected browser: (.*)$/)?.[1];
  if (use || selected !== 'None') settingsSection(root, 'For the next task', [
    selected !== undefined ? settingsRow({ noid: 'next', title: 'Browser', detail: 'For one task only.', trail: selected }) : null,
    linkRow(use, run, 'Use this browser for the next task', 'next'),
    selected === 'None' ? null : dangerRow(clear, run, 'Clear next-task browser', 'never'),
  ], selected === undefined ? next.join(' ') : undefined);
  const stop = one('Stop browser') || one('Revoke browser access');
  if (stop) settingsSection(root, '', [dangerRow(stop, run, stop.label, 'stop')], access.at(-1));
  leftovers(root, rest(), run);
  return root;
}

// A switch that shows the saved state again if its change needs a yes first.
const flip = (row, run, label = row.label) => {
  const node = rowSwitch(label, row.state === 'on', () => { node.checked = row.state === 'on'; run(row); });
  return node;
};
// One thing that can be opened or switched off.
function switchedRow(row, toggle, run, mark) {
  const trail = element('span', undefined, 'settings-trail');
  trail.append(rowAction('Open', 'Open ' + row.label, () => run(row)));
  if (toggle) trail.append(flip(toggle, run, row.label));
  return settingsRow({ mark, title: row.label, detail: row.detail, trail, label: row.label });
}

// Skills: the list, or one skill's page with its steps.
export function skillsPage(panel, run, { say, compose } = {}) {
  const { take, one, lines, rest } = rowsOf(panel);
  if (!one('All skills')) {
    one('Refresh'); // the page loads fresh each time it opens
    const root = page(panel, []);
    const switches = take(row => row.group === 'Switches'), skills = take(row => row.group === 'Skills');
    if (skills.length) settingsSection(root, '', skills.map(row => switchedRow(row, switches.find(item => item.identity === row.identity), run)));
    else root.append(emptyPage('skills', 'No skills yet'));
    leftovers(root, rest(), run);
    root.append(addButton('Add skill', 'Create a skill that ', compose));
    return root;
  }
  const root = page(panel, []);
  const toggle = one('Disable') || one('Enable');
  if (toggle) settingsSection(root, '', [settingsRow({ title: 'Use this skill', detail: toggle.detail, trail: flip(toggle, run, 'Use ' + panel.title), label: toggle.label })]);
  wordsSection(root, one('What it does'), say);
  for (const title of ['Needs attention', 'What it asks for', 'Scheduled runs', 'Paused scheduled runs']) {
    const found = lines(title);
    if (found.length) settingsSection(root, title, [], undefined).append(...found.map(line => element('p', line, 'settings-line')));
  }
  const remove = one('Remove skill');
  leftovers(root, rest(), run);
  if (remove) root.append(removeButton(remove, run));
  return root;
}
function removeButton(row, run) {
  const foot = element('div', undefined, 'settings-foot'), node = element('button', undefined, 'settings-add settings-remove');
  node.type = 'button'; node.dataset.label = row.label; node.append(icon('trash-2'), row.label); node.addEventListener('click', () => run(row));
  foot.append(node); return foot;
}

// Plugins: the list, each with its own noid and a switch, or one plugin's page.
export function pluginsPage(panel, run, { say, compose } = {}) {
  const { take, one, rest } = rowsOf(panel);
  const back = one('All plugins');
  if (!back) {
    one('Refresh'); // the page loads fresh each time it opens
    const root = page(panel, []);
    const switches = take(row => row.group === 'Switches');
    for (const group of ['Added by you', 'Built in']) {
      const items = take(row => row.group === group);
      if (!items.length) continue;
      settingsSection(root, group, items.map(row => switchedRow(row, switches.find(item => item.identity === row.identity), run, taskNoid(row.identity, { look: row.look }))));
      root.lastElementChild.previousElementSibling.classList.add('settings-heading');
    }
    const broken = take(row => row.group === 'Needs attention');
    if (broken.length) settingsSection(root, 'Needs attention', broken.map(row =>
      settingsRow({ noid: 'never', title: row.identity, detail: row.detail, trail: rowAction('Remove', row.label, () => run(row), 'danger'), label: row.label })));
    leftovers(root, rest(), run);
    root.append(addButton('Add plugin', 'Make yourself a plugin that ', compose));
    return root;
  }

  const root = page(panel, []);
  root.append(noidStage(back.identity, back.look, panel.title));
  const toggle = one('Disable') || one('Enable');
  if (toggle) settingsSection(root, '', [settingsRow({ title: 'Use this plugin', detail: toggle.state === 'on' ? 'On in chats and scheduled runs.' : 'Off everywhere. Its files stay.',
    trail: flip(toggle, run, 'Use ' + panel.title), label: toggle.label })]);

  const settings = new Map();
  for (const row of take(row => row.group === 'Settings')) settings.set(row.identity, [...(settings.get(row.identity) || []), row]);
  if (settings.size) settingsSection(root, 'Settings', [...settings.values()].map(rows => {
    const [row] = rows, state = row.state || '';
    if (state === 'on' || state === 'off') return settingsRow({ noid: 'setting', title: row.label, detail: row.detail, trail: flip(row, run), label: row.label });
    if (state.startsWith('value:')) return settingsRow({ noid: 'setting', title: row.label, detail: row.detail, trail: state.slice(6) || 'Not set', run: () => run(row), label: row.label });
    // One row per choice, titled "<setting>: <choice>".
    const chosen = rows.find(item => item.state === 'chosen') || row;
    const [title] = row.label.split(': ', 1);
    return settingsRow({ noid: 'setting', title, detail: row.detail, label: title,
      trail: rowSelect(title, rows.map(item => [String(item.index), item.label.slice(title.length + 2)]), String(chosen.index),
        value => run(rows.find(item => String(item.index) === value))) });
  }));
  const checks = take(row => row.group === 'Checks');
  if (checks.length) settingsSection(root, 'Checks', checks.map(row => {
    const title = row.label.replace(/^Switch (on|off) /, '');
    return settingsRow({ noid: 'scheduled', title, detail: row.detail, trail: flip(row, run, title), label: row.label });
  }), 'A check runs the plugin’s own code by itself while Bag of Noids is open.');

  // What a built-in feature tells the noid. Every change can be undone.
  wordsSection(root, one('What it tells your noid'), say);
  const undo = one('Undo last change'), reset = one('Back to original');
  const changes = [undo && settingsRow({ noid: 'restore', title: undo.label, detail: undo.detail, trail: rowAction('Undo', undo.label, () => run(undo)), label: undo.label }),
    reset && settingsRow({ noid: 'reset', title: reset.label, detail: reset.detail, trail: rowAction('Restore', reset.label, () => run(reset)), label: reset.label })].filter(Boolean);
  if (changes.length) settingsSection(root, '', changes);

  const remove = one('Remove plugin');
  leftovers(root, rest(), run);
  // The technical parts stay behind two buttons; anything that went wrong shows.
  const foot = element('div', undefined, 'settings-foot'), info = element('div', undefined, 'settings-info'), blocks = panel.blocks || [], picks = [];
  info.setAttribute('aria-live', 'polite');
  for (const [label, glyph, titles] of [['Tools', 'wrench', ['Tools', 'In the app', 'Access', 'Instructions']], ['Version', 'history', ['Version']]]) {
    const shown = blocks.filter(block => titles.includes(block.title));
    if (!shown.length) continue;
    const node = element('button', undefined, 'settings-add settings-info-button'); node.type = 'button'; node.title = label;
    node.setAttribute('aria-label', label); node.setAttribute('aria-expanded', 'false'); node.append(icon(glyph)); picks.push(node);
    node.addEventListener('click', () => {
      const open = node.getAttribute('aria-expanded') !== 'true';
      for (const pick of picks) pick.setAttribute('aria-expanded', String(open && pick === node));
      info.replaceChildren(...(open ? shown.flatMap(block => [...(shown.length > 1 ? [element('strong', block.title)] : []), ...(block.lines || []).map(line => element('small', line))]) : []));
    });
  }
  for (const block of blocks.filter(block => block.title === 'Recent failures')) {
    const fold = element('details', undefined, 'settings-more settings-fold');
    fold.append(element('summary', block.title), ...(block.lines || []).map(line => element('small', line, 'hint')));
    root.append(fold);
  }
  foot.append(info, ...picks);
  if (remove) { const button = removeButton(remove, run).firstElementChild; foot.append(button); }
  root.append(foot);
  return root;
}

// Noids: everyone in the bag, or one noid's page with its words and its look.
export function noidsPage(panel, run, { say, compose } = {}) {
  const { take, one, rest } = rowsOf(panel);
  const back = one('All noids');
  if (!back) {
    one('Refresh'); // the page loads fresh each time it opens
    const root = page(panel, []);
    const mine = take(row => row.group === 'Your noids'), ideas = take(row => row.group === 'Ideas');
    settingsSection(root, 'Your noids', mine.length ? mine.map(row => settingsRow({ mark: taskNoid(row.identity, { look: row.look }), title: row.label, detail: row.detail, run: () => run(row), label: row.label }))
      : [element('p', 'No noids yet.', 'settings-line')]);
    if (ideas.length) settingsSection(root, 'Ideas', ideas.map(row => settingsRow({ mark: taskNoid(row.identity, { look: row.look }),
      title: row.label.slice('Add '.length), detail: row.detail, trail: rowAction('Add', row.label, () => run(row)), label: row.label })));
    leftovers(root, rest(), run);
    root.append(addButton('Create a noid', 'Make me a noid that ', compose));
    return root;
  }
  const root = page(panel, []), look = one('Its look'), drawing = /^Working/.test(panel.notice || '');
  root.append(noidStage(back.identity, back.look, panel.title, drawing));
  const about = settingsSection(root, 'About', take(row => row.group === 'About').map(row => settingsRow({ title: row.label, detail: row.detail, run: () => run(row), label: row.label })));
  if (look?.input) {
    const text = element('span', undefined, 'settings-text'), row = element('div', undefined, 'view-link settings-row settings-static');
    // Other words draw it again as that; the button tries its job, or words that failed, once more.
    const box = wordsBox({ label: look.label, value: look.input.value, limit: 200, rows: 2, save: value => say(look, value) });
    text.append(element('strong', look.label), box);
    row.append(text, rowAction(drawing ? 'Drawing…' : 'Draw again', 'Draw it again', () => { if (box.value === box.dataset.saved || box.dataset.retry) say(look, box.value, true); }));
    about.append(row);
  }
  const remove = one('Remove noid');
  leftovers(root, rest(), run);
  if (remove) root.append(removeButton(remove, run));
  return root;
}

const pickBox = (...args) => { const node = rowSelect(...args); node.classList.add('settings-pick'); return node; };
// Memory & privacy settings. Each choice is one of the backend's keys.
export function memorySettingsPage(panel, key, { sync }) {
  const root = page({ notice: panel.notice }, []);
  const value = label => panel.summary?.find(field => field.label === label)?.value || '';
  const toggle = (noid, title, detail, press) => {
    const node = rowSwitch(title, value(title) === 'On', () => { node.checked = value(title) === 'On'; key(press); });
    node.disabled = !['On', 'Off'].includes(value(title));
    return settingsRow({ noid, title, detail, trail: node });
  };
  const summaries = { Automatic: 'auto', 'Review first': 'review', Off: 'off' }[value('Summarising memories')];
  // v turns review on or back to automatic; d turns it off or back on.
  const pick = next => { if (next !== summaries) key(next === 'off' || next === 'auto' && summaries === 'off' ? 'd' : 'v'); };
  settingsSection(root, 'Learning', [
    toggle('learn', 'Learn from chats', 'Saves lasting facts and preferences you state.', 'a'),
    toggle('earlier', 'Refer to earlier chats', 'Lets a new request search your other conversations.', 'h'),
    settingsRow({ noid: 'tidy', title: 'Summarising memories', detail: 'Your original memories stay as they are.', trail: pickBox('Summarising memories', [['auto', 'Automatic'], ['review', 'Review first'], ['off', 'Off']], summaries, pick) }),
  ]);
  const matching = value('Matching'), cloud = value('Chat history sent for cloud search');
  const match = pickBox('Matching', [['basic', 'Basic'], ['openai', 'OpenAI'], ['gemini', 'Gemini']], matching, next => { match.value = matching; if (next !== matching) key({ basic: 'l', openai: 'o', gemini: 'g' }[next]); });
  settingsSection(root, 'Finding things', [
    settingsRow({ noid: 'search', title: 'Matching', detail: 'Basic uploads nothing. OpenAI and Gemini work in the cloud.', trail: match }),
    settingsRow({ noid: 'cloud', title: 'Chat history sent for cloud search', detail: matching === 'basic' ? 'Off. Basic matching never sends it.' : cloud, trail: matching === 'basic' ? null : rowAction(cloud === 'On' ? 'Stop' : 'Review', cloud === 'On' ? 'Stop cloud history upload' : 'Review cloud history upload', () => key('u')) }),
  ]);
  const device = settingsRow({ noid: 'sync', title: 'Device sync', detail: 'Brings in memories from your other devices.', trail: element('span', 'Open', 'settings-action') });
  sync.firstElementChild.className = device.className; sync.firstElementChild.replaceChildren(...device.childNodes);
  settingsSection(root, 'Your devices', [sync]);
  return root;
}

// Two rows about one person or question become one row with both answers.
function pairedRows(root, take, run, group, yes, no, noid) {
  const items = take(row => row.group === group);
  const main = items.filter(row => !row.label.startsWith(no[0]));
  if (main.length) settingsSection(root, group, main.map(row => {
    const other = items.find(item => item !== row && item.identity === row.identity);
    const trail = element('span', undefined, 'settings-trail');
    trail.append(rowAction(yes[1], row.label, () => run(row)));
    if (other) trail.append(rowAction(no[1], other.label, () => run(other), 'danger'));
    return settingsRow({ noid, title: row.label.slice(yes[0].length), detail: row.detail, trail, label: row.label });
  }));
}

// Friends’ bags: everyone, or one friend's page with what they may find out.
export function basketPage(panel, run) {
  const { take, one, lines, rest } = rowsOf(panel);
  const back = one('Everyone');
  const root = page(panel, [back ? undefined : tool(one('Refresh'), run)]);
  const no = back && one('No thanks');
  if (no) { // a plugin a friend sent
    const [about, ...files] = panel.blocks || [];
    if (about) settingsSection(root, '', [settingsRow({ title: 'What it does', detail: about.lines[0] }), settingsRow({ title: 'What it can reach', detail: about.lines[1]?.trim() })]);
    if (files.length) root.append(element('h3', 'Its files'));
    for (const file of files) {
      const fold = element('details', undefined, 'settings-more settings-fold');
      fold.append(element('summary', file.title), element('pre', file.lines.join('\n'), 'settings-code'));
      root.append(fold);
    }
    settingsSection(root, '', [linkRow(one('Add plugin'), run, 'Add plugin', 'add'), dangerRow(no, run, 'No thanks')]);
    return root;
  }
  if (back) {
    const rules = new Map();
    for (const row of take(row => row.group === 'Sharing')) rules.set(row.identity, [...(rules.get(row.identity) || []), row]);
    settingsSection(root, 'What they may find out', [...rules.values()].map(rows => {
      const title = rows[0].label.slice(0, rows[0].label.lastIndexOf(': '));
      const chosen = rows.find(row => row.state === 'chosen') || rows[0];
      return settingsRow({ title, detail: rows[0].detail, label: title,
        trail: rowSelect(title, rows.map(row => [String(row.index), row.label.slice(title.length + 2)]), String(chosen.index),
          value => run(rows.find(row => String(row.index) === value))) });
    }));
    const gifts = take(row => row.group === 'Send a plugin');
    if (gifts.length) settingsSection(root, 'Send a plugin', gifts.map(row => settingsRow({ noid: 'plugins', title: row.label.slice('Send '.length), detail: row.detail, trail: rowAction('Send', row.label, () => run(row)), label: row.label })));
    const asked = (panel.blocks || []).map(block => {
      const answer = element('span', undefined, 'basket-answer');
      answer.append(...block.lines.map(line => element('small', line)));
      return settingsRow({ noid: 'friends', title: block.title, detail: answer });
    });
    settingsSection(root, 'What you asked', [...asked, linkRow(one('Ask a question'), run, 'Ask a question', 'add')]);
    const remove = one('Remove from basket');
    leftovers(root, rest(), run);
    if (remove) settingsSection(root, '', [dangerRow(remove, run, 'Remove from basket', 'delete')]);
    return root;
  }

  const [invite] = lines('Your invite');
  if (invite) {
    const copy = rowAction('Copy', 'Copy the invite', () => navigator.clipboard.writeText(invite).then(() => { copy.textContent = 'Copied'; }, () => { copy.textContent = 'Select it to copy'; }));
    settingsSection(root, 'Your invite', [settingsRow({ noid: 'accounts', title: 'Send this to one person', detail: element('small', invite, 'basket-invite'), trail: copy })],
      'It works once, for a day. You say yes after they use it.');
  }
  const pairs = (group, yes, no) => pairedRows(root, take, run, group, yes, no, 'friends');
  pairedRows(root, take, run, 'Sent to you', ['Look at ', 'Look'], ['Decline ', 'No'], 'plugins');
  pairs('Waiting for your answer', ['Answer ', 'Answer'], ['Decline ', 'Decline']);
  pairs('Wants to join', ['Say yes to ', 'Say yes'], ['Say no to ', 'No']);
  pairs('Waiting for their yes', ['Cancel ', 'Cancel'], ['\0', '']);
  const friends = take(row => row.group === 'In your basket');
  settingsSection(root, 'Friends', [
    ...friends.map(row => settingsRow({ noid: 'friends', title: row.label, detail: row.detail, run: () => run(row), label: row.label })),
    linkRow(one('Invite someone'), run, 'Invite someone', 'add'),
    linkRow(one('Use an invite'), run, 'Use an invite', 'accounts'),
  ]);
  leftovers(root, rest(), run);
  return root;
}

// Your laptops: all of them, or one laptop's page with what its tasks may do.
export function laptopsPage(panel, run) {
  const { take, one, lines, rest } = rowsOf(panel);
  const back = one('All laptops');
  const root = page(panel, [back ? undefined : tool(one('Refresh'), run)]);
  if (back) {
    const choices = take(row => row.group === 'Tasks');
    const chosen = choices.find(row => row.state === 'chosen') || choices[0];
    const label = row => row.label.slice(row.label.lastIndexOf(': ') + 2);
    if (chosen) settingsSection(root, 'Tasks it sends here', [settingsRow({ title: 'When it sends a task', detail: chosen.detail, label: 'When it sends a task',
      trail: rowSelect('When it sends a task', choices.map(row => [String(row.index), label(row)]), String(chosen.index),
        value => run(choices.find(row => String(row.index) === value))) })]);
    const folders = lines('Folders it shares');
    if (folders.length) settingsSection(root, 'Folders it shares', folders.map(name => settingsRow({ noid: 'folder', title: name })));
    const remove = one('Remove laptop');
    leftovers(root, rest(), run);
    if (remove) settingsSection(root, '', [dangerRow(remove, run, 'Remove laptop', 'delete')]);
    return root;
  }
  const [code] = lines('Pairing code');
  if (code) {
    const copy = rowAction('Copy', 'Copy the pairing code', () => navigator.clipboard.writeText(code).then(() => { copy.textContent = 'Copied'; }, () => { copy.textContent = 'Select it to copy'; }));
    settingsSection(root, 'Pairing code', [settingsRow({ noid: 'accounts', title: 'Use this on your other laptop', detail: element('small', code, 'basket-invite'), trail: copy })],
      'There, open Settings → Your laptops → Use a pairing code. It works for ten minutes.');
  }
  const pairs = (group, yes, no, noid = 'laptops') => pairedRows(root, take, run, group, yes, no, noid);
  pairs('Wants to pair', ['Pair ', 'Pair'], ['Refuse ', 'Refuse']);
  pairs('Say yes on the other laptop', ['Cancel ', 'Cancel'], ['\0', '']);
  pairs('Waiting for your yes', ['Do ', 'Do it'], ['Decline ', 'Decline'], 'friends');
  settingsSection(root, 'Paired', [
    ...take(row => row.group === 'Paired').map(row => settingsRow({ noid: 'laptops', title: row.label, detail: row.detail, run: () => run(row), label: row.label })),
    linkRow(one('Pair a laptop'), run, 'Pair a laptop', 'add'),
    linkRow(one('Use a pairing code'), run, 'Use a pairing code', 'accounts'),
  ]);
  settingsSection(root, 'Folders shared from this laptop', [
    ...take(row => row.group === 'Folders shared from this laptop').map(row => settingsRow({ noid: 'folder', title: row.identity, detail: row.detail, label: row.label,
      trail: rowAction('Stop sharing', row.label, () => run(row), 'danger') })),
    linkRow(one('Share a folder'), run, 'Share a folder', 'add'),
  ]);
  const given = take(row => row.group === 'Tasks you gave away').map(row => {
    const verb = row.label.split(' ', 1)[0];
    return settingsRow({ noid: 'friends', title: row.label.slice(verb.length + 1), detail: row.detail, label: row.label,
      trail: rowAction(verb, row.label, () => run(row), verb === 'Cancel' ? 'danger' : undefined) });
  });
  const ended = (panel.blocks || []).filter(block => block.title !== 'Pairing code').map(block => settingsRow({ noid: 'friends', title: block.title, detail: block.lines.join(' ') }));
  if (given.length + ended.length) settingsSection(root, 'Tasks you gave away', [...given, ...ended]);
  leftovers(root, rest(), run);
  return root;
}

// Web search: a switch, then the services. The chosen one opens in place with
// its key, which saves as soon as it is entered, and a test search.
export function searchPage(panel, activate, act) {
  const { take, one, rest } = rowsOf(panel);
  const root = page(panel, []);
  const services = take(row => row.group === 'Search with').map(row => ({ row, ...Object.fromEntries(['test', 'saved', 'environment'].map(state => [state, take(item => item.identity === row.identity && item.state === state)[0]])) }));
  const off = one('Turn off web search'), environment = one('Use environment settings');
  const current = services.find(({ row }) => row.state === 'on' || row.state === 'failed');
  const send = (row, key = '') => act('activate', { row: row.index, fields: { [row.index]: key } });
  const list = element('div', undefined, 'settings-group'); list.setAttribute('role', 'radiogroup'); list.setAttribute('aria-label', 'Search with');
  let shown = current;
  const toggle = rowSwitch('Search the web', !!current, on => {
    if (!on && off && current) return void activate(off);
    shown = on ? services.find(item => item.saved || item.environment) || services[0] : undefined;
    if (shown?.saved || shown?.environment) send(shown.row); else draw(true);
  });
  function draw(focus) {
    list.replaceChildren(...services.flatMap(item => {
      const chosen = item === shown, hasKey = item.saved || item.environment;
      const pick = element('input'); pick.type = 'radio'; pick.name = 'search-service'; pick.checked = chosen; pick.setAttribute('aria-label', item.row.label);
      const head = element('label', undefined, 'view-link settings-row search-service');
      const text = element('span', undefined, 'settings-text'); text.append(element('strong', item.row.label));
      head.append(brandIcon(item.row.brand, 'search'), text, pick);
      pick.addEventListener('change', () => { shown = item; if (hasKey) send(item.row); else { toggle.checked = true; draw(true); } });
      const box = element('div', undefined, 'search-choice'); box.append(head);
      if (chosen) box.append(setup(item));
      return [box];
    }));
    if (focus) list.querySelector('input[type=password]')?.focus();
  }
  function setup({ row, test, saved, environment: named }) {
    const box = element('div', undefined, 'search-key');
    const label = element('label', row.label + ' key'), key = element('input'); key.type = 'password'; key.id = 'search-key'; key.autocomplete = 'off'; key.maxLength = 4096; label.htmlFor = key.id;
    key.placeholder = saved ? 'Key saved. Paste a new one to replace it' : named ? 'Using ' + named.label + ' from this laptop' : 'Paste your key';
    let sent = false;
    const save = () => { if (sent || !key.value.trim()) return; sent = true; send(row, key.value.trim()); };
    key.addEventListener('change', save);
    const run = element('button', 'Run test search', 'outline-button'); run.type = 'button'; run.disabled = !saved && !named;
    key.addEventListener('input', () => { run.disabled = !key.value.trim() && !saved && !named; });
    run.addEventListener('mousedown', event => event.preventDefault()); // keep the key field focused, so leaving it does not save before the test does
    run.addEventListener('click', () => { if (sent) return; sent = true; run.disabled = true; run.textContent = 'Searching…'; send(test, key.value.trim()); });
    const line = element('div', undefined, 'search-key-line'); line.append(key, run);
    const hint = element('p', 'Kept on this laptop. ', 'hint'), where = element('a', 'Where to find your ' + row.label + ' key'); where.href = row.input.help; where.target = '_blank'; where.rel = 'noopener noreferrer'; hint.append(where);
    if (saved) hint.append(' · ', rowAction('Remove key', saved.label, () => activate(saved), 'danger'));
    box.append(label, line);
    if (row.detail) { const status = element('p', row.detail, row.state === 'failed' ? 'issue' : 'hint'); status.setAttribute('role', 'status'); box.append(status); }
    box.append(hint);
    return box;
  }
  settingsSection(root, '', [settingsRow({ title: 'Search the web', detail: 'Finds new pages while it works. It can still open links you send when this is off.', trail: toggle })]);
  root.append(element('h3', 'Search with'), list);
  draw();
  if (environment) settingsSection(root, '', [linkRow(environment, activate, 'Use the search key set by this laptop’s launcher')]);
  leftovers(root, rest(), activate);
  return root;
}
