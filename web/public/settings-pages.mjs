// Permissions and Browser drawn as grouped settings lists. The backend sends
// each page as rows (by label) and text blocks; these layouts only regroup
// them. Every row the backend sends stays reachable: a row a layout does not
// place is drawn under its own group at the end.
import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { brandIcon } from './brands.mjs';
import { taskNoid } from './task-identity.mjs';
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
const linkRow = (row, run, title, glyph) => row && settingsRow({ glyph, title, tone: 'link', run: () => run(row), label: row.label });
const dangerRow = (row, run, title = row?.label, glyph) => row && settingsRow({ glyph, title, tone: 'danger', run: () => run(row), label: row.label });

// Permissions: folders Noids may use, full access, schedule changes, what was
// always allowed in a review, MCP servers, and the other permission pages.
export function permissionsPage(panel, run) {
  const { take, one, lines, rest } = rowsOf(panel);
  const root = page(panel, [tool(one('Refresh'), run)]);
  const checkOn = one('Turn the second check on'), checkOff = one('Turn the second check off');
  const check = lines('Second check');
  if (checkOn || checkOff) settingsSection(root, 'Second check', [
    settingsRow({ glyph: 'eye', title: 'Check routine steps for me', detail: 'Asks you less, and says why when it does',
      trail: rowSwitch('Check routine steps for me', !!checkOff, () => run(checkOff || checkOn)) }),
    ...check.slice(1, 6).map(line => settingsRow({ glyph: 'check', title: line.split(' · ')[0], detail: line.split(' · ').slice(1).join(' · ') || 'Allowed' })),
  ], check[0]);

  const filesystem = lines('Filesystem');
  const folders = take(row => row.label.startsWith('Revoke ') && row.label !== 'Revoke all filesystem access');
  settingsSection(root, 'Allowed folders', [
    ...folders.map(row => settingsRow({ glyph: 'folder', title: row.label.slice('Revoke '.length), detail: row.detail,
      trail: rowAction('Revoke', row.label, () => run(row), 'danger'), label: row.label })),
    linkRow(one('Add folder permission'), run, 'Add folder', 'folder-plus'),
    linkRow(one('Allow a scheduled task to read a folder'), run, 'Let a scheduled task read a folder', 'calendar-days'),
  ], note(filesystem[1], filesystem.slice(2)));

  const on = one('Turn full filesystem access off'), off = one('Enable full filesystem access');
  settingsSection(root, 'All files', [
    settingsRow({ glyph: 'hard-drive', title: 'Full filesystem access', detail: filesystem[0],
      trail: on ? rowAction('Turn off', on.label, () => run(on), 'danger') : off ? rowAction('Turn on', off.label, () => run(off)) : undefined }),
    dangerRow(one('Revoke all filesystem access'), run, 'Revoke all filesystem access', 'rotate-ccw'),
  ], 'Without full access, Noids asks before using a folder that is not listed above.');

  const always = one('Always allow scheduling'), ask = one('Ask before schedule changes');
  const schedule = lines('Scheduled tasks');
  if (always || ask) settingsSection(root, 'Scheduled tasks', [
    settingsRow({ glyph: 'calendar-days', title: 'Schedule changes', detail: 'Create, edit, pause, resume and cancel saved tasks',
      trail: rowSelect('Schedule changes', [['ask', 'Ask'], ['always', 'Always allow']], ask ? 'always' : 'ask',
        value => run(value === 'always' ? always : ask)) }),
  ], note(schedule[1] && schedule[1].split('. ')[0] + '.', schedule.slice(1)));

  const allowed = take(row => row.label.startsWith('Ask again: '));
  const allowedLines = lines('Allowed');
  settingsSection(root, 'Always allowed', [
    ...allowed.map(row => settingsRow({ glyph: 'check', title: row.label.slice('Ask again: '.length),
      trail: rowAction('Ask again', row.label, () => run(row)), label: row.label })),
    allowed.length ? null : settingsRow({ glyph: 'check', title: 'Nothing yet', detail: 'Choose Always allow in a review to add one here.' }),
    dangerRow(one('Ask again for everything in Allowed'), run, 'Ask again for everything', 'rotate-ccw'),
  ], allowedLines[0]);

  const refused = take(row => row.label.startsWith('Ask again instead of refusing: '));
  if (refused.length) settingsSection(root, 'Never allowed', refused.map(row =>
    settingsRow({ glyph: 'x', title: row.label.slice('Ask again instead of refusing: '.length), trail: rowAction('Ask again', row.label, () => run(row)), label: row.label })), lines('Never allowed')[0]);

  const servers = take(row => row.label.startsWith('Ask before calls to '));
  const mcp = lines('MCP servers');
  settingsSection(root, 'MCP servers', [
    ...servers.map(row => {
      const name = row.label.slice('Ask before calls to '.length);
      return settingsRow({ glyph: 'code', title: name, detail: mcp.find(line => line.startsWith(name + ' · '))?.slice(name.length + 3),
        trail: rowAction('Ask again', row.label, () => run(row)), label: row.label });
    }),
    servers.length ? null : settingsRow({ glyph: 'code', title: 'Every MCP call asks', detail: 'No server is always allowed.' }),
  ], mcp[0]);

  const glyphs = { 'Computer permissions': ['monitor', 'Computer'], 'Browser permissions': ['globe', 'Browser'], 'Connected account permissions': ['link', 'Connected accounts'] };
  const other = take(row => row.group === 'Manage permissions');
  if (other.length) settingsSection(root, 'Other permissions', other.map(row =>
    settingsRow({ glyph: glyphs[row.label]?.[0] || row.icon, title: glyphs[row.label]?.[1] || row.label, detail: row.detail, run: () => run(row), label: row.label })));
  leftovers(root, rest(), run);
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
    const extension = settingsRow({ glyph: 'puzzle', title: 'Bag of Noids extension', detail: 'Share tabs from your own Chromium through its side panel.',
      run: sharing.enter, label: 'Share tabs with the browser extension' });
    sharing.status?.().then(state => {
      if (state.paired) extension.querySelector('small').replaceWith(statusDot(state.paused ? 'Connected · sharing paused' : 'Connected', state.paused ? 'paused' : 'on'));
    }, () => {});
    browsers.push(extension);
  }
  const install = one('Install browser'), open = one('Open private browser');
  if (install || open) browsers.push(settingsRow({ glyph: 'app-window', title: 'Private browser',
    detail: install ? setup[0] : 'A separate Chromium window with a temporary profile.',
    trail: rowAction(install ? 'Install' : 'Open', (install || open).label, () => run(install || open)), label: (install || open).label }));
  const known = new Set(['Resume agent access', 'Pause for private takeover', 'Use for next task', 'Add allowed site', 'Choose shared tab',
    'Turn screenshots off', 'Allow screenshots', 'Stop browser', 'Revoke browser access', 'Clear next-task browser']);
  for (const row of take(row => row.group === 'Browser window' && !known.has(row.label) && !row.label.startsWith('Remove '))) {
    browsers.push(settingsRow({ glyph: 'app-window', title: 'Private window', detail: row.detail ? row.label + ' · ' + row.detail : row.label, run: () => run(row), label: row.label }));
  }
  const pause = one('Pause for private takeover'), resume = one('Resume agent access');
  const agent = value('Agent access: ');
  if (agent) browsers.push(settingsRow({ glyph: 'app-window', title: 'This browser window',
    detail: statusDot('Agent access ' + agent.toLowerCase(), /paused/i.test(agent) ? 'paused' : 'on'),
    trail: pause ? rowAction('Pause', pause.label, () => run(pause)) : resume ? rowAction('Resume', resume.label, () => run(resume)) : undefined }));
  const stopped = [...lines('Browser unavailable'), ...lines('Browser stopped')];
  settingsSection(root, 'Browsers on this device', browsers, note([...setup.slice(1), ...stopped].join(' ')));

  if (access.length) {
    const visual = one('Turn screenshots off') || one('Allow screenshots');
    const shots = value('Model-visible screenshots: ') === 'true';
    settingsSection(root, 'Shared tabs and screenshots', [
      settingsRow({ glyph: 'camera', title: 'Screenshots to the model', detail: 'Page text stays readable while access is on.',
        trail: visual ? rowSelect('Screenshots to the model', [['allow', 'Allow'], ['off', 'Off']], shots ? 'allow' : 'off', () => run(visual)) : shots ? 'Allow' : 'Off' }),
      ...access.filter(line => line.startsWith('Selected tab: ')).map(line => {
        const [id, title, url] = line.slice('Selected tab: '.length).split(' — ');
        return settingsRow({ glyph: 'panel-top', title: title || id, detail: url || 'Shared tab' });
      }),
      linkRow(one('Choose shared tab'), run, 'Choose shared tab', 'plus'),
    ], 'Only the tabs you choose are shared.');
    const removals = take(row => row.label.startsWith('Remove '));
    settingsSection(root, 'Allowed sites', [
      ...access.filter(line => line.startsWith('Allowed site: ')).map(line => {
        const site = line.slice('Allowed site: '.length), remove = removals.find(row => row.label === 'Remove ' + site);
        return settingsRow({ glyph: 'globe', title: site, detail: 'The whole site, including what its pages load',
          trail: remove ? rowAction('Remove', remove.label, () => run(remove), 'danger') : undefined });
      }),
      linkRow(one('Add allowed site'), run, 'Add allowed site', 'plus'),
    ], access.at(-2));
  }

  const next = lines('Next task in this chat');
  const use = one('Use for next task'), clear = one('Clear next-task browser');
  const selected = next[0]?.match(/^Selected browser: (.*)$/)?.[1];
  settingsSection(root, 'Next task in this chat', [
    selected !== undefined ? settingsRow({ glyph: 'play', title: 'Selected browser', detail: next[1], trail: selected }) : null,
    linkRow(use, run, 'Use this browser for the next task', 'play'),
    dangerRow(clear, run, 'Clear next-task browser', 'x'),
  ], selected === undefined ? next.join(' ') : undefined);
  const stop = one('Stop browser') || one('Revoke browser access');
  if (stop) settingsSection(root, '', [dangerRow(stop, run, stop.label, 'square')], access.at(-1));
  leftovers(root, rest(), run);
  return root;
}

