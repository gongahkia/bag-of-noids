import { hasAsk } from './ask.mjs';

export function transcriptItems(messages, talks, updates, quiet = []) {
  const time = value => Math.max(0, Date.parse(value) || 0);
  let lastMessageTime = 0;
  const orderedMessages = messages.map(value => {
    // The retained welcome is appended to preserve backend approval indexes.
    if (value.introduction) return { type: 'message', value, at: time(value.created_at) };
    lastMessageTime = Math.max(lastMessageTime, time(value.created_at), time(value.activity?.started_at));
    return { type: 'message', value, at: lastMessageTime };
  });
  return [
    ...orderedMessages,
    ...talks.map(value => ({ type: 'talk', value, at: time(value.created_at) })),
    ...updates.map(value => ({ type: 'update', value, at: time(value.created_at) })),
    ...quiet.map(value => ({ type: 'quiet', value, at: time(value.at) })),
  ].sort((a, b) => a.at - b.at);
}

// The end of the chat as plain turns, and a key for its newest reply. The key
// is empty while the last word is the person's or something is being worked on.
export function lastExchange(state, most = 6) {
  const turns = [];
  for (const { type, value } of transcriptItems(state?.messages || [], state?.dialogue || [], [])) {
    if (type === 'message' && value.text && ['You', 'Bag of Noids'].includes(value.role)) turns.push({ role: value.role === 'You' ? 'person' : 'assistant', text: value.text, key: [value.created_at, value.request_id, value.text.length].join(':') });
    if (type !== 'talk') continue;
    const peer = (state.peers || []).find(item => item.conversation_id === value.task_chat && item.turn_id === value.id);
    const answer = ['answered', 'clarification'].includes(value.state) ? value.response : value.task_result || peer?.state === 'completed' && peer.summary;
    turns.push({ role: 'person', text: value.text });
    if (answer) turns.push({ role: 'assistant', text: answer, key: value.id });
  }
  const last = turns.at(-1), busy = state?.running || state?.working || state?.approval || state?.needsApproval;
  return { key: !busy && last?.role === 'assistant' && turns.length > 1 && !hasAsk(last.text) ? last.key : '', turns: turns.slice(-most).map(({ role, text }) => ({ role, text: text.length > 4000 ? text.slice(0, 2000) + ' … ' + text.slice(-2000) : text })) };
}

// The files an answer made or changed. A follow-up starts from the earlier files,
// so its bundle lists them all; one that is just as it was is not shown again.
export function changedFiles(bundle, seen) {
  return (bundle?.Artifacts || []).filter(file => {
    const same = file.SHA256 && seen.get(file.Path) === file.SHA256;
    seen.set(file.Path, file.SHA256);
    return file.Valid && !same;
  });
}
