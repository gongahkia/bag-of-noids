// Every module the page imports must be served, or the page loads blank in
// the browser while Node-side tests still pass.
import assert from 'node:assert/strict';
import { readFile, readdir } from 'node:fs/promises';
import test from 'node:test';

test('every module imported by the page has a server route', async () => {
  const server = await readFile(new URL('../server.mjs', import.meta.url), 'utf8');
  const served = new Set([...server.matchAll(/\[\s*["'](\/[\w.-]+\.m?js)["']\s*,\s*\[/g)].map(match => match[1]));
  const pub = new URL('../public/', import.meta.url);
  const missing = [];
  for (const name of (await readdir(pub)).filter(name => name.endsWith('.mjs'))) {
    const source = await readFile(new URL(name, pub), 'utf8');
    for (const [, target] of source.matchAll(/(?:^|\n)\s*import\b[^'"]*?['"]\.\/([\w.-]+\.mjs)['"]/g)) {
      if (!served.has('/' + target)) missing.push(name + ' imports ./' + target);
    }
  }
  assert.ok(served.size > 20, 'routes were found in server.mjs');
  assert.deepEqual(missing, []);
});
