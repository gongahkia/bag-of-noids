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
    for (const [, name] of text.matchAll(/(?:\bnoid: |(?:pageNoid|emptyPage|worriedNoid)\()'(\w+)'/g)) assert.ok(pageNoids.includes(name), file + ' asks for ' + name);
  }
});
test('the menu, page titles and the pairing page show noids that exist', async () => {
  const html = await readFile(new URL('index.html', folder), 'utf8'), pair = await readFile(new URL('pair.html', folder), 'utf8');
  const dom = new JSDOM(html); globalThis.document = dom.window.document;
  try {
    const { pageNoids, pageNoid, titleNoid, emptyPage, decorateNoids } = await import('../public/page-noids.mjs');
    decorateNoids();
    const menu = [...document.querySelectorAll('.history-settings button')];
    assert.ok(menu.length); for (const item of menu) { assert.ok(pageNoids.includes(item.dataset.noid), item.textContent); assert.equal(item.querySelectorAll('.noid-icon').length, 1); }
    const text = await readFile(new URL('page-noids.mjs', folder), 'utf8'), titles = /const titles = \{([\s\S]*?)\};/.exec(text)[1];
    for (const [, name] of titles.matchAll(/: '(\w+)'/g)) assert.ok(pageNoids.includes(name), name);
    assert.ok(titleNoid('Usage')); assert.equal(titleNoid('Weekly review'), undefined); assert.equal(titleNoid('constructor'), undefined);
    assert.equal(emptyPage('skills', 'No skills yet').textContent, 'No skills yet');
    // pair.html carries a copy, since an unpaired phone can load no scripts for it.
    const copy = document.createElement('div'); copy.append(pageNoid('devices')); assert.ok(pair.includes(copy.innerHTML), 'pair.html has the current devices noid');
  } finally { delete globalThis.document; dom.window.close(); }
});
