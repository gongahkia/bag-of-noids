import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { settingsRow, settingsSection } from './settings-list.mjs';

// The folder in use, and a button that opens the computer's own folder window.
// `navigation` is the working folder inside this chat, which also lists the
// folders used lately; without it, another folder opens a new chat.
export function workspaceView({ source = '', request, selected, navigation, canChoose = true }) {
  const root = element('section', undefined, 'settings-view workspace-view');
  const issue = element('p', '', 'issue'); issue.hidden = true; issue.setAttribute('role', 'alert');
  const choose = element('button', 'Choose folder…', 'outline-button'); choose.type = 'button';
  const name = path => path.split(/[\\/]/).filter(Boolean).at(-1) || path;
  const row = (path, extra) => settingsRow({ glyph: 'folder-search', title: name(path), detail: path.replace(/^\/(?:Users|home)\/[^/]+(?=\/|$)/, '~'), label: path, ...extra });
  async function run(work) {
    const buttons = [...root.querySelectorAll('button')];
    issue.hidden = true; for (const node of buttons) node.disabled = true;
    try { await work(); } catch (error) { issue.textContent = error.message; issue.hidden = false; }
    finally { for (const node of buttons) node.disabled = false; }
  }
  const select = async path => selected(await request({ op: 'workspace-select', path }));
  choose.addEventListener('click', () => void run(async () => {
    const { path } = await request({ op: 'folder-picker', path: source });
    if (path && path !== source) await select(path);
  }));
  settingsSection(root, '', [row(source, { trail: canChoose ? choose : null })], !canChoose ? 'Choose another folder on the laptop.'
    : navigation ? 'This chat keeps going in the folder you choose.' : 'Choosing another folder opens a new chat. This one keeps its folder.');
  const recent = (navigation?.recent_folders || []).filter(item => item.path !== source).slice(0, 10);
  if (recent.length) settingsSection(root, 'Used lately', recent.map(item => row(item.path, { run: () => void run(() => select(item.path)) })));
  root.append(issue);
  return { element: root };
}