// Plugins: the list, with a switch beside each one, or one plugin's page
// with its settings and checks first and the technical parts folded away.
export function pluginsPage(panel, run) {
  const { take, one, rest } = rowsOf(panel);
  // A switch shows the saved state again if its change needs a yes first.
  const flip = (row, label = row.label) => {
    const node = rowSwitch(label, row.state === 'on', () => { node.checked = row.state === 'on'; run(row); });
    return node;
  };
  const back = one('All plugins');
  if (!back) {
    const root = page(panel, [tool(one('Refresh'), run)]);
    const switches = take(row => row.group === 'Switches');
    for (const group of ['Built in', 'Added by you']) {
      const items = take(row => row.group === group);
      if (items.length) settingsSection(root, group, items.map(row => {
        const toggle = switches.find(item => item.identity === row.identity);
        const trail = element('span', undefined, 'settings-trail');
        trail.append(rowAction('Open', 'Open ' + row.label, () => run(row)));
        if (toggle) trail.append(flip(toggle, row.label));
        return settingsRow({ glyph: 'puzzle', title: row.label, detail: row.detail, trail, label: row.label });
      }));
    }
    const broken = take(row => row.group === 'Needs attention');
    if (broken.length) settingsSection(root, 'Needs attention', broken.map(row =>
      settingsRow({ glyph: 'circle-alert', title: row.identity, detail: row.detail, trail: rowAction('Remove', row.label, () => run(row), 'danger'), label: row.label })));
    const [about, ...empty] = panel.blocks || [];
    for (const block of empty) root.append(...block.lines.map(line => element('p', line, 'hint')));
    if (about?.lines.length) root.append(note('', about.lines));
    leftovers(root, rest(), run);
    return root;
  }

  const root = page(panel, [tool(back, run)]);
  const toggle = one('Disable') || one('Enable');
  if (toggle) settingsSection(root, '', [settingsRow({ glyph: 'puzzle', title: 'Use this plugin', detail: toggle.state === 'on' ? 'On in chats and scheduled tasks.' : 'Off everywhere. Its files stay.',
    trail: flip(toggle, 'Use ' + panel.title), label: toggle.label })]);

  const settings = new Map();
  for (const row of take(row => row.group === 'Settings')) settings.set(row.identity, [...(settings.get(row.identity) || []), row]);
  if (settings.size) settingsSection(root, 'Settings', [...settings.values()].map(rows => {
    const [row] = rows, state = row.state || '';
    if (state === 'on' || state === 'off') return settingsRow({ glyph: 'settings', title: row.label, detail: row.detail, trail: flip(row), label: row.label });
    if (state.startsWith('value:')) return settingsRow({ glyph: 'settings', title: row.label, detail: row.detail, trail: state.slice(6) || 'Not set', run: () => run(row), label: row.label });
    // One row per choice, titled "<setting>: <choice>".
    const chosen = rows.find(item => item.state === 'chosen') || row;
    const [title] = row.label.split(': ', 1);
    return settingsRow({ glyph: 'settings', title, detail: row.detail, label: title,
      trail: rowSelect(title, rows.map(item => [String(item.index), item.label.slice(title.length + 2)]), String(chosen.index),
        value => run(rows.find(item => String(item.index) === value))) });
  }));
  const checks = take(row => row.group === 'Checks');
  if (checks.length) settingsSection(root, 'Checks', checks.map(row => {
    const title = row.label.replace(/^Switch (on|off) /, '');
    return settingsRow({ glyph: 'calendar-days', title, detail: row.detail, trail: flip(row, title), label: row.label });
  }), 'A check runs the plugin’s own code by itself while Bag of Noids is open.');

  // What a built-in feature tells the noid. Every change can be undone.
  const words = take(row => row.group === 'Words'), undo = one('Undo last change'), reset = one('Back to original');
  if (words.length) settingsSection(root, 'What it tells your noid', words.map(row => {
    const node = settingsRow({ glyph: 'pencil', title: row.label + (row.state === 'changed' ? ' · changed' : ''), detail: row.detail, run: () => run(row), label: row.label });
    node.classList.add('settings-words'); return node;
  }), 'Changes count from your next message. You can also ask for them in chat.');
  const changes = [undo && settingsRow({ glyph: 'rotate-ccw', title: undo.label, detail: undo.detail, trail: rowAction('Undo', undo.label, () => run(undo)), label: undo.label }),
    reset && settingsRow({ glyph: 'history', title: reset.label, detail: reset.detail, trail: rowAction('Restore', reset.label, () => run(reset)), label: reset.label })].filter(Boolean);
  if (changes.length) settingsSection(root, '', changes);

  const remove = one('Remove plugin');
  leftovers(root, rest(), run);
  for (const block of panel.blocks || []) {
    const fold = element('details', undefined, 'settings-more settings-fold');
    fold.append(element('summary', block.title || 'About'), ...(block.lines || []).map(line => element('small', line, 'hint')));
    root.append(fold);
  }
  if (remove) settingsSection(root, '', [dangerRow(remove, run, 'Remove plugin', 'trash-2')]);
  return root;
}

