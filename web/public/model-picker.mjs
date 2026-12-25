import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { brandIcon, modelSource, providerBrand, providerFallbackIcon, providerLabel } from './brands.mjs';
import { animateSurfaceHeight, viewTransition } from './surface-motion.mjs';

const efforts = [['low','Low','Quick questions · up to 12 steps'],['standard','Standard','Most tasks · up to 24 steps'],['high','High','Long, careful tasks · up to 48 steps']];
// The list starts short; "Show more" reveals the rest. The first few rows
// get keyboard shortcuts while the picker is open.
const shortList = 4;
const mac = /Mac|iPhone|iPad/.test(globalThis.navigator?.platform || globalThis.navigator?.userAgent || '');
const shortcutLabel = index => (mac ? '⌘' : 'Ctrl+') + (index + 1);
const auto = ':auto', levelHints = { low: 'Quick questions', standard: 'Most tasks', high: 'Long, careful tasks' };
const shortName = item => String(item.label || item.model || '').split('/').pop();

export function modelPicker({ select, providers, review }) {
  const root = element('div', undefined, 'model-menu'); root.id = 'model-menu'; root.setAttribute('popover', 'auto'); root.setAttribute('role', 'dialog'); root.setAttribute('aria-label', 'Model and effort');
  const layout = element('div', undefined, 'model-menu-layout'), side = element('div', undefined, 'model-provider-side');
  const rail = element('nav', undefined, 'model-provider-rail'); rail.setAttribute('aria-label', 'Model providers');
  const center = element('section', undefined, 'model-menu-models');
  const list = element('div', undefined, 'model-menu-list'); list.setAttribute('role', 'group'); list.setAttribute('aria-label', 'Available models');
  const reasoning = element('section', undefined, 'model-menu-effort'); reasoning.setAttribute('aria-label', 'Work effort');
  const feedback = element('p', '', 'hint model-menu-feedback'); feedback.setAttribute('role', 'status'); feedback.hidden = true;
  function button(text, action, className = 'quiet') { const node = element('button', text, className); node.type = 'button'; node.addEventListener('click', action); return node; }
  // Setup and review of models found on this computer live in Models; the
  // "+" at the foot of the rail goes there, with a dot while any wait.
  const add = button('', () => { root.hidePopover(); (review || providers)?.(); }, 'quiet model-provider-add'); add.append(icon('plus'));
  const dot = element('span', undefined, 'model-provider-dot'); dot.setAttribute('aria-hidden', 'true');
  side.append(rail, add); center.append(list); layout.append(side, center, reasoning); root.append(layout, feedback); animateSurfaceHeight(root);
  const motion = viewTransition(list);
  let state, available = false, provider = '', expanded = false, isOpen = false, busy = false, signature, returnFocus, shortcuts = [], level = 'standard';
  const current = item => state.provider === item.provider && state.model === item.model;
  async function apply(action) {
    if (busy || !available || !state?.composer || state.composer.disabled) return;
    const selected = state; busy = true; feedback.hidden = true; paint();
    try { await select(action, selected); }
    catch (error) { feedback.textContent = error.message; feedback.hidden = false; }
    finally { busy = false; paint(); (action.effort ? reasoning : list).querySelector('button[aria-pressed="true"]')?.focus(); }
  }
  let lock = '';
  function explainLock() {
    if (busy) return;
    const reason = state.composer?.disabled || '';
    if (reason) { feedback.textContent = reason; feedback.hidden = false; } else if (lock && feedback.textContent === lock) feedback.hidden = true; // an error from a choice stays
    lock = reason;
  }
  function paint() {
    if (!state) return;
    const disabled = busy || !available || !state.composer || !!state.composer.disabled;
    // The picker offers only models that are ready to use and, for models
    // found on this computer (Pi, agent CLIs), approved in Models. The
    // current choice stays listed (disabled, with its reason) so the picker
    // explains what needs fixing.
    const all = state.composer?.models || [];
    const values = all.filter(item => (!item.unavailable && !item.review) || current(item));
    const found = all.filter(item => item.review === 'pending' && !item.unavailable).length;
    const names = [...new Set(values.map(item => item.provider))];
    const saved = state.composer?.auto, choosing = !!saved && provider === auto;
    if (provider && !choosing && !names.includes(provider)) provider = '';
    const filter = (value, text, mark) => { const node = button('', () => { provider = value; expanded = false; paint(); rail.querySelector('[aria-pressed="true"]')?.focus(); motion.reveal(); }); node.title = text; node.setAttribute('aria-label', text); node.setAttribute('aria-pressed', String(provider === value)); node.append(mark); return node; };
    const named = (use, fallback) => shortName(values.find(item => item.provider === use.provider && item.model === use.model) || { model: use.model }) || fallback;
    rail.replaceChildren(filter('', 'All ready models', icon('star')), ...(saved ? [filter(auto, 'Auto', icon('sparkles'))] : []), ...names.map(name => filter(name, providerLabel(name), brandIcon(providerBrand(name), providerFallbackIcon(name)))));
    const addLabel = found ? found + (found === 1 ? ' model' : ' models') + ' found on this computer · Review in Models' : 'Set up models in Models';
    add.title = addLabel; add.setAttribute('aria-label', addLabel); add.disabled = busy || !available; if (found) add.append(dot); else dot.remove();
    layout.classList.toggle('model-menu-auto', choosing);
    if (choosing) {
      shortcuts = [];
      const pick = (title, hint, pressed, run, after, mark) => {
        const node = button('', run, 'quiet model-menu-choice'), text = element('span'); node.disabled = disabled; node.setAttribute('aria-pressed', String(pressed));
        text.append(element('span', title)); if (hint) text.append(element('small', hint, 'hint'));
        node.append(...[mark, text, after].filter(Boolean)); return node;
      };
      const row = saved.levels.find(item => item.level === level), same = (a, b) => a.provider === b.provider && a.model === b.model;
      list.replaceChildren(pick('Auto', '', saved.on, () => void apply({action:'auto'}), saved.on && icon('check'), icon('sparkles')),
        element('p', 'Picks the level for each message, so quick questions stay fast and harder ones get more care. Keep the recommended models or choose your own.', 'hint model-menu-note'),
        ...saved.levels.map(item => { const node = pick(efforts.find(([value]) => value === item.level)[1], levelHints[item.level], item.level === level, () => { level = item.level; paint(); }, element('span', named(item.use), 'model-menu-level')); node.disabled = false; return node; }));
      const ready = values.filter(item => !item.unavailable).sort((a, b) => same(b, row.recommended) - same(a, row.recommended));
      reasoning.setAttribute('aria-label', 'Model for this level');
      reasoning.replaceChildren(element('h2', 'Model for ' + efforts.find(([value]) => value === level)[1]), ...ready.map(item => {
        const source = modelSource(item), chosen = same(item, row.use);
        return pick(shortName(item), same(item, row.recommended) ? 'Recommended' : '', chosen, () => void apply({action:'auto',effort:level,provider:item.provider,model:item.model}), chosen && icon('check'), brandIcon(source.brand, source.fallback));
      }));
      explainLock();
      return;
    }
    reasoning.setAttribute('aria-label', 'Work effort');
    const matches = values.filter(item => !provider || item.provider === provider);
    // Collapsed, the list keeps the current choice in view even when it
    // sits past the first few rows.
    const shown = expanded || matches.length <= shortList + 1 ? matches : matches.filter((item, index) => index < shortList || current(item));
    shortcuts = shown.slice(0, shortList);
    list.replaceChildren(...shown.map((item, index) => {
      const chosen = current(item) && !saved?.on; // Auto chooses while it is on
      const node = button('', () => void apply({action:'model',provider:item.provider,model:item.model}), 'quiet model-menu-choice'); node.disabled = disabled || !!item.unavailable; node.setAttribute('aria-pressed', String(chosen));
      const text = element('span'); text.append(element('span', item.label || item.model));
      if (item.unavailable) text.append(element('small', item.unavailable, 'hint'));
      const source = modelSource(item);
      node.append(brandIcon(source.brand, source.fallback), text);
      if (chosen) node.append(icon('check'));
      if (index < shortList) { const key = element('kbd', shortcutLabel(index), 'model-menu-key'); node.append(key); node.setAttribute('aria-keyshortcuts', (mac ? 'Meta+' : 'Control+') + (index + 1)); }
      return node;
    }));
    if (shown.length < matches.length || expanded && matches.length > shortList + 1) list.append(button(expanded ? 'Show less' : 'Show more', () => { expanded = !expanded; paint(); motion.reveal(); }, 'quiet model-menu-more'));
    if (!matches.length) list.append(element('p', state.composer?.readiness?.issue || 'No models are set up yet. Set up a provider in Models.', 'hint'));
    const chosenModel = !saved?.on && values.find(current), effort = saved?.on ? '' : state.composer?.effort, heading = element('h2'); heading.append(element('span', 'Work effort'));
    if (chosenModel) heading.append(element('span', shortName(chosenModel), 'model-menu-effort-model'));
    reasoning.replaceChildren(heading, ...efforts.map(([value, title, description]) => {
      const node = button('', () => void apply({action:'effort',effort:value}), 'quiet model-menu-choice'); node.disabled = disabled; node.setAttribute('aria-pressed', String(effort === value));
      const text = element('span'); text.append(element('span', title), element('small', description, 'hint')); node.append(text); if (effort === value) node.append(icon('check')); return node;
    }));
    explainLock();
  }
  root.addEventListener('keydown', event => {
    const digit = /^[1-9]$/.test(event.key) ? Number(event.key) - 1 : -1;
    if (digit >= 0 && (event.metaKey || event.ctrlKey) && !event.altKey && !event.shiftKey) {
      const item = shortcuts[digit]; if (!item) return; event.preventDefault();
      if (!item.unavailable) void apply({action:'model',provider:item.provider,model:item.model}); return;
    }
    if (!['ArrowDown','ArrowUp'].includes(event.key)) return; const nodes = [...(reasoning.contains(event.target) ? reasoning : rail.contains(event.target) ? rail : list).querySelectorAll('button:not(:disabled)')]; if (!nodes.length) return; event.preventDefault(); const index = nodes.indexOf(document.activeElement); nodes[(index + (event.key === 'ArrowDown' ? 1 : -1) + nodes.length) % nodes.length].focus();
  });
  // Sit just above the composer, as wide as it at most, and no taller than
  // the room above it, so the picker fits every window size.
  function place() {
    if (!isOpen || !returnFocus) return;
    const anchor = returnFocus.closest('form') || returnFocus, rect = anchor.getBoundingClientRect(), gap = 8, edge = 8;
    const { innerWidth, innerHeight } = window, width = Math.min(rect.width, innerWidth - edge * 2), right = Math.min(Math.max(edge, innerWidth - rect.right), innerWidth - edge - width);
    root.style.setProperty('--menu-right', right + 'px');
    root.style.setProperty('--menu-bottom', Math.max(edge, innerHeight - rect.top + gap) + 'px');
    root.style.setProperty('--menu-room', width + 'px');
    root.style.setProperty('--menu-height', Math.max(160, rect.top - gap - edge) + 'px');
  }
  globalThis.window?.addEventListener('resize', place); globalThis.window?.visualViewport?.addEventListener('resize', place);
  root.addEventListener('toggle', event => { isOpen = event.newState === 'open'; if (isOpen) place(); if (event.newState === 'closed') { expanded = false; returnFocus?.setAttribute('aria-expanded','false'); returnFocus?.focus({preventScroll:true}); } });
  return {element:root, update(value, enabled) { const next = JSON.stringify([value.context,value.composer,value.provider,value.model,enabled]); state = value; available = enabled; if (signature !== next) { signature = next; paint(); } }, open(trigger, effort = false) { returnFocus?.setAttribute('aria-expanded','false'); returnFocus = trigger; trigger?.setAttribute('aria-expanded','true'); expanded = false; provider = state?.composer?.auto?.on ? auto : provider === auto ? '' : provider; root.showPopover(); isOpen = true; place(); paint(); ((effort ? reasoning : list).querySelector('button[aria-pressed="true"]') || list.querySelector('button:not(:disabled)'))?.focus(); }};
}
