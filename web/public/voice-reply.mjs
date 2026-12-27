import { plainAsk } from './ask.mjs';
export function selectVoiceReply(value, submission) {
  if (submission.controlReply) return submission.controlReply;
  const turn = value.dialogue?.find(item => item.id === submission.dialogueId);
  if (turn?.issue) return { issue: turn.issue };
  if (turn?.task_chat) {
    const peer = value.peers?.find(item => item.conversation_id === turn.task_chat);
    const task = value.tasks?.find(item => item.id === turn.task_chat);
    if (peer?.state === 'review' || task?.state === 'waiting') return { issue: 'Your reply needs review in the chat.' };
    if (['failed', 'stopped', 'interrupted', 'unconfirmed'].includes(peer?.state) || ['failed', 'disconnected'].includes(task?.state)) {
      return { issue: 'Open the chat to inspect the task.' };
    }
    return turn.task_result || (peer?.state === 'completed' ? peer.summary : '') || (task?.state === 'completed' ? task.summary : '');
  }
  if (turn?.response) return turn.response;

  // Inline work appears in the ordinary transcript. Stop at the next user
  // turn so a message sent from the browser cannot be read as this reply.
  const recent = (value.messages ?? []).slice(submission.messageOffset);
  const start = recent.findIndex(message => message.role === 'You');
  if (start < 0) return;
  if (recent[start].text !== submission.text) return { issue: 'The conversation moved on. Open the chat to see the latest replies.' };
  const end = recent.findIndex((message, i) => i > start && message.role === 'You');
  return recent.slice(start + 1, end < 0 ? undefined : end)
    .filter(message => message.role === 'Bag of Noids' && message.text && !message.introduction && message.result?.kind !== 'approval')
    .map(message => message.text).join('\n');
}

export function voiceText(text) {
  return plainAsk(text).replace(/```[\s\S]*?```/g, ' Code is shown in the chat. ').replace(/!\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/\[([^\]]+)\]\([^)]*\)/g, '$1').replace(/^[#>\s*-]+/gm, '').replace(/[`*_]/g, '').trim();
}