// Noids: everyone in the bag, or one noid's page with its words and its drawing.
export function noidsPage(panel, run) {
  const { take, one, lines, rest } = rowsOf(panel);
  const back = one('All noids');
  const root = page(panel, [tool(back || one('Refresh'), run)]);
  if (!back) {
    const mine = take(row => row.group === 'Your noids'), ideas = take(row => row.group === 'Ideas');
    settingsSection(root, 'Your noids', [
      ...mine.map(row => settingsRow({ mark: taskNoid(row.identity, { look: row.look }), title: row.label, detail: row.detail, run: () => run(row), label: row.label })),
      linkRow(one('Make a noid'), run, 'Make a noid', 'plus'),
    ], 'You can also ask in chat, such as “make me a noid that keeps an eye on my deadlines”.');
    if (ideas.length) settingsSection(root, 'Ideas', ideas.map(row => settingsRow({ mark: taskNoid(row.identity, { look: row.look }),
      title: row.label.slice('Add '.length), detail: row.detail, trail: rowAction('Add', row.label, () => run(row)), label: row.label })));
    root.append(note('', lines('About')));
    leftovers(root, rest(), run);
    return root;
  }
  const stage = element('div', undefined, 'noid-stage');
  stage.append(taskNoid(back.identity, { look: back.look, state: 'running' }));
  root.append(stage);
  settingsSection(root, 'About', take(row => row.group === 'About').map(row => settingsRow({ title: row.label, detail: row.detail, run: () => run(row), label: row.label })));
  const line = one('Draw it again');
  if (line) settingsSection(root, 'Its look', [settingsRow({ title: line.detail ? line.detail[0].toUpperCase() + line.detail.slice(1) : 'A shape of its own',
    trail: rowAction('Draw again', 'Draw it again', () => run(line)) })], 'Every noid is one bold shape with two eyes, drawn from what it is for. That part stays the same.');
  const remove = one('Remove noid');
  leftovers(root, rest(), run);
  if (remove) settingsSection(root, '', [dangerRow(remove, run, 'Remove noid', 'trash-2')]);
  return root;
}

