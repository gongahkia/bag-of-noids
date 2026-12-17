// Live draft sync between the laptop and a paired phone: a three-way merge
// of plain text, used by the server (which owns the draft and its versions)
// and by every open page (which merges what arrives into its own unsent
// typing). Typing on both sides is kept; nothing typed is lost.

// The one changed region between two texts: [start, end) in `from` became
// `insert` in `to`.
export function changed(from, to) {
  if (from === to) return undefined;
  let start = 0;
  const limit = Math.min(from.length, to.length);
  while (start < limit && from.charCodeAt(start) === to.charCodeAt(start)) start++;
  let tail = 0;
  while (tail < limit - start && from.charCodeAt(from.length - 1 - tail) === to.charCodeAt(to.length - 1 - tail)) tail++;
  // Never split a surrogate pair.
  if (start > 0 && isHigh(from.charCodeAt(start - 1))) start--;
  if (tail > 0 && isLow(from.charCodeAt(from.length - tail))) tail--;
  return { start, end: from.length - tail, insert: to.slice(start, to.length - tail) };
}
const isHigh = code => code >= 0xd800 && code <= 0xdbff;
const isLow = code => code >= 0xdc00 && code <= 0xdfff;

// Merges `mine` and `theirs`, both edited from `base`. Separate edits both
// apply. Edits at the same place keep both insertions (mine first); text
// one side deleted inside the other's edit stays deleted only where both
// agree, so no typed text disappears.
export function merge3(base, mine, theirs) {
  if (mine === theirs || theirs === base) return mine;
  if (mine === base) return theirs;
  const a = changed(base, mine), b = changed(base, theirs);
  if (a.end <= b.start) {
    return base.slice(0, a.start) + a.insert + base.slice(a.end, b.start) + b.insert + base.slice(b.end);
  }
  if (b.end <= a.start) {
    return base.slice(0, b.start) + b.insert + base.slice(b.end, a.start) + a.insert + base.slice(a.end);
  }
  // Overlapping edits: replace the union with my edit followed by theirs.
  const start = Math.min(a.start, b.start), end = Math.max(a.end, b.end);
  const mineText = base.slice(start, a.start) + a.insert + base.slice(a.end, end);
  const theirText = b.insert;
  return base.slice(0, start) + mineText + theirText + base.slice(end);
}

// Where a caret at `position` in `from` belongs in `to`.
export function mapPosition(from, to, position) {
  const region = changed(from, to);
  if (!region || position <= region.start) return position;
  if (position >= region.end) return position + region.insert.length - (region.end - region.start);
  return region.start + region.insert.length;
}

// Server side: versions of each chat's draft, with recent texts so a save
// made from an older version is merged instead of replacing newer typing.
export function draftVersions({ keep = 200 } = {}) {
  const chats = new Map();
  const entry = context => {
    let value = chats.get(context);
    if (!value) { value = { version: 0, texts: new Map() }; chats.set(context, value); }
    return value;
  };
  const record = (value, text) => {
    value.version++;
    value.texts.set(value.version, text);
    for (const old of value.texts.keys()) { if (value.texts.size <= keep) break; value.texts.delete(old); }
    return value.version;
  };
  return {
    // The version the stored text is at, noting it first if it is new.
    current(context, text) {
      const value = entry(context);
      if (value.texts.get(value.version) !== text) record(value, text);
      return value.version;
    },
    // A page saved `text` typed from version `base`; returns the text to
    // store. Without a known base the save replaces the text, as before.
    merge(context, base, text, stored) {
      const value = entry(context);
      if (value.texts.get(value.version) !== stored) record(value, stored);
      if (!Number.isInteger(base) || base === value.version || !value.texts.has(base)) return text;
      return merge3(value.texts.get(base), text, stored);
    },
    // Notes the text just stored and returns its version.
    stored(context, text) {
      const value = entry(context);
      return value.texts.get(value.version) === text ? value.version : record(value, text);
    },
  };
}
