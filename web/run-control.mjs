// Only control a live owner already in this conversation's execution family.
export function activeRunControl(host) {
  const current = host.backend;
  if (!current || current.closed) return null;
  if (current.state?.stop_id) return { owner: current, id: current.state.stop_id };
  if (!current.state?.primary) return null;
  const children = [...host.sessions.workers].filter(owner => !owner.closed &&
    (owner.state?.running || owner.state?.stop_id) && owner.state.dialogue_task?.parent_id === current.state.conversation_id);
  const running = children.filter(owner => owner.state.running);
  const [child, another] = running.length ? running : children; // else a plan waiting for review
  return child?.state.stop_id && !another ? { owner: child, id: child.state.stop_id } : null;
}

export function activeVoiceControl(host) {
  const control = activeRunControl(host);
  const state = control?.owner.state;
  if (!state?.running || state.cancelling || state.pending_operation || state.pending_approval || state.panel || state.external) return null;
  return { ...control, guidance: state.guidance_id };
}
