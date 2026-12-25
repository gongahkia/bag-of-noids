import assert from 'node:assert/strict';
import { readdir, readFile } from 'node:fs/promises';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { readDrawing, SHAPES } from '../public/noid-shapes.mjs';
import { COLORS } from '../public/noid-look.mjs';

const folder = new URL('../public/', import.meta.url);
test('every page noid can be drawn, in one of the app’s colours', async () => {
  const dom = new JSDOM(''); globalThis.document = dom.window.document;
  try {
    const { pageNoids, pageNoid } = await import('../public/page-noids.mjs');
    const text = await readFile(new URL('page-noids.mjs', folder), 'utf8'), rows = [...text.matchAll(/^ {2}(\w+): \['(#\w{6})', '([^']+)'\]/gm)];
    assert.equal(rows.length, pageNoids.length);
    for (const [, name, color, drawing] of rows) {
      assert.ok(COLORS.some(([value]) => value === color), name + ' has one of the colours');
      // A drawing that cannot be read would quietly become a plain shape.
      assert.ok(/^[a-z]+$/.test(drawing) ? SHAPES.some(shape => shape.id === drawing) : readDrawing(drawing), name + ' can be drawn');
      assert.equal(pageNoid(name).getAttribute('class'), 'noid-icon');
    }
  } finally { delete globalThis.document; dom.window.close(); }
});
test('pages only ask for noids that exist', async () => {
  const { pageNoids } = await import('../public/page-noids.mjs');
  for (const file of (await readdir(folder)).filter(name => name.endsWith('.mjs'))) {
    const text = await readFile(new URL(file, folder), 'utf8');
    for (const [, name] of text.matchAll(/(?:\bnoid: |pageNoid\()'(\w+)'/g)) assert.ok(pageNoids.includes(name), file + ' asks for ' + name);
  }
});
