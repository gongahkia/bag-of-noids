// A band of light that sweeps once across text just copied, over a faint glow
// that fades: the confirmation Rex shows on copy, with the timing and angle of
// PicoVim's version. It is drawn over the page and changes nothing in it.
export const LIFETIME = 550, LEAN = .35, MOST_ROWS = 400;
const INK = '41 40 36';

// The band's path along its axis, which leans from level: from before the text
// to past it. The text's box is measured from its top left corner.
export function band(width, height) {
  const half = Math.min(110, Math.max(28, width * .2)), length = width * Math.cos(LEAN) + height * Math.sin(LEAN);
  return { half, from: -2 * half, to: length };
}

const seen = (rect, view) => rect.width >= 1 && rect.height >= 1 && rect.bottom > 0 && rect.right > 0 && rect.top < view.innerHeight && rect.left < view.innerWidth;

// The rows a range covers: only its text, not the boxes round it, and only what
// is on screen and not under something else.
function rowsOf(range) {
  const root = range.commonAncestorContainer, doc = root.ownerDocument, view = doc.defaultView, rows = [];
  const walker = doc.createTreeWalker(root, 4), part = doc.createRange();
  for (let node = root.nodeType === 3 ? root : walker.nextNode(); node && rows.length < MOST_ROWS; node = root.nodeType === 3 ? undefined : walker.nextNode()) {
    if (!range.intersectsNode(node) || !node.data.trim()) continue;
    part.setStart(node, node === range.startContainer ? range.startOffset : 0);
    part.setEnd(node, node === range.endContainer ? range.endOffset : node.length);
    for (const rect of part.getClientRects()) {
      if (!seen(rect, view)) continue;
      const hit = doc.elementFromPoint((Math.max(0, rect.left) + Math.min(view.innerWidth, rect.right)) / 2, (Math.max(0, rect.top) + Math.min(view.innerHeight, rect.bottom)) / 2);
      if (hit && !hit.contains(node) && !node.parentElement.contains(hit)) continue;
      rows.push(rect);
    }
  }
  return rows;
}

// Browsers do not say where the text of a field is, so a copy of the field is
// laid out in the same place, unseen, and measured.
const COPIED = ['boxSizing', 'borderStyle', 'borderWidth', 'padding', 'font', 'letterSpacing', 'wordSpacing', 'lineHeight', 'textAlign', 'textIndent', 'textTransform', 'tabSize', 'direction'];
function rowsInField(field) {
  const { selectionStart: from, selectionEnd: to } = field;
  const doc = field.ownerDocument, view = doc.defaultView, box = field.getBoundingClientRect(), style = view.getComputedStyle(field), copy = doc.createElement('div');
  for (const name of COPIED) copy.style[name] = style[name];
  const area = field.localName === 'textarea';
  Object.assign(copy.style, { position: 'fixed', left: box.left + 'px', top: box.top + 'px', width: box.width + 'px', height: box.height + 'px', visibility: 'hidden', pointerEvents: 'none', overflow: 'hidden', margin: '0', whiteSpace: area ? 'pre-wrap' : 'pre', overflowWrap: 'break-word' });
  copy.textContent = field.value + '\n';
  (field.closest('dialog') || doc.body).append(copy);
  copy.scrollTop = field.scrollTop; copy.scrollLeft = field.scrollLeft;
  const range = doc.createRange(); range.setStart(copy.firstChild, from); range.setEnd(copy.firstChild, to);
  // A one-line field centres its text.
  const all = doc.createRange(); all.selectNodeContents(copy);
  const line = all.getClientRects()[0], shift = area || !line ? 0 : box.top + box.height / 2 - (line.top + line.height / 2);
  const rows = [...range.getClientRects()].map(rect => {
    const left = Math.max(rect.left, box.left), top = Math.max(rect.top + shift, box.top);
    return new view.DOMRect(left, top, Math.min(rect.right, box.right) - left, Math.min(rect.bottom + shift, box.bottom) - top);
  }).filter(rect => seen(rect, view));
  copy.remove();
  return rows;
}

