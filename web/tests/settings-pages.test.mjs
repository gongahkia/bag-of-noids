// Permissions, Browser and Devices drawn as grouped settings lists, from
// synthetic panels: every row stays reachable and runs its own action.
import assert from 'node:assert/strict';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { build } from 'esbuild';
import { fileURLToPath } from 'node:url';
const { window } = new JSDOM('');
globalThis.document = window.document; globalThis.window = window;
globalThis.matchMedia = () => ({ matches: true }); // reduced motion
const result = await build({
  stdin: { contents: 'export {permissionsPage, browserPage, dataPage, deleteChatsPage, pluginsPage, noidsPage, skillsPage, memorySettingsPage, laptopsPage, basketPage} from "./public/settings-pages.mjs"; export {devicesView} from "./public/views.mjs"', resolveDir: fileURLToPath(new URL('..', import.meta.url)), loader: 'js' },
  bundle: true, write: false, platform: 'browser', format: 'esm',
  plugins: [{ name: 'icons', setup(builder) {
    builder.onResolve({ filter: /^\/vendor\/render-deps\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../render-deps.mjs', import.meta.url)) }));
    builder.onResolve({ filter: /^\/vendor\/icons-entry\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../icons-entry.mjs', import.meta.url)) }));
  } }],
});
const { permissionsPage, browserPage, dataPage, deleteChatsPage, pluginsPage, noidsPage, skillsPage, memorySettingsPage, laptopsPage, basketPage, devicesView } = await import('data:text/javascript;base64,' + Buffer.from(result.outputFiles[0].contents).toString('base64'));

const headings = root => [...root.querySelectorAll('h3')].map(node => node.textContent);
const byText = (root, text) => [...root.querySelectorAll('button')].find(node => node.textContent === text || node.getAttribute('aria-label') === text);

test('Permissions groups folders, full access, schedules, allowed items and MCP servers', () => {
  const rows = ['Ask again: Send email to fixture', 'Ask before calls to fixture-mcp', 'Always allow scheduling', 'Add folder permission',
    'Enable full filesystem access', 'Revoke /fixture/notes', 'Revoke all filesystem access', 'Use apps on this Mac: Ask each time', 'Use apps on this Mac: Never', 'Browser permissions',
    'Connected account permissions', 'Refresh', 'Something new'].map((label, index) => ({ label, index, ...(label.endsWith(' permissions') ? { group: 'Manage permissions' } : label.startsWith('Use apps') ? { group: 'Computer', state: label.endsWith('Never') ? '' : 'chosen' } : {}) }));
  rows[5].detail = 'Read only';
  const panel = { kind: 'permissions', title: 'Permissions', subtitle: 'Manage access.', rows, blocks: [
    { title: 'Allowed', lines: ['Things you chose Always allow for.', 'Send email to fixture'] },
    { title: 'Scheduled runs', lines: ['Ask before each schedule change', 'Allow once approves only the exact proposed change. More.'] },
    { title: 'Filesystem', lines: ['Ask when a folder is not already allowed', 'Allow once lasts for one task.', 'More detail.'] },
    { title: 'MCP servers', lines: ['MCP calls ask.', 'fixture-mcp · /fixture/repo'] },
  ] };
  const ran = [];
  const root = permissionsPage(panel, row => ran.push(row.label));
  assert.deepEqual(headings(root), ['Allowed folders', 'All files', 'Scheduled runs', 'Always allowed', 'MCP servers', 'Computer', 'Browser', 'Connected accounts', 'More']);
  assert.match(root.textContent, /\/fixture\/notesRead only/);
  assert.match(root.textContent, /fixture-mcp\/fixture\/repo/);
  byText(root, 'Revoke /fixture/notes').click();
  byText(root, 'Add folder').click();
  byText(root, 'Enable full filesystem access').click();
  byText(root, 'Remove all file access').click();
  byText(root, 'Ask again: Send email to fixture').click();
  byText(root, 'Ask before calls to fixture-mcp').click();
  root.querySelector('[data-label="Connected account permissions"]').click();
  assert.equal(root.querySelector('[data-label="Refresh"]'), null, 'the page is fresh each time it opens');
  byText(root, 'Something new').click();
  const schedule = root.querySelector('select.settings-select');
  assert.equal(schedule.value, 'ask');
  schedule.value = 'always'; schedule.dispatchEvent(new window.Event('change'));
  const computer = root.querySelector('[aria-label="Use apps on this Mac"]');
  assert.equal(computer.selectedOptions[0].textContent, 'Ask each time');
  computer.selectedIndex = 1; computer.dispatchEvent(new window.Event('change'));
  assert.deepEqual(ran, ['Revoke /fixture/notes', 'Add folder permission', 'Enable full filesystem access', 'Revoke all filesystem access',
    'Ask again: Send email to fixture', 'Ask before calls to fixture-mcp', 'Connected account permissions', 'Something new', 'Always allow scheduling', 'Use apps on this Mac: Never']);
  assert.ok(root.querySelector('.settings-row-danger'), 'destructive rows are red');
  assert.ok(root.querySelectorAll('.settings-row').length >= 8);
});

test('Permissions switches the second check and lists what is never allowed', () => {
  const panel = { kind: 'permissions', title: 'Permissions', rows: [{ label: 'Turn the second check off' }, { label: 'Ask again instead of refusing: Control this computer' }], blocks: [
    { title: 'Second check', lines: ['A second look.', 'Run `git status` · Only reads'] }, { title: 'Never allowed', lines: ['Refused without asking you.', 'Control this computer'] }] };
  const ran = [], root = permissionsPage(panel, row => ran.push(row.label));
  assert.equal(headings(root)[0], 'Second check');
  assert.ok(headings(root).includes('Never allowed'));
  assert.match(root.textContent, /Run `git status`Only reads/);
  const toggle = root.querySelector('input[role=switch]');
  assert.equal(toggle.checked, true);
  toggle.checked = false; toggle.dispatchEvent(new window.Event('change'));
  byText(root, 'Ask again instead of refusing: Control this computer').click();
  assert.deepEqual(ran, ['Turn the second check off', 'Ask again instead of refusing: Control this computer']);
});

test('Browser lists browsers on this device, then what an open window may do', async () => {
  const labels = ['Pause for private takeover', 'Use for next task', 'Add allowed site', 'Choose shared tab', 'Turn screenshots off',
    'Remove https://fixture.invalid', 'Stop browser', 'Clear next-task browser', 'Refresh', 'All browsers'];
  const panel = { kind: 'browser', title: 'Browser', rows: labels.map(label => ({ label, group: label === 'Clear next-task browser' ? 'Next task in this chat' : 'Browser window' })), blocks: [
    { title: 'Current access', lines: ['Agent access: Enabled', 'Model-visible screenshots: true', 'Selected tab: t1 — Fixture page — https://fixture.invalid/a',
      'Allowed site: https://fixture.invalid', 'Sign in while paused.', 'Browser changes invalidate earlier grants.'] },
    { title: 'Next task in this chat', lines: ['Selected browser: Private window', 'Consumed by one task.'] },
  ] };
  const ran = [], entered = [];
  const root = browserPage(panel, row => ran.push(row.label), { enter: () => entered.push(true), status: async () => ({ paired: true }) });
  await new Promise(resolve => setTimeout(resolve));
  assert.deepEqual(headings(root), ['Browsers on this device', 'Shared tabs and screenshots', 'Allowed sites', 'For the next task']);
  assert.match(root.textContent, /Bag of Noids extensionConnected/);
  assert.match(root.textContent, /Fixture pagehttps:\/\/fixture.invalid\/a/);
  root.querySelector('[data-label="Share tabs with the browser extension"]').click();
  for (const label of ['Pause for private takeover', 'Choose shared tab', 'Remove https://fixture.invalid', 'Add allowed site',
    'Use this browser for the next task', 'Clear next-task browser', 'Stop browser', 'All browsers', 'Refresh']) byText(root, label).click();
  const shots = root.querySelector('select.settings-select');
  assert.equal(shots.value, 'allow');
  shots.value = 'off'; shots.dispatchEvent(new window.Event('change'));
  assert.equal(entered.length, 1);
  assert.deepEqual(ran, ['Pause for private takeover', 'Choose shared tab', 'Remove https://fixture.invalid', 'Add allowed site', 'Use for next task',
    'Clear next-task browser', 'Stop browser', 'All browsers', 'Refresh', 'Turn screenshots off']);
});

test('Browser without an open window offers install and keeps the next-task choice', () => {
  const panel = { kind: 'browser', title: 'Browser', rows: [{ label: 'Install browser', group: 'Setup' }, { label: 'Clear next-task browser', group: 'Next task in this chat' }, { label: 'Refresh' }],
    blocks: [{ title: 'Setup', lines: ['Install the browser once.', 'An update is available.'] }, { title: 'Next task in this chat', lines: ['Selected browser: None', 'Consumed by one task.'] }] };
  const ran = [];
  const root = browserPage(panel, row => ran.push(row.label));
  assert.deepEqual(headings(root), ['Browsers on this device']);
  byText(root, 'Install browser').click();
  assert.deepEqual(ran, ['Install browser']);
  assert.match(root.textContent, /An update is available/);
});

test('Data & backups keeps things for a chosen time and leaves deleting last', () => {
  const rows = [{ label: 'Back up now', group: 'Backups' }, { label: 'Restore a backup', group: 'Backups' },
    ...['Until I delete them', '30 days'].map((text, i) => ({ label: 'Memories: ' + text, group: 'Keep', identity: 'knowledge', state: i ? 'chosen' : '' })),
    { label: 'Delete chats and memory', group: 'On this computer' }].map((row, index) => ({ ...row, index }));
  const ran = [], root = dataPage({ kind: 'data', rows, blocks: [], summary: [{ label: 'Storage used', value: '2 MB' }] }, row => ran.push(row.label));
  assert.deepEqual(headings(root), ['Backups', 'Keep', 'On this computer']);
  assert.match(root.textContent, /Storage used2 MBDelete chats and memory$/);
  const keep = root.querySelector('select'); assert.equal(keep.selectedOptions[0].textContent, '30 days');
  keep.selectedIndex = 0; keep.dispatchEvent(new window.Event('change'));
  assert.equal(keep.selectedOptions[0].textContent, '30 days', 'shows the saved time until the new one is saved');
  root.querySelector('[data-label="Delete chats and memory"]').click();
  assert.deepEqual(ran, ['Memories: Until I delete them', 'Delete chats and memory']);
});

test('a restored copy opens from Data & backups, and only on the laptop', () => {
  const panel = { kind: 'data', blocks: [], rows: [{ label: 'Open the copy from 2 Jan, 15:04', group: 'Restored copies', identity: '/made/up/copy', detail: '/made/up/copy' }] }, opened = [];
  const root = dataPage(panel, () => assert.fail('the page opens it itself'), { open: path => opened.push(path) });
  root.querySelector('[data-label^="Open the copy"]').click(); assert.deepEqual(opened, ['/made/up/copy']);
  assert.doesNotMatch(dataPage(panel, () => {}).textContent, /Open the copy/);
});

test('Delete chats and memory says what goes before its one button', () => {
  const ran = [], panel = { kind: 'delete-chats', rows: [{ label: 'Delete chats and memory', index: 0 }], blocks: [{ title: 'Goes', lines: ['5 chats', '7 memories'] }] };
  const root = deleteChatsPage(panel, row => ran.push(row.label));
  assert.deepEqual([...root.querySelectorAll('li')].map(node => node.textContent), ['5 chats', '7 memories']);
  root.querySelector('.reset-button').click(); assert.deepEqual(ran, ['Delete chats and memory']);
  assert.equal(deleteChatsPage({ ...panel, rows: [] }, () => {}).querySelector('button'), null);
});

test('Devices shows this computer, then each paired phone with its actions', async () => {
  const calls = [];
  const request = async body => { calls.push(body); return { enabled: true, listening: 4318, port: 4318, devices: [{ id: 'p1', name: 'Fixture phone', created: '2026-12-01T00:00:00Z', seen: new Date(Date.now() - 30 * 60000).toISOString(), notifications: true, sharing: false }] }; };
  const opened = [];
  const view = devicesView(request, { navigator: { platform: 'MacIntel' }, browser: { status: async () => ({ paired: false }), open: () => opened.push(true) } });
  await new Promise(resolve => setTimeout(resolve));
  assert.deepEqual(headings(view), ['This device', 'Phones and computers']);
  assert.match(view.textContent, /This computerActive · macOS/);
  const phone = view.querySelector('details.settings-device');
  assert.match(phone.querySelector('summary').textContent, /Fixture phoneUsed 30m ago · Phone · notifications on/);
  byText(view, 'Make a share key for Fixture phone').click();
  byText(view, 'Remove Fixture phone').click();
  view.querySelector('[data-label="Browser extension"]').click();
  assert.deepEqual(calls.map(call => call.action), ['status', 'share-key', 'remove']);
  assert.equal(opened.length, 1);
  assert.ok(byText(view, 'Pair a phone'));
});

test('Plugins lists each one with a switch, and a plugin page shows its settings and checks', () => {
  const ran = [];
  const list = pluginsPage({ kind: 'extensions', title: 'Plugins', blocks: [{ lines: ['How plugins work.'] }], rows: [
    { label: 'Calendar clashes', detail: 'Points out overlaps.', group: 'Built in', identity: 'calendar-clashes' },
    { label: 'Switch off Calendar clashes', group: 'Switches', identity: 'calendar-clashes', state: 'on' },
    { label: 'Weather', group: 'Added by you', identity: 'weather' },
    { label: 'Switch on Weather', group: 'Switches', identity: 'weather', state: 'off' },
    { label: 'Remove old-one', detail: 'Not running: damaged', group: 'Needs attention', identity: 'old-one' },
    { label: 'Refresh' },
  ] }, row => ran.push(row.label));
  document.body.append(list); // a switch only reports changes once it is on the page
  assert.deepEqual(headings(list), ['Added by you', 'Built in', 'Needs attention']);
  assert.equal(list.querySelectorAll('.noid-icon').length, 3);
  const switches = [...list.querySelectorAll('input.switch')];
  assert.deepEqual(switches.map(node => node.checked), [false, true]);
  switches[1].click(); switches[0].click();
  byText(list, 'Open Weather').click(); byText(list, 'Remove old-one').click();
  assert.deepEqual(ran.splice(0), ['Switch off Calendar clashes', 'Switch on Weather', 'Weather', 'Remove old-one']);

  const detail = pluginsPage({ kind: 'extensions', title: 'Weather', blocks: [{ title: 'Tools', lines: ['forecast'] }], rows: [
    { label: 'All plugins', identity: 'weather' }, { label: 'Disable', state: 'on' },
    { label: 'Rain only', group: 'Settings', identity: 'rain', state: 'off' },
    { label: 'City', group: 'Settings', identity: 'city', state: 'value:Fixtureville' },
    { label: 'Units: metric', group: 'Settings', identity: 'units', state: 'chosen' },
    { label: 'Units: imperial', group: 'Settings', identity: 'units' },
    { label: 'Switch on Tomorrow', group: 'Checks', identity: 'tomorrow', state: 'off', detail: 'Every day at 7:00 PM' },
    { label: 'Remove plugin' },
  ] }, row => ran.push(row.label));
  document.body.append(detail);
  assert.deepEqual(headings(detail), ['Settings', 'Checks']);
  assert.match(detail.textContent, /CityFixtureville/);
  for (const node of detail.querySelectorAll('input.switch')) node.click();
  const units = detail.querySelector('select');
  assert.equal(units.selectedOptions[0].textContent, 'metric');
  units.value = '5'; units.dispatchEvent(new window.Event('change'));
  byText(detail, 'Remove plugin').click();
  assert.deepEqual(ran, ['Disable', 'Rain only', 'Switch on Tomorrow', 'Units: imperial', 'Remove plugin']);
  assert.equal(detail.querySelectorAll('input.switch')[2].checked, false); // stays off until confirmed
});

test('Noids lists the bag and its ideas, and opens one with its words and look', () => {
  const look = { line: 'clock', color: '#3d6bff' }, ran = [], said = [], written = [];
  const deps = { say: (row, text, now) => said.push([row.label, text, !!now]), compose: text => written.push(text) };
  const list = noidsPage({ kind: 'noids', title: 'Noids', rows: [
    { label: 'Scout', group: 'Your noids', identity: 'noid_scout', detail: 'Looks things up.', look },
    { label: 'Add Audit', group: 'Ideas', identity: 'Audit', detail: 'Finds mistakes.' }, { label: 'Refresh' }, { label: 'Something new' }] }, row => ran.push(row.label), deps);
  assert.deepEqual(headings(list), ['Your noids', 'Ideas', 'More']);
  assert.ok(list.querySelector('[data-label="Scout"] .noid-icon path[stroke="#3d6bff"]'));
  list.querySelector('[data-label="Scout"]').click(); byText(list, 'Add Audit').click(); byText(list, 'Create a noid').click();
  assert.deepEqual(ran, ['Scout', 'Add Audit']); assert.deepEqual(written, ['Make me a noid that ']);

  const page = noidsPage({ kind: 'noids', title: 'Scout', rows: [{ label: 'All noids', identity: 'noid_scout', look },
    { label: 'Name', group: 'About', detail: 'Scout' }, { label: 'Its look', group: 'Drawing', input: { value: 'a clock, for deadlines', limit: 800 } }, { label: 'Remove noid' }] }, row => ran.push(row.label), deps);
  assert.deepEqual(headings(page), ['About']); assert.equal(page.querySelector('select'), null);
  const box = page.querySelector('textarea'); assert.equal(box.value, 'a clock, for deadlines');
  byText(page, 'Draw it again').click();
  box.value = 'a teapot'; box.dispatchEvent(new window.Event('change'));
  assert.deepEqual(said, [['Its look', 'a clock, for deadlines', true], ['Its look', 'a teapot', false]]);
  assert.ok(page.querySelector('.noid-stage .noid-icon'));
});

test('A built-in feature shows what it says in one box, with undo and a way back', () => {
  const ran = [], said = [];
  const page = pluginsPage({ kind: 'extensions', title: 'Reply style', blocks: [{ title: 'Tools', lines: ['None.'] }, { title: 'Version', lines: ['Built in'] }], rows: [{ label: 'All plugins', identity: 'reply-style' }, { label: 'Disable', state: 'on' },
    { label: 'What it tells your noid', group: 'Words', input: { value: '## How replies read\n\nTalk like a pirate.', limit: 48000 } },
    { label: 'Undo last change', detail: 'Made 23 Dec 21:00' }, { label: 'Back to original' }] }, row => ran.push(row.label), { say: (row, text) => said.push([row.label, text]) });
  assert.deepEqual(headings(page), ['What it tells your noid']);
  const box = page.querySelector('textarea'); box.dispatchEvent(new window.Event('change')); // left as it was: nothing to save
  box.value = 'Plain.'; box.dispatchEvent(new window.Event('change'));
  assert.deepEqual(said, [['What it tells your noid', 'Plain.']]);
  byText(page, 'Undo last change').click(); byText(page, 'Back to original').click();
  assert.deepEqual(ran, ['Undo last change', 'Back to original']);
  assert.doesNotMatch(page.textContent, /None\./); byText(page, 'Tools').click(); assert.match(page.textContent, /None\./);
  byText(page, 'Version').click(); assert.match(page.textContent, /Built in/); assert.doesNotMatch(page.textContent, /None\./);
});

test('Skills lists each one with a switch, and a skill page saves its steps in place', () => {
  const ran = [], said = [], written = [];
  const deps = { say: (row, text) => said.push([row.label, text]), compose: text => written.push(text) };
  const list = skillsPage({ kind: 'skills', title: 'Skills', rows: [{ label: 'Weekly review', group: 'Skills', identity: 'weekly-review' }, { label: 'Switch off Weekly review', group: 'Switches', identity: 'weekly-review', state: 'on' }, { label: 'Refresh' }] }, row => ran.push(row.label), deps);
  document.body.append(list);
  list.querySelector('.switch').click(); byText(list, 'Open Weekly review').click(); byText(list, 'Add skill').click();
  assert.deepEqual(ran.splice(0), ['Switch off Weekly review', 'Weekly review']); assert.deepEqual(written, ['Create a skill that ']);
  const page = skillsPage({ kind: 'skills', title: 'Weekly review', blocks: [{ title: 'Scheduled runs', lines: ['Friday review'] }], rows: [{ label: 'All skills' }, { label: 'Disable', state: 'on', detail: 'On in chats and scheduled runs.' },
    { label: 'What it does', group: 'Words', input: { value: 'Look back.', limit: 32768 } }, { label: 'Remove skill' }] }, row => ran.push(row.label), deps);
  assert.deepEqual(headings(page), ['What it does', 'Scheduled runs']);
  const box = page.querySelector('textarea'); box.value = 'Look ahead.'; box.dispatchEvent(new window.Event('change'));
  byText(page, 'Remove skill').click();
  assert.deepEqual(said, [['What it does', 'Look ahead.']]); assert.deepEqual(ran, ['Remove skill']);
});

test('Memory & privacy settings sends the backend key for each choice', () => {
  const keys = [], sync = document.createElement('details'); sync.append(document.createElement('summary'));
  const page = memorySettingsPage({ kind: 'memory', title: 'Memory & privacy settings', summary: [{ label: 'Learn from chats', value: 'On' }, { label: 'Refer to earlier chats', value: 'Off' }, { label: 'Summarising memories', value: 'Automatic' },
    { label: 'Matching', value: 'basic' }, { label: 'Chat history sent for cloud search', value: 'Off' }, { label: 'Chat model', value: 'sample' }] }, key => keys.push(key), { sync });
  document.body.append(page);
  assert.deepEqual(headings(page), ['Learning', 'Finding things', 'Your devices']);
  for (const node of page.querySelectorAll('.switch')) node.click();
  const [summaries, matching] = page.querySelectorAll('select');
  const pick = (node, value) => { node.value = value; node.dispatchEvent(new window.Event('change')); };
  pick(summaries, 'review'); pick(summaries, 'off'); pick(matching, 'gemini');
  assert.deepEqual(keys, ['a', 'h', 'v', 'd', 'g']);
  assert.equal(matching.value, 'basic'); // a cloud service is only shown once it is agreed to
});

test('Your laptops shows the check number, shared folders and tasks, and one laptop\'s rule', () => {
  const ran = [];
  const run = row => ran.push(row.label);
  const root = laptopsPage({ kind: 'laptops', title: 'Your laptops', subtitle: 'Ask on one laptop.', blocks: [
    { title: 'About', lines: ['Only shared folders.'] }, { title: 'Pairing code', lines: ['laptop1.fixture'] }, { title: 'Old task', lines: ['Done · Work'] },
  ], rows: [
    { label: 'Pair Work', group: 'Wants to pair', identity: 'w', detail: 'Only if Work shows 123 456.' }, { label: 'Refuse Work', group: 'Wants to pair', identity: 'w' },
    { label: 'Do Sum up', group: 'Waiting for your yes', identity: 't', detail: 'From Home.' }, { label: 'Decline Sum up', group: 'Waiting for your yes', identity: 't' },
    { label: 'Studio', group: 'Paired', identity: 's', detail: 'Shares Reports' },
    { label: 'Stop sharing Notes', group: 'Folders shared from this laptop', identity: 'Notes', detail: '/fixture/notes' },
    { label: 'Save sum.csv', group: 'Tasks you gave away', identity: 'g', detail: 'Done · Studio' },
    { label: 'Pair a laptop' }, { label: 'Use a pairing code' }, { label: 'Share a folder' }, { label: 'Refresh' },
  ] }, run);
  assert.deepEqual(headings(root), ['Pairing code', 'Wants to pair', 'Waiting for your yes', 'Paired', 'Folders shared from this laptop', 'Tasks you gave away']);
  for (const text of ['laptop1.fixture', '123 456', 'Shares Reports', '/fixture/notes', 'Old task', 'sum.csv']) assert.ok(root.textContent.includes(text), text);
  for (const label of ['Pair Work', 'Refuse Work', 'Do Sum up', 'Decline Sum up', 'Studio', 'Stop sharing Notes', 'Save sum.csv', 'Share a folder']) (byText(root, label) || root.querySelector(`[data-label="${label}"]`)).click();
  assert.deepEqual(ran, ['Pair Work', 'Refuse Work', 'Do Sum up', 'Decline Sum up', 'Studio', 'Stop sharing Notes', 'Save sum.csv', 'Share a folder']);

  ran.length = 0;
  const one = laptopsPage({ kind: 'laptops', title: 'Studio', blocks: [{ title: 'Folders it shares', lines: ['Reports'] }], rows: [
    { label: 'All laptops' }, { label: 'Tasks from Studio: Do them', group: 'Tasks', state: 'chosen' }, { label: 'Tasks from Studio: Never', group: 'Tasks' }, { label: 'Remove laptop' },
  ] }, run);
  const select = one.querySelector('select');
  assert.deepEqual([...select.options].map(option => option.textContent), ['Do them', 'Never']);
  select.value = select.options[1].value;
  select.dispatchEvent(new window.Event('change'));
  byText(one, 'Remove laptop').click();
  assert.deepEqual(ran, ['Tasks from Studio: Never', 'Remove laptop']);
});

test('A plugin from a friend shows what it does and its code before Add', () => {
  const ran = [], run = row => ran.push(row.label);
  const list = basketPage({ kind: 'basket', title: 'Friends’ bags', blocks: [{ title: 'About', lines: ['How it works.'] }], rows: [
    { group: 'Sent to you', identity: 'g1', label: 'Look at Tides', detail: 'A plugin from Ana' }, { group: 'Sent to you', identity: 'g1', label: 'Decline Tides' },
    { label: 'Invite someone' }, { label: 'Use an invite' }, { label: 'Refresh' }] }, run);
  assert.deepEqual(headings(list), ['Sent to you', 'Friends']);
  byText(list, 'Look at Tides').click();
  const look = basketPage({ kind: 'basket', title: 'Tides', subtitle: 'Ana sent you this plugin.', blocks: [{ title: 'What it does', lines: ['Shows the tide.', 'Any website.'] }, { title: 'tools/tide.sh', lines: ['#!/bin/sh', 'echo <b>high</b>'] }],
    rows: [{ label: 'Everyone' }, { label: 'Add plugin' }, { label: 'No thanks' }] }, run);
  assert.match(look.textContent, /What it doesShows the tide\.What it can reachAny website\.Its files/);
  assert.equal(look.querySelector('details pre').textContent, '#!/bin/sh\necho <b>high</b>');
  byText(look, 'Add plugin').click(); byText(look, 'No thanks').click();
  const friend = basketPage({ kind: 'basket', title: 'Ben', rows: [{ label: 'Everyone' }, { group: 'Send a plugin', identity: 'tides', label: 'Send Tides', detail: 'Shows the tide.' }, { label: 'Ask a question' }, { label: 'Remove from basket' }] }, run);
  byText(friend, 'Send Tides').click();
  assert.deepEqual(ran, ['Look at Tides', 'Add plugin', 'No thanks', 'Send Tides']);
});
