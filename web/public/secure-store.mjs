// Settings › Secure Store: saved sign-ins for browser use. The list shows
// each site and its username masked; a row opens its details, where it can
// be changed or removed. Passwords go to the laptop's Keychain and never come
// back to this page: the details screen leaves the password field empty.
import { element } from './text.mjs';
import { icon } from './icons.mjs';

const about = 'Kept in this Mac’s Keychain. When a browser task reaches a sign-in page, Hot Cross Buns asks you first, then types the password into the saved site itself. The model never sees it.';

export function secureStoreView({ request }) {
  const root = element('section', undefined, 'secure-store');
  const status = element('p', undefined, 'secure-store-status');
  status.setAttribute('role', 'status');
  let list = [];

  function field(label, input) {
    const box = element('label', undefined, 'secure-store-field');
    box.append(element('span', label), input);
    return box;
  }
  function input(type, value, autocomplete) {
    const node = element('input');
    node.type = type; node.value = value || ''; node.autocomplete = autocomplete;
    node.spellcheck = false; node.autocapitalize = 'off';
    return node;
  }
  async function act(run, button) {
    status.textContent = '';
    if (button) button.disabled = true;
    try { await run(); }
    catch (error) { status.textContent = error.message || 'That did not work. Try again.'; }
    finally { if (button) button.disabled = false; }
  }

  function showList() {
    const head = element('div', undefined, 'secure-store-head');
    const add = element('button', 'Add', 'secure-store-add');
    add.type = 'button';
    add.addEventListener('click', () => showForm());
    head.append(element('p', 'Securely store passwords for your agent to use.'), add);
    const rows = element('div', undefined, 'settings-group secure-store-list');
    for (const item of list) {
      const row = element('button', undefined, 'view-link secure-store-row');
      row.type = 'button';
      const text = element('span');
      text.append(element('strong', item.site));
      if (item.username) text.append(element('small', item.username));
      row.append(icon('globe'), text, icon('chevron-right'));
      row.addEventListener('click', () => void act(async () => showForm(await request({ action: 'details', id: item.id }))));
      rows.append(row);
    }
    if (!list.length) rows.append(element('p', 'No saved passwords yet.', 'secure-store-empty'));
    root.replaceChildren(head, element('h3', 'Passwords'), rows, element('p', about, 'hint'), status);
  }

  // A new sign-in, or the details of a saved one (its full username, never its password).
  function showForm(saved) {
    const site = input('text', saved?.site, 'off');
    site.placeholder = 'shopee.sg';
    const user = input('text', saved?.username, 'off');
    user.placeholder = 'you@example.com';
    const password = input('password', '', 'new-password');
    password.placeholder = saved ? 'Leave empty to keep the saved password' : '';
    const form = element('form', undefined, 'secure-store-form');
    const save = element('button', saved ? 'Save' : 'Add', 'secure-store-add');
    save.type = 'submit';
    const back = element('button', 'Cancel', 'quiet');
    back.type = 'button';
    back.addEventListener('click', () => { password.value = ''; showList(); });
    const buttons = element('div', undefined, 'secure-store-buttons');
    if (saved) {
      const remove = element('button', 'Remove', 'quiet secure-store-remove');
      remove.type = 'button';
      remove.addEventListener('click', () => void act(async () => {
        if (!confirm('Remove the saved password for ' + saved.site + '? It is deleted from this Mac’s Keychain.')) return;
        list = (await request({ action: 'remove', id: saved.id })).credentials;
        showList();
      }, remove));
      buttons.append(remove);
    }
    buttons.append(back, save);
    form.addEventListener('submit', event => {
      event.preventDefault();
      void act(async () => {
        const body = { site: site.value, username: user.value, password: password.value };
        const result = saved ? await request({ action: 'update', id: saved.id, ...body }) : await request({ action: 'add', ...body });
        password.value = '';
        list = result.credentials;
        showList();
      }, save);
    });
    form.append(element('h3', saved ? saved.site : 'Add a password'), field('Site', site), field('Username or email', user),
      field('Password', password), buttons);
    root.replaceChildren(form, element('p', about, 'hint'), status);
    (saved ? password : site).focus();
  }

  return {
    element: root,
    async load() {
      root.replaceChildren(element('p', 'Loading…', 'hint'));
      try { list = (await request({ action: 'list' })).credentials; showList(); }
      catch (error) { root.replaceChildren(element('p', error.message || 'Secure Store is unavailable.', 'hint')); }
    },
  };
}
