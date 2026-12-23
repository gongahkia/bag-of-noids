import { shareableSkill } from './private-text.mjs';

// A shortcut is a way to choose a skill. Only names and revisions leave
// Memory before selection. Always read the selected version again.
export function shortcuts(input, draft, send, redraw) {
  let grant, rows = [], loading = false, error = '', visible = false;
  let listID = 0, selectionID = 0, selectedText;
  input.addEventListener('input', () => { selectionID++; selectedText = undefined; });

  // Old per-chat browser drafts remain unsaved. Only offer the original
  // text for editing in that same chat. No writes or automatic migration.
  function legacy(scope) {
    if (!/^[a-f0-9]{64}$/.test(scope)) return [];
    try {
      const entries = JSON.parse(localStorage.getItem('hcb-shortcuts-' + scope) || '[]');
      if (Array.isArray(entries) && entries.length <= 16 && entries.every(shareableSkill)) {
        return entries.map(({ name, text }) => ({ name, text, legacy: true }));
      }
    } catch { /* leave unreadable drafts alone */ }
    return [];
  }
  function reset() {
    selectionID++; listID++;
    rows = [];
    error = '';
    visible = loading = false;
  }
  async function list(scope) {
    const id = ++listID;
    loading = true;
    const result = await send({ op: 'skills', grant, action: 'list' });
    if (id !== listID) return;
    loading = false;
    if (!result?.skills) error = 'Check skill access in Noids.';
    rows = [...(result?.skills || []), ...legacy(scope)];
    redraw();
  }
  async function insert(row) {
    if (!grant || !visible || !rows.includes(row)) return;
    const id = ++selectionID;
    const result = await send({ op: 'skills', action: 'read', grant, id: row.id, revision: row.revision });
    if (id !== selectionID || !grant || !visible) return;
    const skill = result?.skill;
    if (!shareableSkill(skill) || skill.id !== row.id || skill.revision !== row.revision) {
      error = 'This skill changed or is unavailable. Reopen it in Memory.';
      redraw();
      return;
    }
    selectedText = skill.text;
    draft(skill.text);
  }
  function update(view, open) {
    if (grant !== view.skillGrant) {
      reset();
      if (selectedText && input.value === selectedText) input.value = '';
      grant = view.skillGrant;
      selectedText = undefined;
    }
    const show = !!(grant && open && !view.skillQuestion);
    if (visible && !show) reset();
    if (show && !visible) {
      visible = true;
      void list(view.shortcutScope);
    }
    return { rows, loading, error };
  }
  return { update, insert };
}
