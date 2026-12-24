// The menu is a sidebar at the left of a wide window: a strip of icons that opens
// to show their names. A narrow window (a phone, the browser's side panel) has no
// room for it, so there the same menu stays a small popup behind the menu button.
import { setIcon } from './icons.mjs';

const KEPT = 'noids.sidebar.open';
const PANEL = '<svg class="app-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/><path class="sidebar-arrow" d="m14 9 3 3-3 3"/></svg>';

export function sidebar({ menu, toggle, doc = document, storage = globalThis.localStorage }) {
  const wide = doc.defaultView.matchMedia('(min-width: 701px)'), home = toggle.parentNode;
  let open = false;
  try { open = storage.getItem(KEPT) === 'yes'; } catch {} // private windows can refuse storage
  function draw() {
    const label = open ? 'Contract sidebar' : 'Expand sidebar';
    doc.body.classList.toggle('sidebar-open', wide.matches && open);
    if (!wide.matches) return;
    toggle.setAttribute('aria-expanded', String(open)); toggle.setAttribute('aria-label', label); toggle.title = label;
  }
  function place() {
    if (wide.matches) {
      if (menu.matches(':popover-open')) menu.hidePopover();
      menu.removeAttribute('popover'); toggle.removeAttribute('popovertarget');
      menu.inert = false; menu.style.removeProperty('height');
      toggle.innerHTML = PANEL; menu.prepend(toggle);
    } else {
      menu.setAttribute('popover', 'auto'); toggle.setAttribute('popovertarget', menu.id);
      toggle.replaceChildren(); setIcon(toggle, 'menu'); home.append(toggle);
      toggle.setAttribute('aria-expanded', 'false'); toggle.setAttribute('aria-label', 'Menu'); toggle.title = 'Menu';
    }
    doc.body.classList.toggle('has-sidebar', wide.matches); draw();
  }
  toggle.addEventListener('click', () => {
    if (!wide.matches) return;
    open = !open; draw();
    try { storage.setItem(KEPT, open ? 'yes' : 'no'); } catch {}
  });
  // the strip shows no names, so each icon says its own on hover.
  menu.addEventListener('pointerover', event => {
    const row = event.target.closest?.('button'), name = row?.textContent.trim();
    if (wide.matches && name && !row.title) row.title = name;
  });
  wide.addEventListener('change', place);
  place();
  return { get fixed() { return wide.matches; } };
}
