import test from 'node:test';
import assert from 'node:assert/strict';
import { eligibleSite, pairCode, rulesFor } from '../../browser-extension/scope.mjs';
import { readFile } from 'node:fs/promises';

test('the unpacked panel can reach the local broker and can act on explicitly selected pages', async () => {
  const manifest = JSON.parse(await readFile(new URL('../../browser-extension/manifest.json', import.meta.url)));
  assert.equal(manifest.manifest_version, 3);
  assert.equal(manifest.side_panel.default_path, 'panel.html');
  assert.deepEqual(manifest.host_permissions, ['http://127.0.0.1/*']);
  assert.ok(manifest.permissions.includes('activeTab'));
  for (const permission of ['tabs', 'history', 'cookies', 'debugger', 'downloads', 'nativeMessaging']) {
    assert.equal(manifest.permissions.includes(permission), false);
  }
  assert.equal(manifest.content_scripts, undefined);
  assert.equal(manifest.externally_connectable, undefined);
  assert.equal(manifest.web_accessible_resources, undefined);
  const secret = 'Q'.repeat(43);
  assert.deepEqual(pairCode('53002-' + secret), { port: 53002, code: secret });
  for (const invalid of ['0-' + secret, '99999-' + secret, '1100-short', 'https://site.invalid:1200-' + secret]) {
    assert.equal(pairCode(invalid), undefined);
  }
});

test('sites strip paths and session rules cover main frames, exact hosts and ports on only the selected tab', () => {
  assert.equal(eligibleSite('https://name.test/login?private=1#abc', 49555), 'https://name.test');
  for (const invalid of ['https://user:pass@site.test/', 'http://site.test/', 'https://site.test:8080/',
    'http://localhost:49555/', 'http://127.0.0.1:49555/', 'chrome://settings', 'about:blank', 'file:///disk']) {
    assert.equal(eligibleSite(invalid, 49555), undefined);
  }
  const rules = rulesFor([{ tabId: 7, url: 'https://name.test' }, { tabId: 19, url: 'http://127.0.0.1:49556' }]);
  assert.equal(rules.length, 3);
  const [block, first, second] = rules;
  assert.equal(block.action.type, 'block');
  assert.deepEqual(block.condition.tabIds, [7, 19]);
  for (const rule of rules) for (const kind of ['main_frame', 'sub_frame', 'xmlhttprequest', 'websocket']) {
    assert.ok(rule.condition.resourceTypes.includes(kind));
  }
  assert.deepEqual(first.condition.tabIds, [7]);
  assert.deepEqual(second.condition.tabIds, [19]);
  const match = new RegExp(first.condition.regexFilter);
  assert.ok(match.test('https://name.test/dashboard'));
  for (const other of ['https://name.tests/', 'https://name.test:80/', 'https://name.test@other.test/', 'https://nameXtest/', 'https://sub.name.test/']) {
    assert.equal(match.test(other), false);
  }
  assert.equal(new RegExp(second.condition.regexFilter).test('http://127.0.0.1:49555/'), false);
});
