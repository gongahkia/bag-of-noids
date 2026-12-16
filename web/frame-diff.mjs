// Turns successive state projections into small patches for pages that ask
// for them (/api/events?changes=1). A projection is compared two levels deep
// (top-level keys, and the keys of `state`); arrays such as the chat's
// messages are compared item by item, so a streaming reply or a new message
// sends only the items from the first one that changed. The page applies
// patches with public/frame-patch.mjs and gets a full frame on connect, and
// whenever a patch would not be much smaller than the full state.
const NESTED = 'state';

function split(value) {
  if (Array.isArray(value)) return { array: value.map(item => JSON.stringify(item)) };
  return { json: JSON.stringify(value) };
}

// A comparable form of one projection; reused as the base for the next diff.
export function decompose(projection) {
  const top = new Map(), nested = new Map();
  for (const [key, value] of Object.entries(projection)) {
    if (value === undefined) continue;
    if (key === NESTED && value && typeof value === 'object' && !Array.isArray(value)) {
      for (const [inner, innerValue] of Object.entries(value)) if (innerValue !== undefined) nested.set(inner, { value: innerValue, ...split(innerValue) });
      top.set(key, { nested: true });
    } else top.set(key, { value, ...split(value) });
  }
  return { top, nested };
}

function compare(before, after, prefix, patch) {
  for (const [key, entry] of after) {
    const old = before.get(key), path = prefix + key;
    if (entry.nested) { if (!old?.nested) patch.set[path] = {}; continue; }
    if (old && entry.array && old.array) {
      let i = 0;
      while (i < old.array.length && i < entry.array.length && old.array[i] === entry.array[i]) i++;
      if (i === old.array.length && i === entry.array.length) continue;
      patch.splice[path] = [i, entry.value.slice(i)];
      continue;
    }
    if (old && entry.json !== undefined && old.json === entry.json) continue;
    patch.set[path] = entry.value;
  }
  for (const key of before.keys()) if (!after.has(key)) patch.del.push(prefix + key);
}

// The patch from `base` to `next`, both from decompose(). `version` numbers
// the frames so a page can tell that a patch fits what it has.
export function diff(base, next, version) {
  const patch = { version, base: base.version, set: {}, del: [], splice: {} };
  compare(base.top, next.top, '', patch);
  if (next.top.has(NESTED) && next.top.get(NESTED).nested) {
    // A state that was not an object before is sent whole.
    if (!base.top.get(NESTED)?.nested) patch.set[NESTED] = Object.fromEntries([...next.nested].map(([key, entry]) => [key, entry.value]));
    else compare(base.nested, next.nested, NESTED + '.', patch);
  }
  return patch;
}
