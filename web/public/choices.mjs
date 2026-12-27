import { answerText, parseAsk, pickedAnswers } from './ask.mjs';
import { card } from './card.mjs';
import { icon } from './icons.mjs';
import { noidIcon } from './noid.mjs';
import { element } from './text.mjs';

// A question with answers to tap, on the shared card (card.mjs). Every answer is a
// noid of its own, dozing until it's picked: one of these six until its own is drawn
// (answer_noids.go). A tap only sends an ordinary message, so it never counts as an approval. Listed in docs/NOIDS.md.
const ASKER = { color: '#8447e0', points: '14 40!, 14 26, 28 8, 50 4, 74 9, 88 28, 86 48, 74 60, 62 66!, 62 74!, 40 74!, 40 54, 56 46, 62 36, 58 28, 50 26, 42 30, 40 40! / o 51 89 12 9 / @ 36 17, 62 17' }; // a question mark
const FACES = [['drop', '#0f8fc0'], ['flower', '#e0337f'], ['bean', '#129a50'], ['star', '#e8960c'], ['jelly', '#2456e6'], ['mushroom', '#ee5a24']];
const OTHER = { line: 'wisp', color: '#3a3848' };

// send(text) resolves to whether the answer went. reply is what the person said next,
// once they have. kept holds what is picked and typed, so drawing the chat again loses
// nothing. looks(source, fresh, show) gives noids drawn for these answers, now or later.
export function questionCard(source, { reply, send, looks, kept = {} } = {}) {
  const ask = parseAsk(source); if (!ask) return;
  const done = reply !== undefined, picked = done ? new Set(pickedAnswers(ask, reply)) : kept.picked ||= new Set(), list = element('div', undefined, 'ask-answers');
  const faces = FACES.map(([line, color]) => ({ line, color }));
  let busy = done;
  const rows = ask.options.map((text, index) => {
    const row = element('button', undefined, 'ask-answer'); row.type = 'button'; row.append(element('i'), element('span', text));
    row.addEventListener('click', () => {
      if (busy) return;
      if (!ask.many) { picked.add(text); void answer([text]); return; }
      if (!picked.delete(text)) picked.add(text);
      draw();
    });
    list.append(row); return row;
  });
  const go = element('button', 'Send', 'secondary'), more = element('div', undefined, 'info-card-actions');
  go.type = 'button'; go.addEventListener('click', () => void answer()); more.append(go); more.hidden = done || !ask.many;
  // "Something else" turns into a pill to type in.
  const other = element('button', undefined, 'ask-answer'), typing = element('form', undefined, 'ask-answer ask-typing'), field = element('input'), arrow = element('button', undefined, 'ask-send');
  other.type = 'button'; other.append(noidIcon(OTHER, { mood: 'sleeping' }), element('span', 'Something else'));
  field.type = 'text'; field.maxLength = 2000; field.autocomplete = 'off'; field.enterKeyHint = 'send'; field.placeholder = 'Type your answer'; field.setAttribute('aria-label', 'Type your answer'); field.value = kept.typed || '';
  arrow.type = 'submit'; arrow.title = 'Send'; arrow.setAttribute('aria-label', 'Send your answer'); arrow.append(icon('arrow-up')); arrow.hidden = ask.many;
  typing.style.setProperty('--noid', OTHER.color); typing.append(noidIcon(OTHER), field, arrow);
  const open = value => { kept.typing = value; other.hidden = done || value; typing.hidden = done || !value; };
  other.addEventListener('click', () => { if (busy) return; open(true); draw(); field.focus(); });
  field.addEventListener('input', () => { kept.typed = field.value; draw(); });
  field.addEventListener('keydown', event => { if (event.key !== 'Escape') return; event.preventDefault(); event.stopPropagation(); field.value = kept.typed = ''; open(false); draw(); other.focus(); });
  typing.addEventListener('submit', event => { event.preventDefault(); if (!busy && field.value.trim()) void answer(); });
  open(!!kept.typing); list.append(other, typing);
  function draw() {
    for (const [index, row] of rows.entries()) {
      const on = picked.has(ask.options[index]), look = faces[index], key = [on, look.line, look.points].join();
      if (row.dataset.face !== key) { row.firstElementChild.replaceWith(noidIcon(look, { mood: on ? 'idle' : 'sleeping' })); row.dataset.face = key; row.style.setProperty('--noid', look.color); }
      row.setAttribute('aria-pressed', String(on)); row.disabled = busy;
    }
    const typed = kept.typing && field.value.trim();
    other.disabled = field.disabled = busy; arrow.disabled = busy || !typed; go.disabled = busy || !picked.size && !typed;
  }
  async function answer(only) {
    const typed = kept.typing && field.value.trim();
    busy = true; draw();
    if (await send?.(answerText(only || [...ask.options.filter(text => ask.many && picked.has(text)), ...typed ? [typed] : []]))) return;
    busy = false; if (!ask.many) picked.clear();
    draw();
  }
  function dress(noids, arrived) {
    for (const [index, look] of noids.entries()) if (look && rows[index]) faces[index] = look;
    draw(); if (arrived) for (const row of rows) row.classList.add('arrived');
  }
  const extra = element('div'); extra.append(list, more); draw();
  const now = looks?.(source, !done, noids => dress(noids, true)); if (now) dress(now);
  const node = card({ title: ask.question, extra, kind: 'question' }, { tag: 'section' }), title = node.querySelector('.info-card-title');
  title.id = 'ask-' + Math.random().toString(36).slice(2, 10); list.setAttribute('role', 'group'); list.setAttribute('aria-labelledby', title.id);
  const asker = noidIcon(ASKER, { mood: done ? 'sleeping' : 'idle' }); asker.classList.add('card-noid'); node.prepend(asker);
  node.classList.toggle('answered', done);
  return node;
}

// Turns the questions in a drawn chat into cards. One is still open while nothing
// has been said after it; sent holds answers given but not in the chat yet.
export function drawQuestions(nodes, { sent, kept, send, looks }) {
  let reply, open = true;
  const using = document.activeElement?.closest?.('.ask-typing') && document.activeElement, caret = using?.selectionStart;
  for (const node of [...nodes].reverse()) {
    if (node.matches?.('.turn.user')) { reply = (node.querySelector('.response-content') || node).textContent.trim(); open = false; continue; }
    const asks = [...node.querySelectorAll?.('.ask') || []];
    for (const at of asks.reverse()) {
      const id = node.dataset.messageId || '', given = open ? sent?.get(id) : reply ?? '';
      if (open && kept && !kept.has(id)) { kept.clear(); kept.set(id, {}); } // only the newest question is ever open
      const drawn = questionCard(at.dataset.source, { reply: given, looks, kept: open ? kept?.get(id) : undefined,
        send: async text => { const went = await send(text, node); if (went && id) sent?.set(id, text); return went; } });
      if (!drawn) continue;
      at.replaceWith(drawn);
      // drawing the chat again while someone types keeps them typing.
      if (open && using && given === undefined) requestAnimationFrame(() => { const field = drawn.querySelector('.ask-typing input'); if (field?.isConnected && !using.isConnected) { field.focus({ preventScroll: true }); field.setSelectionRange(caret, caret); } });
      if (open) { open = false; reply = ''; }
    }
  }
}
