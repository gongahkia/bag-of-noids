// Lets a chat reply put a follow-up card away, or say yes to a question the
// noid asked by itself. The cards on screen are kept in
// cards-shown.json, which the noid is shown with a message in the main chat;
// it notes the one a reply answered in card-answers.jsonl (Go
// followup_cards.go), and that is done if it is still open. A yes sent from a
// phone does nothing: setup is changed on the laptop.
import { mkdir, readFile, rename, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';

export async function showCards(root, items, { phone = false } = {}) {
  if (!root) return;
  await mkdir(root, { recursive: true, mode: 0o700 });
  const file = join(root, 'cards-shown.json'), temporary = file + '.' + process.pid + '.tmp';
  await writeFile(temporary, JSON.stringify({ version: 1, cards: items.map(item => ({ id: item.id, section: item.section, title: item.say || item.title,
    ...(item.say ? item.action ? phone ? { laptop_only: true } : { yes: true } : { yes: true, work: true } : item.action?.label ? { button: item.action.label } : {}) })) }), { mode: 0o600 });
  await rename(temporary, file);
}

export async function heedCardAnswers(root, raised) {
  if (!root) return;
  const file = join(root, 'card-answers.jsonl'), taken = file + '.taken';
  try { await rename(file, taken); } catch { return; } // nothing answered
  const lines = (await readFile(taken, 'utf8')).split('\n');
  await rm(taken, { force: true });
  for (const line of lines) {
    let value; try { value = JSON.parse(line); } catch { continue; }
    if (typeof value?.id !== 'string') continue;
    if (value.answer === 'later') await raised.dismiss([value.id]); else if (value.answer === 'dismiss') await raised.drop(value.id); else if (value.answer === 'accept') await raised.accept(value.id);
  }
}