// Two rows about one person or question become one row with both answers.
function pairedRows(root, take, run, group, yes, no, glyph) {
  const items = take(row => row.group === group);
  const main = items.filter(row => !row.label.startsWith(no[0]));
  if (main.length) settingsSection(root, group, main.map(row => {
    const other = items.find(item => item !== row && item.identity === row.identity);
    const trail = element('span', undefined, 'settings-trail');
    trail.append(rowAction(yes[1], row.label, () => run(row)));
    if (other) trail.append(rowAction(no[1], other.label, () => run(other), 'danger'));
    return settingsRow({ glyph, title: row.label.slice(yes[0].length), detail: row.detail, trail, label: row.label });
  }));
}

// Friends’ bags: everyone, or one friend's page with what they may find out.
export function basketPage(panel, run) {
  const { take, one, lines, rest } = rowsOf(panel);
  const back = one('Everyone');
  const root = page(panel, [tool(back || one('Refresh'), run)]);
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
    settingsSection(root, '', [linkRow(one('Add plugin'), run, 'Add plugin', 'plus'), dangerRow(no, run, 'No thanks')]);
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
    if (gifts.length) settingsSection(root, 'Send a plugin', gifts.map(row => settingsRow({ glyph: 'puzzle', title: row.label.slice('Send '.length), detail: row.detail, trail: rowAction('Send', row.label, () => run(row)), label: row.label })));
    const asked = (panel.blocks || []).map(block => {
      const answer = element('span', undefined, 'basket-answer');
      answer.append(...block.lines.map(line => element('small', line)));
      return settingsRow({ glyph: 'message-circle', title: block.title, detail: answer });
    });
    settingsSection(root, 'What you asked', [...asked, linkRow(one('Ask a question'), run, 'Ask a question', 'plus')], 'You can also ask in chat, such as “ask when they’re free on Saturday”.');
    const remove = one('Remove from basket');
    leftovers(root, rest(), run);
    if (remove) settingsSection(root, '', [dangerRow(remove, run, 'Remove from basket', 'trash-2')]);
    return root;
  }

  const [invite] = lines('Your invite');
  if (invite) {
    const copy = rowAction('Copy', 'Copy the invite', () => navigator.clipboard.writeText(invite).then(() => { copy.textContent = 'Copied'; }, () => { copy.textContent = 'Select it to copy'; }));
    settingsSection(root, 'Your invite', [settingsRow({ glyph: 'link', title: 'Send this to one person', detail: element('small', invite, 'basket-invite'), trail: copy })],
      'It works once, for a day. You say yes after they use it.');
  }
  const pairs = (group, yes, no) => pairedRows(root, take, run, group, yes, no, 'message-circle');
  pairedRows(root, take, run, 'Sent to you', ['Look at ', 'Look'], ['Decline ', 'No'], 'puzzle');
  pairs('Waiting for your answer', ['Answer ', 'Answer'], ['Decline ', 'Decline']);
  pairs('Wants to join', ['Say yes to ', 'Say yes'], ['Say no to ', 'No']);
  pairs('Waiting for their yes', ['Cancel ', 'Cancel'], ['\0', '']);
  const friends = take(row => row.group === 'In your basket');
  settingsSection(root, 'In your basket', [
    ...friends.map(row => settingsRow({ glyph: 'message-circle', title: row.label, detail: row.detail, run: () => run(row), label: row.label })),
    linkRow(one('Invite someone'), run, 'Invite someone', 'plus'),
    linkRow(one('Use an invite'), run, 'Use an invite', 'link'),
  ], note(undefined, lines('About')));
  leftovers(root, rest(), run);
  return root;
}

