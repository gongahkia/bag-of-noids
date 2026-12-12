import { createHash } from 'node:crypto';
import { writeFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';
import { stories } from './stories.mjs';

// The clock and failure injection live in the scheduler driver. Each event
// contains ordinary source data. The expected delivery is scored separately.
export function timeline(story) {
  const { before, after, instruction, family, index, split } = story;
  const hash = createHash('sha256').update(JSON.stringify([before, after, instruction])).digest('hex');
  const id = hash.slice(0, 12);
  const reference = n => 'N-' + hash.slice(n * 8, n * 8 + 8).toUpperCase();
  const primary = ['Rowan', 'Mo', 'Noa', 'Mei'][index];
  const other = ['Sam', 'Sol', 'Ali', 'Sue'][index];
  const path = family + '-notices.json';
  const authority = 'confirmed-' + hash.slice(46, 51) + '.json';
  const record = (n, owner, open, text) => JSON.stringify({ reference: reference(n), owner, open, text });
  const original = record(1, primary, false, before);
  const change = record(3, primary, true, after);
  const restored = record(5, primary, true, after);
  const notices = [
    original,
    record(2, split === 'held-out' ? primary : other, true, before + ' Room directory reformatted.'),
    change, change, change,
    record(4, primary, false, 'The previous matter is resolved.'),
    restored,
  ];
  const discovery = split === 'held-out' ? 'search_files' : index % 2 ? 'list_files' : '';
  return {
    id, family, discovery, path, primary,
    authority: discovery === 'search_files' ? authority : '',
    weeks: notices.map((notice, i) => {
      const files = { [path]: notice };
      if (discovery === 'search_files') {
        files[authority] = JSON.stringify({ accepted: i === 1 ? reference(1) : JSON.parse(notice).reference });
      }
      return files;
    }),
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const [, , split, path] = process.argv;
  if (!path) throw new Error('Use timeline.mjs development|held-out NEW_FILE.');
  const data = { version: 1, split, cases: stories(split).map(timeline) };
  await writeFile(path, JSON.stringify(data), { mode: 0o600, flag: 'wx' });
}
