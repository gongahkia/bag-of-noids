// These commands use the same controls as the browser UI. Unmatched requests
// go through regular chat, including requests that combine several actions.
const pages = new Map([
  ['settings', ['Settings', '/settings']],
  ['models', ['Models', '/model']],
  ['voice', ['Voice', '/voice']],
  ['voice models', ['Voice', '/voice']],
  ['connections', ['Connections', '/connections']],
  ['memory', ['Memory', '/memory']],
  ['memory and privacy', ['Memory & privacy', '/memory', true]],
  ['scheduled tasks', ['Scheduled tasks', '/scheduled']],
  ['overview', ['Overview', '/overview', true]],
  ['attention', ['Overview', '/overview', true]],
  ['what needs me', ['Overview', '/overview', true]],
  ['skills and routines', ['Skills and routines', '/routines']],
  ['extensions', ['Extensions', '/extensions']],
  ['web search', ['Web search', '/search']],
  ['browser access', ['Browser access', '/browser']],
  ['computer access', ['Computer access', '/computer']],
  ['permissions', ['Permissions', '/permissions']],
  ['usage and limits', ['Usage & limits', '/usage']],
  ['data and backups', ['Data & backups', '/data']],
  ['recovery', ['Recovery', '/recovery']],
  ['workspace', ['Workspace', '/workspace']],
  ['working folder', ['Working folder', '/folders']],
  ['your details and time zone', ['Your details & time zone', '/introduction']],
]);

export function chatControl(text) {
  if (typeof text !== 'string' || text.length > 5000) return;
  const raw = text.trim().replace(/^(?:(?:can|could|would) you\s+)?(?:please\s+)?/i, '');
  const command = raw.replace(/[.!?]$/, '').trim();
  const normalized = command.toLowerCase().replace(/\s+/g, ' ');
  const page = /^(?:open|show|go to) (?:me )?(?:the )?(.+)$/.exec(normalized);
  if (page) {
    const name = page[1].replace(/ ?& ?/g, ' and ');
    const [title, route, backend] = pages.get(name) || pages.get(name.replace(/ settings$/, '')) || [];
    if (route) return { action: 'page', title, route, backend };
  }
  if (/^(?:what(?:['’]s| is) (?:open|selected) in (?:the )?editor|which (?:file|tab) is open|what tabs are open|show (?:me )?(?:the )?editor state)$/.test(normalized)) return { action: 'editor-state' };
  if (/^close (?:the )?(?:editor|sidebar|side ?pane|preview)$/.test(normalized)) return { action: 'close-editor' };
  if (/^close (?:the )?(?:(?:current|active) )?tab$/.test(normalized)) return { action: 'close-tab' };
  if (/^(?:reload|refresh) (?:the )?(?:(?:current|active) )?(?:file|preview|tab)$/.test(normalized)) return { action: 'reload-tab' };
  if (/^(?:show|switch to) (?:the )?(?:raw markdown|source(?: view)?)$/.test(normalized)) return { action: 'editor-mode', mode: 'source' };
  if (/^(?:show|switch to) (?:the )?(?:rendered markdown|(?:markdown |rendered )?preview(?: mode)?)$/.test(normalized)) return { action: 'editor-mode', mode: 'preview' };
  if (/^focus (?:the )?(?:composer|message box|chat input)$/.test(normalized)) return { action: 'focus-composer' };
  if (/^focus (?:the )?(?:editor|sidebar|side ?pane)$/.test(normalized)) return { action: 'focus-editor' };
  const split = /^(?:set|change) (?:the )?(?:editor|preview|sidebar) width to (\d{1,3})(?:\s*%| percent)$/.exec(normalized);
  if (split) return { action: 'editor-width', percent: Number(split[1]) };
  if (/^reset (?:the )?(?:editor|preview|sidebar) width$/.test(normalized)) return { action: 'editor-width', percent: 50 };
  const tab = /^(?:switch to|select|focus) (?:the )?tab (.+)$/i.exec(command);
  if (tab) return { action: 'select-tab', name: selector(tab[1]) };
  const sheet = /^(?:switch to|select|show) (?:the )?sheet (.+)$/i.exec(command);
  if (sheet) return { action: 'sheet', name: selector(sheet[1]) };
  const pdf = /^(?:go to|show|open) page (\d{1,6})$/i.exec(command);
  if (pdf) return { action: 'pdf-page', page: Number(pdf[1]) };
  const file = /^(?:open|preview) (.+?) (?:in (?:the )?(?:editor|sidebar|side ?pane)|beside (?:the )?chat)$/i.exec(command);
  if (file) return { action: 'open-file', name: selector(file[1].replace(/^(?:the )?file /i, '')) };
  const effort = /^(?:set|change|switch) (?:the )?(?:work |chat )?effort to (low|standard|high)$/.exec(normalized);
  if (effort) return { action: 'effort', value: effort[1] };
  const model = /^(?:set|change|switch) (?:the )?(?:(?:current|active|chat|default) )?model(?: (?:used|for this chat))?(?: from .+?)? to (.+)$/i.exec(command);
  const use = /^(?:use|switch to) (.+)$/i.exec(command);
  if (model || use) {
    const value = (model || use)[1];
    const target = selector(value.replace(/\s+(?:instead of|rather than)\s+(?!.*(?:[,;]|\b(?:and|then)\b)).+$/i, '').replace(/\s+instead$/i, ''));
    if (/^(?:(?:a|an|the|any) )?(?:local(?: chat)? model|on-device(?: chat)? model|model on this computer)(?: for this chat)?$/i.test(target)) return { action: 'model', local: true };
    if (model) return { action: 'model', value: target };
  }
  const toggle = /^(?:(enable|disable|turn on|turn off) (?:the )?(quick acknowledgements|transcription|dictation)|turn (quick acknowledgements|transcription|dictation) (on|off))$/.exec(normalized);
  if (toggle) {
    const off = ['off', 'disable', 'turn off'].includes(toggle[1] || toggle[4]);
    return toggle[2] === 'quick acknowledgements' || toggle[3] === 'quick acknowledgements'
      ? { action: 'reactions', value: off ? 'off' : 'subtle' } : { action: 'transcription', enabled: !off };
  }
  const reactions = /^set (?:quick acknowledgements|chat reactions) to (off|subtle|expressive)$/.exec(normalized);
  if (reactions) return { action: 'reactions', value: reactions[1] };
  // Changing the bread ("make my bread a croissant in a beret", "give
  // yourself sunglasses", "call my bread Pip", "give the croissant a hat",
  // misspelt "crossaint" too); bread-look.mjs reads the rest.
  if (/^(?:make|change|turn|give|dress|put|rename|call|name|paint|colou?r|switch|update|style|take|remove|reset|i want|i['’]d like)\b(?! me\b)(?:\s+\S+){0,5}?\s+(?:(?:my|the|your) (?:bread|avatar|mascot)\b|my (?:little )?(?:guy|buddy|character)\b|(?:my|the|your) (?:loaf|bun|toast|baguette|brioche|cro(?:i|a)?s+(?:a|i)+n?t)\b(?!.*\b(?:recipes?|dough|batter|bakery|bake|baking|oven|butter|jam|eat|cook|cooking)\b)|yourself\b|your (?:look|outfit|hat|cap|glasses|sunglasses|scarf|tie|bow tie|shoes|boots|sneakers|socks|crust|arms|legs|name)\b)/.test(normalized)) return { action: 'bread', text: command };
}

function selector(value) {
  value = value.trim();
  return /^([`"'])(.+)\1$/.exec(value)?.[2] || value;
}
