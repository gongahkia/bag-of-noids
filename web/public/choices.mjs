import { answerText, parseAsk, pickedAnswers } from './ask.mjs';
import { card } from './card.mjs';
import { noidIcon } from './noid.mjs';
import { element } from './text.mjs';

// A question with answers to tap, on the shared card (card.mjs). Every answer is a
// noid of its own, dozing until it's picked. A tap only sends an ordinary message,
// so it never counts as an approval. Listed in docs/NOIDS.md.
const ASKER = { color: '#8447e0', points: '14 40!, 14 26, 28 8, 50 4, 74 9, 88 28, 86 48, 74 60, 62 66!, 62 74!, 40 74!, 40 54, 56 46, 62 36, 58 28, 50 26, 42 30, 40 40! / o 51 89 12 9 / @ 36 17, 62 17' }; // a question mark
const FACES = [['drop', '#0f8fc0'], ['flower', '#e0337f'], ['bean', '#129a50'], ['star', '#e8960c'], ['jelly', '#2456e6'], ['mushroom', '#ee5a24']];
const face = (index, mood) => noidIcon({ line: FACES[index][0], color: FACES[index][1] }, { mood });

// send(text) resolves to whether the answer went; type() goes to the message box.
// reply is what the person said next, once they have.
export function questionCard(source, { reply, send, type } = {}) {
  const ask = parseAsk(source); if (!ask) return;
  const done = reply !== undefined, picked = new Set(done ? pickedAnswers(ask, reply) : []), list = element('div', undefined, 'ask-answers');
  let busy = done;
  const rows = ask.options.map((text, index) => {
    const row = element('button', undefined, 'ask-answer'); row.type = 'button';
    row.append(face(index, 'sleeping'), element('span', text)); row.style.setProperty('--noid', FACES[index][1]);
    row.addEventListener('click', () => {
      if (busy) return;
      if (!ask.many) { picked.add(text); void answer(); return; }
      if (!picked.delete(text)) picked.add(text);
      draw();
    });
    list.append(row); return row;
  });
  const go = element('button', 'Send', 'secondary'), other = element('button', 'Something else', 'quiet'), more = element('div', undefined, 'info-card-actions');
  go.type = other.type = 'button'; go.addEventListener('click', () => void answer()); other.addEventListener('click', () => type?.());
  if (ask.many) more.append(go);
  more.append(other);
  function draw() {
    for (const [index, row] of rows.entries()) {
      const on = picked.has(ask.options[index]);
      if (row.getAttribute('aria-pressed') !== String(on)) row.firstElementChild.replaceWith(face(index, on ? 'idle' : 'sleeping'));
      row.setAttribute('aria-pressed', String(on)); row.disabled = busy;
    }
    go.disabled = busy || !picked.size; other.disabled = busy; more.hidden = done;
  }
  async function answer() {
    busy = true; draw();
    if (await send?.(answerText(ask.options.filter(text => picked.has(text))))) return;
    busy = false; if (!ask.many) picked.clear();
    draw();
  }
  const extra = element('div'); extra.append(list, more); draw();
  const node = card({ title: ask.question, extra, kind: 'question' }, { tag: 'section' }), title = node.querySelector('.info-card-title');
  title.id = 'ask-' + Math.random().toString(36).slice(2, 10); list.setAttribute('role', 'group'); list.setAttribute('aria-labelledby', title.id);
  const asker = noidIcon(ASKER, { mood: done ? 'sleeping' : 'idle' }); asker.classList.add('card-noid'); node.prepend(asker);
  node.classList.toggle('answered', done);
  return node;
}

// Turns the questions in a drawn chat into cards. One is still open while nothing
// has been said after it; sent holds answers given but not in the chat yet.
export function drawQuestions(nodes, { sent, send, type }) {
  let reply, open = true;
  for (const node of [...nodes].reverse()) {
    if (node.matches?.('.turn.user')) { reply = (node.querySelector('.response-content') || node).textContent.trim(); open = false; continue; }
    const asks = [...node.querySelectorAll?.('.ask') || []];
    for (const at of asks.reverse()) {
      const id = node.dataset.messageId || '', drawn = questionCard(at.dataset.source, { reply: open ? sent?.get(id) : reply ?? '', type,
        send: async text => { const went = await send(text, node); if (went && id) sent?.set(id, text); return went; } });
      if (drawn) { at.replaceWith(drawn); if (open) { open = false; reply = ''; } }
    }
  }
}
