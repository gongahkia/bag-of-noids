// Runs in the extension's isolated world, in one approved top-level document.
// No page-to-extension message bridge, selectors from the model or bearer token.
(() => {
  if (globalThis.noidsPage) return;
  const selector = 'button,a[href],input,textarea,select,summary,[contenteditable]:not([contenteditable=false]),[role="button"],[role="link"],[role="checkbox"],[role="tab"],[role="option"],[role="menuitem"]';
  const privateControl = /username|user[-_ ]?id|password|passwd|passphrase|passcode|passkey|webauthn|(?:access|refresh|auth|id|session)[-_ ]?token|one[-_ ]?time|otp|verification[-_ ]?code|secret|auth[-_ ]?code|api[-_ ]?key|card[-_ ]?(number|expiry)|cc-|cvv|cvc|current-password|new-password|security[-_ ]?code/i;
  const refs = new Map();
  const bytes = new TextEncoder();
  let gate, observed, observedFocus, marker, cleanup, presence, pointer, manual = false;

  function bounded(input, max = 480) {
    let value = String(input || '').slice(0, max).replace(/\s+/g, ' ').trim()
      .replace(/https?:\/\/[^\s<>"']+/gi, raw => { try { return new URL(raw).origin; } catch { return '[site]'; } })
      .replace(/\b(?:authorization|bearer|password|passcode|api[_ -]?key|token|secret|one[- ]time code|cookie|otp)\b.*/i, '[private]')
      .replace(/\b(?:sk-|ghp_|github_pat_|eyJ)[\w.-]{10,}/g, '[private]');
    while (bytes.encode(value).length > max) value = value.slice(0, Math.ceil(value.length * 0.75));
    return value;
  }

  function publicLabel(node) {
    const hidden = '[contenteditable],[data-private],textarea';
    if (!node || node.closest(hidden)) return '';
    if (!node.querySelector(hidden)) return node.innerText;
    // A wrapping label can contain the editor it describes.
    const walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);
    const parts = [];
    for (let child; (child = walker.nextNode()) && parts.length < 64;) {
      const el = child.parentElement;
      if (el && !el.closest(hidden + ',script,style,template,[hidden],[aria-hidden=true]') && el.getClientRects().length) {
        parts.push(child.nodeValue.slice(0, 512));
      }
    }
    return parts.join(' ');
  }
  function linkedLabel(el, display = false) {
    const root = el.getRootNode();
    return (el.getAttribute('aria-labelledby') || '').split(/\s+/).slice(0, 12)
      .map(id => {
        const node = id && root.getElementById?.(id);
        return display ? publicLabel(node) : node?.textContent;
      }).filter(Boolean).join(' ');
  }
  function sensitive(el) {
    return !!el && (el.matches('input[type=password],[data-private]') ||
      privateControl.test(['name', 'autocomplete', 'id', 'aria-label', 'placeholder', 'title'].map(n => el.getAttribute(n)).join(' ')) ||
      privateControl.test(linkedLabel(el)) ||
      [...(el.labels || [])].some(label => privateControl.test(label.innerText)));
  }
  function visible(el) {
    if (!el?.isConnected || !el.getClientRects().length) return false;
    for (let node = el; node; node = node.getRootNode().host) {
      if (node.closest('[hidden],[inert],[aria-hidden=true]') ||
          node !== el && node.closest('[contenteditable],[data-private]')) return false;
    }
    return el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true });
  }
  // A sign-in page can display a credential alongside its label, with no
  // form at all. A line-by-line replacement would leave the next node public.
  const privateText = /\b(?:authorization|password|passcode|passphrase|api[-_ ]?key|(?:access|refresh|auth|id|session)[-_ ]?token|client[-_ ]?secret|one[-_ ]time[-_ ]code|verification[-_ ]code|otp)["']?\s*(?:[:=]|$)|\bbearer\s+\S+|-----BEGIN [A-Z ]*PRIVATE KEY-----|\b(?:sk-|gh[pousr]_|github_pat_|eyJ)[\w.-]{10,}/i;
  function rootsFor(scope) {
    if (privateText.test(document.title)) return;
    const roots = [scope];
    let count = 0;
    for (const root of roots) {
      const nodes = document.createTreeWalker(root, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT);
      for (let node; (node = nodes.nextNode());) {
        if (++count > 50000) return;
        const text = node.nodeType === Node.TEXT_NODE;
        const el = text ? node.parentElement || root.host : node;
        if (!el || text && el.matches('script,style,noscript,template')) continue;
        if (!text && el.shadowRoot) roots.push(el.shadowRoot);
        if (privateText.test(text ? node.nodeValue : el.getAttribute('aria-label') || '') &&
            el.getClientRects().length && el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) return;
      }
    }
    return roots;
  }
  function privatePage(roots, capture) {
    if (!roots) return true;
    for (const root of roots) {
      const fields = root.querySelectorAll('iframe,object,embed,input,textarea,select,[contenteditable],[data-private]');
      for (const el of fields) {
        if ((capture || sensitive(el)) && el.getClientRects().length &&
            el.checkVisibility({ checkOpacity: true, checkVisibilityCSS: true })) return true;
      }
    }
    return false;
  }
  function activeControl() {
    let el = document.activeElement;
    while (el?.shadowRoot?.activeElement) el = el.shadowRoot.activeElement;
    return el;
  }
  function describe(el) {
    const role = el.getAttribute('role') || (el.isContentEditable ? 'textbox' : el instanceof HTMLInputElement ? el.type : el.localName);
    const name = el.getAttribute('aria-label') || linkedLabel(el, true) || publicLabel(el.labels?.[0]) || el.placeholder ||
      (!el.matches('input,textarea,select') && publicLabel(el)) || el.title || el.name;
    const options = el instanceof HTMLSelectElement ? ' · ' + [...el.options].filter(o => !o.closest('[hidden],[aria-hidden=true]')).slice(0, 20).map(item => item.label).join(' / ') : '';
    return { role: bounded(role, 60), name: bounded((name || '') + options), disabled: el.matches(':disabled,[aria-disabled=true]') };
  }
  // Keep field contents inside this document. Only the equality decision
  // crosses the browser boundary. A target can stay put while a form changes.
  function guardForms(elements) {
    const owner = el => el.form || el.closest('form') || el.getRootNode();
    const parents = new Map(elements.map(el => [el, owner(el)]));
    const fields = root => {
      const editable = '[contenteditable]:not([contenteditable=false])';
      if (root instanceof HTMLFormElement) {
        // Editors submitted by page scripts are absent from form.elements.
        return [...root.elements].filter(el => el.matches('input,textarea,select,button'))
          .concat([...root.querySelectorAll(editable)].filter(el => owner(el) === root));
      }
      return [...root.querySelectorAll('input,textarea,select,' + editable)].filter(el => owner(el) === root);
    };
    const state = el => JSON.stringify([el.type, el.name, el.disabled, el.readOnly, el.checked,
      el.isContentEditable ? el.innerHTML : el.value, el.getAttribute('contenteditable'),
      el.formMethod, el.formEnctype, el.formTarget, el.formNoValidate, el.formAction,
      el instanceof HTMLSelectElement && [...el.selectedOptions].map(o => [o.index, o.value, o.label, o.matches(':disabled')])]);
    const snapshots = new Map();
    for (const root of new Set(parents.values())) {
      const controls = fields(root);
      if (controls.length <= 1024) snapshots.set(root, controls.map(el => [el, state(el), el.files]));
    }
    return target => {
      const root = parents.get(target), previous = snapshots.get(root);
      if (!previous || owner(target) !== root) return false;
      const current = fields(root);
      return previous.length === current.length && previous.every(([el, value, files], i) =>
        current[i] === el && el.files === files && state(el) === value);
    };
  }

  function fingerprint(el) {
    const row = el.closest('tr,li,[role=row]');
    return JSON.stringify([describe(el), el.href, el.target, el.type, el.name, el.checked, el.formAction,
      el.form?.action, el.form?.method, el.form?.target, el.form?.enctype, el.form?.noValidate,
      document.querySelector('base[target]')?.target, el.multiple, el.download, row?.innerText.slice(0, 512),
      el instanceof HTMLSelectElement && [...el.options].map(option => [option.value, option.label, option.matches(':disabled'), option.hidden])]);
  }
  function clearMarker() {
    cleanup?.();
    cleanup = null;
    marker?.remove();
    marker = null;
    // The pointer's own Noids tag returns once no target label is showing.
    if (pointer?.tag) pointer.tag.style.display = '';
  }
  // A drawn pointer glides to each reviewed target and presses on actions,
  // so the person can follow Noids around the page. It never takes events.
  const calm = () => matchMedia('(prefers-reduced-motion: reduce)').matches;
  function cursor() {
    if (pointer?.isConnected) return pointer;
    pointer = document.createElement('noids-cursor');
    pointer.setAttribute('aria-hidden', 'true');
    pointer.style.cssText = 'all:initial!important;display:block!important;pointer-events:none!important;position:fixed!important;left:0!important;top:0!important;z-index:2147483647!important';
    const shadow = pointer.attachShadow({ mode: 'closed' });
    const style = document.createElement('style');
    style.textContent = ':host{all:initial}*{pointer-events:none;box-sizing:border-box}' +
      '.hand{position:fixed;left:0;top:0;width:0;height:0;will-change:transform}' +
      '.hand svg{position:absolute;left:-3px;top:-2px;width:22px;height:26px;filter:drop-shadow(0 2px 3px #0005)}' +
      '.tag{position:absolute;left:16px;top:20px;padding:2px 7px;border-radius:999px;background:#124e44;color:#fff;font:600 11px/1.4 system-ui,sans-serif;white-space:nowrap}' +
      '.ring{position:absolute;left:-14px;top:-14px;width:28px;height:28px;border-radius:50%;border:2px solid #54cead;opacity:0}' +
      '.pressed svg{transform:scale(.86);transform-origin:3px 2px;transition:transform 90ms}' +
      '.pressed .ring{animation:ripple 520ms ease-out}' +
      '@keyframes ripple{0%{transform:scale(.4);opacity:.95}100%{transform:scale(1.9);opacity:0}}';
    const hand = document.createElement('div');
    hand.className = 'hand';
    // Built node by node: pages that enforce Trusted Types refuse innerHTML.
    const ring = document.createElement('span'), tag = document.createElement('span');
    ring.className = 'ring';
    tag.className = 'tag';
    tag.textContent = '🍞 Noids';
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('viewBox', '0 0 22 26');
    const path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    for (const [name, value] of Object.entries({ d: 'M3 2v19l5-4.6 3.4 7.4 3.4-1.5-3.3-7.2H18z', fill: '#fff', stroke: '#16302b', 'stroke-width': '1.6', 'stroke-linejoin': 'round' })) path.setAttribute(name, value);
    svg.append(path);
    hand.append(ring, svg, tag);
    shadow.append(style, hand);
    pointer.hand = hand;
    pointer.tag = tag;
    pointer.at = { x: innerWidth / 2, y: Math.min(90, innerHeight / 3) };
    hand.style.transform = 'translate(' + pointer.at.x + 'px,' + pointer.at.y + 'px)';
    document.documentElement.append(pointer);
    return pointer;
  }
  function glide(x, y) {
    const current = cursor();
    const { hand, at } = current;
    if (Math.abs(at.x - x) < 1 && Math.abs(at.y - y) < 1) return;
    const distance = Math.hypot(x - at.x, y - at.y);
    hand.style.transition = calm() ? 'none' : 'transform ' + Math.round(Math.min(900, 260 + distance * 0.7)) + 'ms cubic-bezier(.3,.7,.25,1)';
    hand.style.transform = 'translate(' + x + 'px,' + y + 'px)';
    current.at = { x, y };
  }
  function aim(el) {
    const box = el.getBoundingClientRect();
    glide(Math.round(box.left + Math.min(box.width / 2, 40)), Math.round(box.top + box.height / 2));
  }
  function press() {
    if (!pointer?.isConnected) return;
    const { hand } = pointer;
    hand.classList.remove('pressed');
    void hand.offsetWidth;
    hand.classList.add('pressed');
    setTimeout(() => hand.classList.remove('pressed'), 560);
  }
  function restoreLayers() {
    clearTimeout(restoreLayers.timer);
    for (const layer of restoreLayers.layers || []) if (layer.isConnected) layer.style.setProperty('display', 'block', 'important');
    restoreLayers.layers = [];
  }
  function hideCursor() {
    pointer?.remove();
    pointer = null;
  }

  function highlight(el, action, ref, value) {
    clearMarker();
    marker = document.createElement('div');
    marker.setAttribute('aria-hidden', 'true');
    marker.style.cssText = 'all:initial!important;display:block!important;pointer-events:none!important;position:fixed!important;inset:0!important;z-index:2147483647!important';
    const shadow = marker.attachShadow({ mode: 'closed' });
    const frame = document.createElement('div');
    const label = document.createElement('span');
    frame.style.cssText = 'box-sizing:border-box;position:absolute;border:3px solid #135b4d;border-radius:8px;box-shadow:0 0 0 3px #fff,0 0 0 6px #54cead88;pointer-events:none';
    label.style.cssText = 'position:absolute;font:600 13px/1.4 system-ui;letter-spacing:.01em;padding:4px 10px;background:#124e44;color:white;box-shadow:0 1px 4px #0003;border:1px solid white;border-radius:7px;pointer-events:none';
    const verb = { click: 'Click', fill: 'Fill in', select: 'Choose', press: 'Press', upload: 'Upload', download: 'Download' };
    // One label says what will happen, with the value when there is one.
    const shown = typeof value === 'string' && value ? ' · ' + (value.length > 40 ? value.slice(0, 39) + '…' : value) : '';
    label.textContent = '🍞 ' + (verb[action] || 'Review') + shown;
    label.style.maxWidth = 'min(80vw, 420px)';
    label.style.overflow = 'hidden';
    label.style.textOverflow = 'ellipsis';
    label.style.whiteSpace = 'nowrap';
    if (pointer?.tag) pointer.tag.style.display = 'none';
    shadow.append(frame, label);
    (el.closest('dialog[open]') || document.documentElement).append(marker);
    // An inserted row or a transition can move a target without resizing
    // or scrolling it. Track just the pending control while it is visible.
    let animation, last, inView, checked = 0;
    const place = now => {
      if (!el.isConnected || !marker.isConnected) return clearMarker();
      animation = requestAnimationFrame(place);
      const box = el.getBoundingClientRect();
      if (last && last.x === box.x && last.y === box.y && last.width === box.width &&
          last.height === box.height && now - checked < 200) return;
      const visibleNow = visible(el) && unobstructed(el);
      checked = now;
      if (visibleNow !== inView) {
        marker.style.setProperty('display', visibleNow ? 'block' : 'none', 'important');
        if (ref && inView !== undefined) {
          chrome.runtime.sendMessage({ type: 'target', key: gate, ref, inView: visibleNow }).catch(() => {});
        }
        inView = visibleNow;
      }
      last = box;
      if (!inView) return;
      aim(el);
      Object.assign(frame.style, { left: box.x - 4 + 'px', top: box.y - 4 + 'px', width: box.width + 8 + 'px', height: box.height + 8 + 'px' });
      Object.assign(label.style, { left: Math.max(0, Math.min(box.x, innerWidth - 130)) + 'px',
        top: Math.max(0, Math.min(box.y < 45 ? box.bottom + 10 : box.y - 40, innerHeight - 33)) + 'px' });
    };
    cleanup = () => cancelAnimationFrame(animation);
    place(performance.now());
    return inView;
  }

  // A glow around the page and a status pill show while Noids works here.
  // Neither takes pointer events or appears in snapshots, so a click or key
  // on the page still reaches the page and still hands control back.
  function present(text) {
    if (!text) {
      presence?.remove();
      presence = null;
      hideCursor();
      return;
    }
    if (!presence) {
      presence = document.createElement('noids-presence');
      presence.setAttribute('aria-hidden', 'true');
      presence.style.cssText = 'all:initial!important;display:block!important;pointer-events:none!important;position:fixed!important;inset:0!important;z-index:2147483646!important';
      const shadow = presence.attachShadow({ mode: 'closed' });
      const style = document.createElement('style');
      style.textContent = ':host{all:initial}*{box-sizing:border-box;pointer-events:none}' +
        '.glow{position:fixed;inset:0;border-radius:10px;box-shadow:inset 0 0 0 3px #54cead,inset 0 0 26px 4px #54cead70;animation:breathe 2.4s ease-in-out infinite}' +
        '.pill{position:fixed;top:12px;left:50%;transform:translateX(-50%);display:flex;align-items:center;gap:8px;max-width:calc(100vw - 32px);' +
        'padding:7px 14px 7px 10px;border-radius:999px;background:#fff;color:#16302b;font:500 13px/1.3 system-ui,sans-serif;' +
        'box-shadow:0 0 0 1px #54cead99,0 6px 20px #0d3b3326;white-space:nowrap}' +
        '.pill b{font-weight:650}.pill small{color:#55706a;font-size:12px;overflow:hidden;text-overflow:ellipsis}' +
        '.dot{width:8px;height:8px;border-radius:50%;background:#2a9d86;animation:breathe 1.2s ease-in-out infinite}' +
        '@keyframes breathe{50%{opacity:.55}}@media (prefers-reduced-motion:reduce){.glow,.dot{animation:none}}';
      const glow = document.createElement('div');
      glow.className = 'glow';
      const pill = document.createElement('div');
      pill.className = 'pill';
      pill.append(document.createElement('span'), document.createElement('span'), document.createElement('b'), document.createElement('small'));
      pill.children[0].className = 'dot';
      pill.children[1].textContent = '🍞';
      shadow.append(style, glow, pill);
      presence.pill = pill;
    }
    const [title, detail] = String(text).slice(0, 160).split('\n');
    presence.pill.children[2].textContent = title;
    presence.pill.children[3].textContent = detail || '';
    if (!presence.isConnected) document.documentElement.append(presence);
  }

  function disable() {
    gate = observed = observedFocus = undefined;
    refs.clear();
    clearMarker();
    present('');
  }
  function intervene(event) {
    if (!gate || !event.isTrusted) return;
    const key = gate;
    disable();
    manual = true;
    chrome.runtime.sendMessage({ type: 'takeover', key }).catch(() => {});
  }
  for (const event of ['pointerdown', 'keydown', 'wheel', 'beforeinput', 'touchstart', 'click']) {
    window.addEventListener(event, intervene, { capture: true, passive: true });
  }
  window.addEventListener('pagehide', disable, true);

  function snapshot(tab_id, roots) {
    clearMarker();
    refs.clear();
    observed = location.href;
    observedFocus = activeControl();
    const elements = [];
    const parts = [];
    let size = 0, count = 0, truncated = false;
    const modal = roots.map(root => root.querySelector('dialog:modal')).find(Boolean);
    if (!document.body) return { error: 'stale' };
    const scopes = modal ? rootsFor(modal) : [document.body, ...roots.slice(1)];
    if (!scopes) return { error: 'private' };
    for (const root of scopes) {
      const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
      for (let node; (node = walker.nextNode());) {
        if (++count > 6000 || size >= 32000) { truncated = true; break; }
        const el = node.parentElement || root.host;
        if (!el || el.closest('script,style,template,noscript,input,textarea,select,[contenteditable],[data-private]') || !visible(el)) continue;
        const value = bounded(node.nodeValue, 2000);
        if (value) { parts.push(value); size += bytes.encode(value).length + 1; }
      }
    }
    for (const root of scopes) {
      for (const el of root.querySelectorAll(selector)) {
        if (elements.length === 128 || ++count > 9000) { truncated = true; break; }
        if (!visible(el) || sensitive(el) || el.closest('[data-private]') || el.parentElement?.closest('[contenteditable]')) continue;
        const ref = 'r-' + crypto.randomUUID();
        refs.set(ref, { el, mark: fingerprint(el) });
        elements.push({ ref, ...describe(el), focused: el === observedFocus });
      }
    }
    const unchanged = guardForms([...refs.values()].map(item => item.el));
    for (const item of refs.values()) item.unchanged = unchanged;
    return { result: { tab_id, url: location.origin, title: bounded(document.title), text: parts.join('\n'), elements, truncated } };
  }

  function unobstructed(el) {
    const box = el.getBoundingClientRect();
    const left = Math.max(box.left, 0), right = Math.min(box.right, innerWidth);
    const top = Math.max(box.top, 0), bottom = Math.min(box.bottom, innerHeight);
    if (left >= right || top >= bottom) return false;
    const x = (left + right) / 2, y = (top + bottom) / 2;
    let front = document.elementFromPoint(x, y);
    while (front?.shadowRoot) {
      const child = front.shadowRoot.elementFromPoint(x, y);
      if (!child || child === front) break;
      front = child;
    }
    return front === el || el.contains(front);
  }

  function inScope(destination) {
    try {
      const url = new URL(destination);
      return url.origin === location.origin && url.protocol === location.protocol && !url.username && !url.password;
    } catch { return false; }
  }
  function permitsClick(el) {
    const link = el.closest('a');
    const base = document.querySelector('base[target]')?.target || '_self';
    if (link && (link.hasAttribute('download') || !inScope(link.href) || (link.target || base).toLowerCase() !== '_self')) return false;
    if (el.form && (el.type === 'submit' || el.type === 'image')) {
      if (!inScope(el.hasAttribute('formaction') ? el.formAction : el.form.action) ||
          (el.formTarget || el.form.target || base).toLowerCase() !== '_self' || [...el.form.elements].some(sensitive)) return false;
    }
    return !el.matches('input[type=file],label') && !el.closest('label:has(input[type=file])');
  }
  async function download(el, key) {
    if (!el.matches('a[download]') || !inScope(el.href)) return { error: 'blocked' };
    const res = await fetch(el.href, { mode: 'same-origin', credentials: 'same-origin', redirect: 'error', signal: AbortSignal.timeout(10000) });
    if (!res.ok || !res.body || Number(res.headers.get('content-length')) > 2097152) return { error: 'blocked' };
    const reader = res.body.getReader();
    let data = '';
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      if (key !== gate || data.length + value.length > 2097152) {
        await reader.cancel();
        return { error: 'blocked' };
      }
      for (let i = 0; i < value.length; i += 8192) data += String.fromCharCode(...value.subarray(i, i + 8192));
    }
    const name = el.download.replace(/[^\w.-]/g, '_').slice(0, 120) || 'download.bin';
    return key === gate && data ? { result: { name, data: btoa(data) } } : { error: 'blocked' };
  }

  function fill(el, value) {
    if (el.matches('input:not([type]),input:is([type=text],[type=search],[type=url],[type=tel],[type=email],[type=number],[type=date],[type=time],[type=datetime-local]),textarea')) {
      if (el.readOnly) return false;
      const proto = el instanceof HTMLInputElement ? HTMLInputElement.prototype : HTMLTextAreaElement.prototype;
      Object.getOwnPropertyDescriptor(proto, 'value').set.call(el, value);
    } else if (el.isContentEditable && el.hasAttribute('contenteditable')) el.textContent = value;
    else return false;
    el.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data: value }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
    return (el.isContentEditable ? el.textContent : el.value) === value;
  }
  // A label and a raw value can point at different choices. Resolve and
  // set by identity in one turn, then check for immediate and delayed rejection.
  async function selectChoice(el, requested) {
    if (!(el instanceof HTMLSelectElement) || el.multiple || el.matches(':disabled')) return 'blocked';
    const matches = [...el.options].filter(item => item.value === requested || item.label === requested);
    if (matches.length !== 1) return 'blocked';
    const [option] = matches;
    if (option.matches(':disabled') || option.closest('[hidden],[aria-hidden=true],[aria-disabled=true]') ||
        getComputedStyle(option).display === 'none') return 'blocked';
    const { value, label } = option;
    el.selectedIndex = option.index;
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
    const accepted = () => el.isConnected && el.selectedOptions.length === 1 &&
      el.selectedOptions[0] === option && option.value === value && option.label === label;
    if (!accepted()) return 'uncertain';
    await new Promise(resolve => setTimeout(resolve, 200));
    return accepted() ? 'observed' : 'uncertain';
  }
  function scrollTarget(focused, horizontal) {
    const axis = horizontal ? 'overflowX' : 'overflowY';
    for (let el = focused; el; el = el.parentElement || el.getRootNode().host) {
      if (el.matches('dialog:modal')) return el;
      const overflow = horizontal ? el.scrollWidth > el.clientWidth : el.scrollHeight > el.clientHeight;
      if (overflow && ['auto', 'scroll'].includes(getComputedStyle(el)[axis])) return el;
    }
    return document.querySelector('dialog:modal') || document.scrollingElement;
  }
  function press(key) {
    const focused = activeControl();
    if (sensitive(focused)) return { error: 'private' };
    if (focused !== observedFocus) return { error: 'stale' };
    if (['PageDown', 'PageUp', 'Home', 'End', 'ArrowDown', 'ArrowUp', 'ArrowLeft', 'ArrowRight'].includes(key)) {
      const horizontal = key === 'ArrowLeft' || key === 'ArrowRight';
      const target = scrollTarget(focused, horizontal);
      if (!target) return { error: 'blocked' };
      const amount = key.startsWith('Page') ? target.clientHeight * 0.85 : 48;
      const delta = /Up$|Left$/.test(key) ? -amount : amount;
      if (horizontal) target.scrollBy({ left: delta, behavior: 'instant' });
      else {
        const top = key === 'Home' ? 0 : key === 'End' ? target.scrollHeight : target.scrollTop + delta;
        target.scrollTo({ top, behavior: 'instant' });
      }
    } else if (key === 'Escape' && document.querySelector('dialog:modal')) document.querySelector('dialog:modal').close();
    else if (key === 'Tab') {
      const focusable = [...refs.values()].map(item => item.el).filter(el => el.tabIndex >= 0 && !el.disabled && visible(el) && !sensitive(el));
      const next = focusable[focusable.indexOf(focused) + 1];
      if (!next) return { error: 'blocked' };
      next.focus();
    } else if (['Enter', 'Space'].includes(key) && [...refs.values()].some(item => item.el === focused && item.mark === fingerprint(focused) && item.unchanged(focused)) && permitsClick(focused)) {
      if (!unobstructed(focused)) return { error: 'stale' };
      focused.click();
    } else return { error: 'blocked' };
    return { acted: true };
  }

  // Types a saved sign-in into this page's visible sign-in form and submits
  // it. Only on HTTPS, on the saved site or one of its subdomains, and only
  // into a form that posts to this same origin. The password stays in this
  // document; nothing about it is returned.
  function signIn(saved) {
    if (!saved || typeof saved.site !== 'string' || typeof saved.username !== 'string' || typeof saved.password !== 'string') return { error: 'signin' };
    const host = location.hostname.toLowerCase().replace(/\.$/, '');
    if (location.protocol !== 'https:' || !saved.site || host !== saved.site && !host.endsWith('.' + saved.site)) return { error: 'signin' };
    const usable = el => visible(el) && !el.disabled && !el.readOnly && !el.closest('[data-private]');
    const inputs = [...document.querySelectorAll('input')].filter(usable);
    const passwords = inputs.filter(el => el.type === 'password' && !/new-password/i.test(el.autocomplete));
    // Two password fields mean a sign-up or a change of password, not a sign-in.
    if (passwords.length > 1) return { error: 'blocked' };
    const password = passwords[0];
    const form = password?.form;
    const named = el => /username|email|login|user[-_ ]?id|account/i.test([el.autocomplete, el.name, el.id, el.getAttribute('aria-label'), el.placeholder].join(' '));
    const textual = el => el.matches('input:not([type]),input:is([type=text],[type=email],[type=tel])');
    const candidates = inputs.filter(el => textual(el) && (!password || el.form === form) &&
      (!password || el.compareDocumentPosition(password) & Node.DOCUMENT_POSITION_FOLLOWING));
    const user = candidates.find(el => /\b(username|email)\b/i.test(el.autocomplete)) || candidates.filter(named).at(-1) ||
      (password ? candidates.at(-1) : undefined);
    if (!password && !user) return { error: 'blocked' };
    const target = (password || user).form;
    const base = document.querySelector('base[target]')?.target || '_self';
    if (target && (!inScope(target.action) || (target.target || base).toLowerCase() !== '_self')) return { error: 'blocked' };
    const put = (el, value) => {
      const proto = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value');
      el.focus();
      proto.set.call(el, value);
      el.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText' }));
      el.dispatchEvent(new Event('change', { bubbles: true }));
      return el.value === value;
    };
    if (user && saved.username && !put(user, saved.username)) return { error: 'uncertain' };
    if (password && !put(password, saved.password)) return { error: 'uncertain' };
    // Submit the way a person would: the form's own submit button, else the form.
    const submit = target && [...target.querySelectorAll('button:not([type]),button[type=submit],input[type=submit]')].find(el => visible(el) && !el.disabled);
    if (submit) {
      if (submit.hasAttribute('formaction') && !inScope(submit.formAction)) return { error: 'blocked' };
      submit.click();
    } else if (target) target.requestSubmit();
    return { acted: true };
  }

  globalThis.noidsPage = async ({ op, key, site, params = {}, expires }) => {
    if (op === 'off') { disable(); return { ok: true }; }
    if (!Number.isFinite(expires) || Date.now() >= expires) return { error: 'timeout' };
    if (site !== location.origin || location.username || location.password) return { error: 'scope' };
    if (op === 'arm') {
      if (manual && !params.resume) return { error: 'paused' };
      disable();
      manual = false;
      gate = key;
      return { ok: true };
    }
    if (!gate || key !== gate) return { error: 'paused' };
    if (op === 'clear') { clearMarker(); return { ok: true }; }
    if (op === 'presence') { present(params.text); return { ok: true }; }
    if (op === 'captured') { restoreLayers(); return { ok: true }; }
    // A sign-in page is private by design, so it is not read first: the
    // approved sign-in checks the site itself.
    if (op === 'sign_in') {
      refs.clear();
      observed = undefined;
      return signIn(params.credential);
    }
    const roots = rootsFor(document);
    if (privatePage(roots, op === 'capture')) return { error: 'private' };
    if (op === 'snapshot') return snapshot(params.tab_id, roots);
    if (!observed || observed !== location.href) return { error: 'stale' };
    if (op === 'capture') {
      if (document.visibilityState !== 'visible') return { error: 'private' };
      // Keep Noids' own glow out of the picture it sends to the model until the
      // worker says the capture is taken; a timer covers a lost message.
      const layers = [presence, pointer].filter(Boolean);
      for (const layer of layers) layer.style.setProperty('display', 'none', 'important');
      clearTimeout(restoreLayers.timer);
      restoreLayers.layers = layers;
      restoreLayers.timer = setTimeout(restoreLayers, 5000);
      return { ok: true };
    }
    if (op === 'navigate') {
      if (!inScope(params.url)) return { error: 'scope' };
      refs.clear();
      observed = undefined;
      location.assign(params.url);
      return { acted: true };
    }
    if (op === 'press') {
      const result = press(params.key);
      refs.clear();
      observed = undefined;
      return result;
    }
    const item = refs.get(params.ref), el = item?.el;
    if (!el || !visible(el) || el.matches(':disabled,[aria-disabled=true]') || item.mark !== fingerprint(el) || !item.unchanged(el)) return { error: 'stale' };
    if (sensitive(el)) return { error: 'private' };
    if (op === 'highlight' || op === 'reveal') {
      if (op === 'reveal') {
        el.scrollIntoView({ behavior: 'instant', block: 'center', inline: 'nearest' });
        if (key !== gate || !visible(el) || item.mark !== fingerprint(el) || !item.unchanged(el)) return { error: 'stale' };
      }
      return { ok: true, inView: highlight(el, params.action, params.ref, params.value) };
    }
    refs.clear();
    observed = undefined;
    highlight(el, op);
    el.scrollIntoView({ behavior: 'instant', block: 'nearest', inline: 'nearest' });
    if (key !== gate || !visible(el) || !unobstructed(el) || item.mark !== fingerprint(el) || !item.unchanged(el)) return { error: 'stale' };
    if (Date.now() >= expires) return { error: 'timeout' };
    if (op === 'download') return download(el, key);
    aim(el);
    if (['click', 'fill', 'select', 'upload'].includes(op)) press();
    if (op === 'click') {
      if (!permitsClick(el)) return { error: 'blocked' };
      el.click();
    } else if (op === 'fill') {
      const value = params.value ?? '';
      if (!fill(el, value)) return { error: 'uncertain' };
      await new Promise(resolve => setTimeout(resolve, 200));
      if (!el.isConnected || (el.isContentEditable ? el.textContent : el.value) !== value) return { error: 'uncertain' };
    } else if (op === 'select') {
      const status = await selectChoice(el, params.value);
      if (status !== 'observed') return { error: status === 'blocked' ? 'choice' : status };
    } else if (op === 'upload' && el.matches('input[type=file]')) {
      const transfer = new DataTransfer();
      transfer.items.add(new File([Uint8Array.from(atob(params.data), c => c.charCodeAt(0))], params.name));
      el.files = transfer.files;
      el.dispatchEvent(new Event('input', { bubbles: true }));
      el.dispatchEvent(new Event('change', { bubbles: true }));
      await new Promise(resolve => setTimeout(resolve, 200));
      if (!el.isConnected || el.files?.length !== 1 || el.files[0] !== transfer.files[0]) return { error: 'uncertain' };
    } else return { error: 'blocked' };
    return key === gate ? { acted: true } : { error: 'uncertain' };
  };
})();
