// The token may still be arriving or cross the display limit. A partial
// URL can even look like a public hostname before its login reaches "@".
function excerpt(text, streaming) {
  const value = String(text || '');
  const preview = value.slice(0, 4000);
  if (!streaming && value.length === preview.length) return preview;
  return preview.replace(/(?:https?:\/\/[^\s<>"']*|\b\d{1,5}-[\w-]{0,43}|\b(?:sk-|gh[pousr]_|github_pat_|eyJ|AKIA)[\w.-]*)$/gi, '');
}

// Keep transcript redaction and the shortcut eligibility check in step.
export const safeText = (text, { streaming = false } = {}) => excerpt(text, streaming)
  .replace(/\b\d{1,5}-[\w-]{43}(?![\w-])/g, '[private]')
  .replace(/https?:\/\/[^\s<>"']+/gi, value => { try { return new URL(value).origin; } catch { return '[site]'; } })
  .replace(/-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)/gi, '[private]')
  .replace(/\b(?:authorization|bearer|password|passcode|passphrase|api[-_ ]?key|(?:access|refresh|auth|id|session)[-_ ]?token|client[-_ ]?secret|token|secret|private[-_ ]?key|(?:seed|recovery)[-_ ]?phrase|one[-_ ]time[-_ ]code|verification[-_ ]code|cookie|otp)\b["']?[ \t]*[:=]?[ \t]*(?:\r?\n[ \t]*)?[^\n]*/gi, '[private]')
  .replace(/\b(?:(?:sk-|gh[pousr]_|github_pat_|eyJ)[\w.-]{10,}|AKIA[A-Z0-9]{16}\b)/g, '[private]');

// Both sides of the link use the same limits. Never give a redacted or
// truncated procedure to a draft as though it were the original.
const visible = value => typeof value === 'string' && value.trim().length > 0 && value.isWellFormed() &&
  !/[\p{Bidi_Control}\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/u.test(value) && value === safeText(value);
export const shareableName = value => visible(value) && !/[\p{Cc}\p{Zl}\p{Zp}]/u.test(value) &&
  new TextEncoder().encode(value).length <= 256;
export const shareableSkill = entry => shareableName(entry?.name) && visible(entry.text) && !entry.text.trimStart().startsWith('/');
