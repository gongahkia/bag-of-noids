import assert from 'node:assert/strict';
import test from 'node:test';
import { readFile } from 'node:fs/promises';
import { JSDOM } from 'jsdom';
import { cardNoid, cardNoidName, cardNoids } from '../public/card-noids.mjs';
import { SHAPES, readDrawing } from '../public/noid-shapes.mjs';

const text = path => readFile(new URL('../../' + path, import.meta.url), 'utf8');
const drawings = source => [...source.matchAll(/(?:^|['"])([^'"\n]*\/ @ [\d ,.]+)['"]/gm)].map(match => match[1]);

test('approval noids match the names the safety check may pick', async () => {
  const names = /var pictures = \[\]string\{([^}]*)\}/.exec(await text('internal/workrun/second_check.go'))[1].match(/\w+/g);
  assert.deepEqual([...names].sort(), [...cardNoids].sort());
});
test('an unknown name falls back to the kind of request, and nothing is fetched', () => {
  assert.equal(cardNoidName({ picture: 'tooth', kind: 'web_access' }), 'tooth');
  assert.equal(cardNoidName({ picture: 'https://example.com/a.png', kind: 'file_access' }), 'folder');
  assert.equal(cardNoidName({ picture: 'constructor', kind: 'nonsense' }), 'web');
  const { document } = new JSDOM('').window;
  for (const name of cardNoids) {
    const icon = cardNoid(name, { doc: document });
    assert.ok(icon.querySelector('path'), name);
    assert.equal(icon.querySelectorAll('img, image, [href], [src]').length, 0);
  }
});
test('every approval noid can be drawn and repeats none used elsewhere', async () => {
  const own = drawings(await text('web/public/card-noids.mjs'));
  assert.equal(own.length, cardNoids.length);
  for (const drawing of own) assert.ok(readDrawing(drawing), drawing);
  const others = [...drawings(await text('web/public/page-noids.mjs')), ...drawings(await text('cmd/bag-of-noids/work_plugin_looks.go')), ...SHAPES.map(shape => shape.points)];
  assert.ok(others.length > 60);
  assert.deepEqual(own.filter(drawing => others.includes(drawing)), []);
  assert.equal(new Set(own).size, own.length);
});
