// Applies a patch from the server's frame-diff.mjs to the last state frame
// and returns a new object (never mutating the old one, which the page keeps
// as `previous`). Returns undefined when the patch was made for a different
// frame, so the page can reconnect for a full one.
export function applyPatch(current, patch) {
  if (!current || patch.base !== current.frame_version) return;
  const next = { ...current, frame_version: patch.version };
  if (next.state && typeof next.state === 'object') next.state = { ...next.state };
  const parent = path => path.startsWith('state.') ? [next.state ||= {}, path.slice(6)] : [next, path];
  for (const path of patch.del || []) { const [target, key] = parent(path); delete target[key]; }
  for (const [path, value] of Object.entries(patch.set || {})) { const [target, key] = parent(path); target[key] = value; }
  for (const [path, [index, items]] of Object.entries(patch.splice || {})) {
    const [target, key] = parent(path);
    const old = Array.isArray(target[key]) ? target[key] : [];
    target[key] = old.slice(0, index).concat(items);
  }
  return next;
}