let current;
function draw(rows, doc, within) {
  current?.();
  const view = doc.defaultView;
  if (!rows.length || doc.documentElement.hasAttribute('data-still-copy') || view.matchMedia?.('(prefers-reduced-motion: reduce)').matches) return;
  const left = Math.min(...rows.map(r => r.left)), top = Math.min(...rows.map(r => r.top)), width = Math.max(...rows.map(r => r.right)) - left, height = Math.max(...rows.map(r => r.bottom)) - top;
  const { half, from, to } = band(width, height), make = () => doc.createElement('div'), layer = make(), glow = make(), sheen = make(), light = make();
  layer.className = 'copy-shine'; layer.setAttribute('aria-hidden', 'true');
  const path = rows.map(r => `M${(r.left - left).toFixed(1)} ${(r.top - top).toFixed(1)}h${r.width.toFixed(1)}v${r.height.toFixed(1)}h${(-r.width).toFixed(1)}z`).join('');
  // The wash and the light are drawn straight onto the page, each on its own, so
  // the light can blend with it: paper brightens and the letters stay dark.
  layer.style.display = 'contents';
  for (const part of [glow, sheen]) Object.assign(part.style, { position: 'fixed', left: left + 'px', top: top + 'px', width: width + 'px', height: height + 'px', pointerEvents: 'none', zIndex: '2147483647', clipPath: `path("${path}")` });
  glow.style.background = `rgb(${INK} / .2)`; sheen.style.mixBlendMode = 'overlay';
  // Long enough across to reach every corner once it leans.
  const above = width * Math.sin(LEAN) + 2, across = above + height * Math.cos(LEAN) + 2;
  Object.assign(light.style, { position: 'absolute', left: '0', top: '0', width: 2 * half + 'px', height: across + 'px', transformOrigin: '0 0', background: 'linear-gradient(90deg, rgb(255 255 255 / 0), #fff 40% 60%, rgb(255 255 255 / 0))' });
  sheen.append(light); layer.append(glow, sheen);
  // An open dialog is drawn above the rest of the page, so it goes inside.
  (within?.closest?.('dialog[open]') || doc.body).append(layer);
  const placed = glow.getBoundingClientRect();
  for (const part of [glow, sheen]) { part.style.left = 2 * left - placed.left + 'px'; part.style.top = 2 * top - placed.top + 'px'; }
  const at = along => `rotate(${LEAN}rad) translate(${along}px, ${-above}px)`;
  glow.animate([{ opacity: 1 }, { opacity: 0 }], { duration: LIFETIME, fill: 'forwards' });
  const sweep = light.animate([{ transform: at(from) }, { transform: at(to) }], { duration: LIFETIME, easing: 'cubic-bezier(.333, 0, .667, 1)', fill: 'forwards' });
  const end = () => { if (current !== end) return; current = undefined; layer.remove(); doc.removeEventListener('scroll', end, true); };
  current = end;
  sweep.finished.then(end, end);
  // The text moved from under it.
  doc.addEventListener('scroll', end, true);
}

// For buttons that copy: the shine crosses the text they copied.
export function shineOver(node) {
  try {
    const doc = node?.ownerDocument;
    if (!node?.isConnected || !doc?.defaultView?.Element?.prototype.animate) return;
    const range = doc.createRange(); range.selectNodeContents(node);
    draw(rowsOf(range), doc, node);
  } catch {} // never the reason a copy fails
}

export function shineOnCopy(doc = document) {
  doc.addEventListener('copy', () => {
    try {
      const field = doc.activeElement;
      if (field?.matches?.('textarea, input') && field.selectionEnd > field.selectionStart) return draw(rowsInField(field), doc, field);
      const selection = doc.getSelection();
      if (!selection?.rangeCount || selection.isCollapsed) return;
      const range = selection.getRangeAt(0), at = range.commonAncestorContainer;
      draw(rowsOf(range), doc, at.nodeType === 1 ? at : at.parentElement);
    } catch {}
  });
}
