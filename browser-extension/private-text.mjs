// Keep transcript redaction and the shortcut eligibility check in step.
export const safeText = text => String(text || '').slice(0, 4000)
  .replace(/\b\d{1,5}-[\w-]{43}(?![\w-])/g, '[private]')
  .replace(/https?:\/\/[^\s<>"']+/gi, value => { try { return new URL(value).origin; } catch { return '[site]'; } })
  .replace(/-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)/gi, '[private]')
  .replace(/\b(?:authorization|bearer|password|passcode|passphrase|api[-_ ]?key|(?:access|refresh|auth|id|session)[-_ ]?token|client[-_ ]?secret|token|secret|one[-_ ]time[-_ ]code|verification[-_ ]code|cookie|otp)\b["']?[ \t]*[:=]?[ \t]*(?:\r?\n[ \t]*)?[^\n]*/gi, '[private]')
  .replace(/\b(?:sk-|gh[pousr]_|github_pat_|eyJ)[\w.-]{10,}/g, '[private]');
