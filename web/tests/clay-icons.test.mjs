import assert from 'node:assert/strict';
import test from 'node:test';
import { readFile } from 'node:fs/promises';
import { JSDOM } from 'jsdom';
import { clayIcon, clayName, clayNames } from '../public/clay-icons.mjs';

test('approval pictures match the names the safety check may pick', async () => {
  const go = await readFile(new URL('../../internal/workrun/second_check.go', import.meta.url), 'utf8');
  const names = /var pictures = \[\]string\{([^}]*)\}/.exec(go)[1].match(/\w+/g);
  assert.deepEqual([...names].sort(), [...clayNames].sort());
});
test('an unknown picture falls back to the kind of request, and nothing is fetched', () => {
  assert.equal(clayName({ picture: 'tooth', kind: 'web_access' }), 'tooth');
  assert.equal(clayName({ picture: 'https://example.com/a.png', kind: 'file_access' }), 'folder');
  assert.equal(clayName({ picture: 'constructor', kind: 'nonsense' }), 'web');
  const { window } = new JSDOM('');
  for (const name of clayNames) assert.equal(clayIcon(name, window.document).querySelectorAll('img, image, [href], [src]').length, 0);
});