// Your laptops: all of them, or one laptop's page with what its tasks may do.
export function laptopsPage(panel, run) {
  const { take, one, lines, rest } = rowsOf(panel);
  const back = one('All laptops');
  const root = page(panel, [tool(back || one('Refresh'), run)]);
  if (back) {
    const choices = take(row => row.group === 'Tasks');
    const chosen = choices.find(row => row.state === 'chosen') || choices[0];
    const label = row => row.label.slice(row.label.lastIndexOf(': ') + 2);
    if (chosen) settingsSection(root, 'Tasks it sends here', [settingsRow({ title: 'When it sends a task', detail: chosen.detail, label: 'When it sends a task',
      trail: rowSelect('When it sends a task', choices.map(row => [String(row.index), label(row)]), String(chosen.index),
        value => run(choices.find(row => String(row.index) === value))) })]);
    const folders = lines('Folders it shares');
    if (folders.length) settingsSection(root, 'Folders it shares', folders.map(name => settingsRow({ glyph: 'folder', title: name })), 'Tasks you send there can read these.');
    const remove = one('Remove laptop');
    leftovers(root, rest(), run);
    if (remove) settingsSection(root, '', [dangerRow(remove, run, 'Remove laptop', 'trash-2')]);
    return root;
  }
  const [code] = lines('Pairing code');
  if (code) {
    const copy = rowAction('Copy', 'Copy the pairing code', () => navigator.clipboard.writeText(code).then(() => { copy.textContent = 'Copied'; }, () => { copy.textContent = 'Select it to copy'; }));
    settingsSection(root, 'Pairing code', [settingsRow({ glyph: 'link', title: 'Use this on your other laptop', detail: element('small', code, 'basket-invite'), trail: copy })],
      'There, open Settings → Your laptops → Use a pairing code. It works once, for ten minutes.');
  }
  const pairs = (group, yes, no, glyph = 'cpu') => pairedRows(root, take, run, group, yes, no, glyph);
  pairs('Wants to pair', ['Pair ', 'Pair'], ['Refuse ', 'Refuse']);
  pairs('Say yes on the other laptop', ['Cancel ', 'Cancel'], ['\0', '']);
  pairs('Waiting for your yes', ['Do ', 'Do it'], ['Decline ', 'Decline'], 'message-circle');
  const about = lines('About');
  settingsSection(root, 'Paired', [
    ...take(row => row.group === 'Paired').map(row => settingsRow({ glyph: 'cpu', title: row.label, detail: row.detail, run: () => run(row), label: row.label })),
    linkRow(one('Pair a laptop'), run, 'Pair a laptop', 'plus'),
    linkRow(one('Use a pairing code'), run, 'Use a pairing code', 'link'),
  ], note(undefined, about));
  settingsSection(root, 'Folders shared from this laptop', [
    ...take(row => row.group === 'Folders shared from this laptop').map(row => settingsRow({ glyph: 'folder', title: row.identity, detail: row.detail, label: row.label,
      trail: rowAction('Stop sharing', row.label, () => run(row), 'danger') })),
    linkRow(one('Share a folder'), run, 'Share a folder', 'plus'),
  ], 'Tasks from your other laptops can read these, and nothing else here.');
  const given = take(row => row.group === 'Tasks you gave away').map(row => {
    const verb = row.label.split(' ', 1)[0];
    return settingsRow({ glyph: 'message-circle', title: row.label.slice(verb.length + 1), detail: row.detail, label: row.label,
      trail: rowAction(verb, row.label, () => run(row), verb === 'Cancel' ? 'danger' : undefined) });
  });
  const ended = (panel.blocks || []).filter(block => !['About', 'Pairing code'].includes(block.title)).map(block => settingsRow({ glyph: 'message-circle', title: block.title, detail: block.lines.join(' ') }));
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
