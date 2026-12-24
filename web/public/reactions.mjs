import { element } from './text.mjs';
import { noidIcon } from './noid.mjs';

// Reactions are saved as emoji and shown as noids: one bold shape, two eyes.
const faces = {
  '👍': ['#e8960c', 'idle', '8 48!, 26 46!, 38 30, 42 8, 56 6, 62 20, 58 40!, 84 40, 93 50, 88 84, 76 93, 34 92!, 8 90! / ~ 27 50!, 27 88! / @ 48 62, 72 62'],
  '❤️': ['#e0303a', 'idle', '50 92!, 14 57, 6 31, 27 11, 50 28!, 73 11, 94 31, 86 57 / @ 35 42, 65 42'],
  '😂': ['#e8960c', 'happy', 'o 50 50 44 44 / ~ 28 62!, 72 62!, 64 78, 50 83, 36 78, 28 62! / @ 34 40, 66 40'],
  '😮': ['#8447e0', 'idle', 'o 50 50 43 45 / ~ o 50 74 8 10 / @ 33 42, 67 42'],
  '😢': ['#0f8fc0', 'upset', '50 4!, 68 34, 82 62, 72 86, 50 94, 28 86, 18 62, 32 34 / ~ 40 82, 50 76, 60 82 / @ 38 60, 62 60'],
  '🎉': ['#e0337f', 'happy', '50 2!, 88 82, 70 93, 50 95, 30 93, 12 82 / o 50 9 9 8 / ~ 37 32, 64 40 / ~ 20 72, 50 80, 80 72 / @ 39 57, 61 57'],
  '🙌': ['#ee5a24', 'happy', '30 94!, 24 56, 6 24, 14 10, 26 18, 38 46!, 62 46!, 74 18, 86 10, 94 24, 76 56, 70 94! / @ 39 66, 61 66'],
  '👋': ['#129a50', 'idle', '26 60, 8 44, 14 34, 28 42!, 22 14, 32 8, 42 36!, 44 6, 56 5, 57 36!, 66 9, 77 13, 71 40!, 82 26, 92 32, 80 70, 62 92, 40 90 / @ 42 60, 63 60'],
};
export function reactionFace(emoji) {
  const [color, mood, points] = faces[emoji];
  return noidIcon({ color, points }, { mood });
}
// Reactions sit at the bottom right of their message, whoever wrote it.
export function showReaction(article, chip) {
  let holder = article.querySelector(':scope > .message-reactions');
  if (!holder) {
    holder = element('div', undefined, 'message-reactions');
    const words = article.querySelector(':scope > .response-content'), tools = article.querySelector(':scope > .response-tools');
    if (words) words.after(holder); else if (tools) tools.before(holder); else article.append(holder);
  }
  holder.append(chip);
}

const kinds = {
  silent: ['', 'subtle', 'Acknowledged.', ''],
  ...Object.fromEntries(['👍','❤️','😂','😮','😢','🎉'].map(emoji => [emoji, [emoji, 'subtle', emoji, 'Bag of Noids reacted with ' + emoji]])),
  appreciation: ['❤️', 'subtle', "You're welcome.", 'Acknowledged with a heart'],
  laughter: ['😂', 'subtle', 'Haha!', 'Acknowledged with laughter'],
  praise: ['🙌', 'subtle', 'Thanks for the kind words.', 'Acknowledged with raised hands'],
  farewell: ['👋', 'subtle', 'Take care!', 'Acknowledged with a farewell wave'],
  greeting: ['👋', 'expressive', 'Hello!', 'Acknowledged with a greeting wave'],
};
export function reactionPreference(value) {
  const key = 'hot-cross-buns.web.reactions.v1';
  if (['off', 'subtle', 'expressive'].includes(value)) {
    try { window.localStorage.setItem(key, value); } catch { /* keep the choice for this page when storage is blocked. */ }
    return value;
  }
  try { const saved = window.localStorage.getItem(key); return ['off', 'subtle', 'expressive'].includes(saved) ? saved : 'subtle'; }
  catch { return 'subtle'; }
}
export function reactionFor(turn, conversation, mode = 'subtle') {
  const reaction = turn.reaction, expected = kinds[reaction?.kind];
  if (mode === 'off' && reaction?.kind !== 'silent' || !expected || !conversation || !turn.id || turn.state !== 'answered' || !turn.response || turn.issue || turn.task_chat || turn.input_ids?.length || turn.reply_to_update_id ||
      reaction.version !== 1 || reaction.conversation_id !== conversation || reaction.turn_id !== turn.id || !Number.isSafeInteger(reaction.revision) || reaction.revision <= 0 || turn.revision !== reaction.revision ||
      reaction.emoji !== expected[0] || reaction.level !== expected[1] || turn.response !== expected[2] || mode !== 'expressive' && reaction.level === 'expressive') return null;
  return { emoji: expected[0], label: expected[3], ...(reaction.kind === 'silent' ? { silent: true } : {}) };
}
export function reactionChip(reaction) {
  const chip = element('span', undefined, 'reaction-chip');
  chip.append(reactionFace(reaction.emoji)); chip.dataset.emoji = reaction.emoji;
  chip.setAttribute('role', 'img'); chip.setAttribute('aria-label', reaction.label + ' · conversational only');
  chip.title = 'Conversational acknowledgement; not approval or task completion.';
  return chip;
}
