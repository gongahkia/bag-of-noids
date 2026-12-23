// The extension's page code (browser-extension/page.js) typing a saved
// sign-in, in jsdom pages with synthetic accounts. It fills only on HTTPS, on
// the saved site, into a form that posts to the same origin.
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import { JSDOM } from 'jsdom';

const source = await readFile(new URL('../../browser-extension/page.js', import.meta.url), 'utf8');
const credential = { site: 'shop.example.test', username: 'casey.fixture@example.test', password: 'Synthetic-Pass-7Qx!' };

async function page(url, body) {
  const dom = new JSDOM('<!doctype html><body>' + body + '</body>', { url, runScripts: 'outside-only', pretendToBeVisual: true });
  const { window } = dom;
  // jsdom has no layout: every element counts as shown.
  window.Element.prototype.getClientRects = () => [{}];
  window.Element.prototype.checkVisibility = () => true;
  window.chrome = { runtime: { sendMessage: async () => {} } };
  const submitted = [];
  window.document.addEventListener('submit', event => { event.preventDefault(); submitted.push(event.target.id); });
  window.eval(source);
  const site = window.location.origin, expires = Date.now() + 10000, key = 'gate-1';
  // Replies come from the page's realm: compare them as plain data.
  const call = async request => JSON.parse(JSON.stringify(await window.noidsPage({ key, site, expires, ...request })));
  assert.deepEqual(await call({ op: 'arm' }), { ok: true });
  return { window, submitted, signIn: saved => call({ op: 'sign_in', params: { credential: saved } }) };
}

const form = (action = '/session') => `<form id="login" action="${action}" method="post">
  <input name="email" type="email" autocomplete="username"><input name="password" type="password" autocomplete="current-password">
  <button type="submit">Sign in</button></form>`;

test('a saved sign-in is typed into the sign-in form and submitted', async () => {
  const { window, submitted, signIn } = await page('https://accounts.shop.example.test/login', '<input name="search">' + form());
  const result = await signIn(credential);
  assert.deepEqual(result, { acted: true });
  assert.doesNotMatch(JSON.stringify(result), /Synthetic|casey/);
  const document = window.document;
  assert.equal(document.querySelector('[name=email]').value, credential.username);
  assert.equal(document.querySelector('[name=password]').value, credential.password);
  assert.equal(document.querySelector('[name=search]').value, '');
  assert.deepEqual(submitted, ['login']);
});

test('the first step of a two-step sign-in gets the username only', async () => {
  const { window, submitted, signIn } = await page('https://shop.example.test/',
    '<form id="step" action="/next"><label>Email <input id="who" type="email" autocomplete="username"></label><button>Next</button></form>');
  assert.deepEqual(await signIn(credential), { acted: true });
  assert.equal(window.document.getElementById('who').value, credential.username);
  assert.deepEqual(submitted, ['step']);
});

test('nothing is typed on another site, a lookalike, plain HTTP or a form that posts elsewhere', async () => {
  const cases = [
    ['https://shop.example.test.evil.test/login', form(), 'signin'],
    ['https://myshop.example.test/login', form(), 'signin'],
    ['http://shop.example.test/login', form(), 'signin'],
    ['https://shop.example.test/login', form('https://collector.evil.test/steal'), 'blocked'],
    ['https://shop.example.test/join', form() + '<input type="password" name="again">', 'blocked'],
    ['https://shop.example.test/', '<p>No form here</p>', 'blocked'],
  ];
  for (const [url, body, error] of cases) {
    const { window, submitted, signIn } = await page(url, body);
    assert.deepEqual(await signIn(credential), { error }, url);
    for (const input of window.document.querySelectorAll('input')) assert.equal(input.value, '', url);
    assert.deepEqual(submitted, [], url);
  }
  const { signIn } = await page('https://shop.example.test/login', form());
  assert.deepEqual(await signIn(undefined), { error: 'signin' });
});
