import test from 'node:test';
import assert from 'node:assert/strict';
import { desktopNotificationCommand } from '../notifications.mjs';

test('native notification commands keep untrusted text out of scripts on every system', () => {
  const payload = "'; rm -rf ~; '\" $(calc) & del C:\\";
  const [mac, macArgs] = desktopNotificationCommand('darwin', payload, payload);
  assert.equal(mac, 'osascript');
  assert.ok(!macArgs[1].includes('rm -rf'));
  assert.deepEqual(macArgs.slice(2), ['--', payload, 'Bag of Noids: ' + payload]);
  const [linux, linuxArgs] = desktopNotificationCommand('linux', '--help', '--icon=bad');
  assert.deepEqual([linux, ...linuxArgs], ['notify-send', '--', 'Bag of Noids: --help', '--icon=bad']);
  const [win, winArgs] = desktopNotificationCommand('win32', payload, payload);
  assert.equal(win, 'powershell.exe');
  const script = Buffer.from(winArgs.at(-1), 'base64').toString('utf16le');
  assert.ok(!script.includes('rm -rf') && !script.includes('calc'));
  assert.ok(script.includes(Buffer.from(payload).toString('base64')));
  assert.equal(desktopNotificationCommand('aix', 'a', 'b'), undefined);
});

test('Settings turns native notifications on and off in the profile', { timeout: 45000 }, async () => {
  const { fixture } = await import('./fixture.mjs');
  const app = await fixture();
  const call = async body => (await fetch(app.url + '/api/action', { method: 'POST', headers: { 'Content-Type': 'application/json', Origin: app.url }, body: JSON.stringify({ op: 'desktop-notifications', ...body }) })).json();
  try {
    assert.equal((await call({ action: 'off' })).enabled, false);
    assert.equal((await call({ action: 'status' })).enabled, false);
    assert.equal((await call({ action: 'on' })).enabled, true);
  } finally { await app.close(); }
});
