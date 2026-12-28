// The one card every follow-up kind uses (card.mjs, followup-card.mjs).
import assert from 'node:assert/strict';
import test from 'node:test';
import { build } from 'esbuild';
import { JSDOM } from 'jsdom';
import { fileURLToPath } from 'node:url';

const dom = new JSDOM('', { url: 'http://127.0.0.1:4317/' });
globalThis.window = dom.window;
globalThis.document = dom.window.document;
globalThis.location = dom.window.location;
const { outputFiles } = await build({
  stdin: { contents: 'export * from "./public/followup-card.mjs"; export * from "./public/card.mjs";', resolveDir: fileURLToPath(new URL('..', import.meta.url)) },
  bundle: true, write: false, format: 'esm', platform: 'browser',
  external: ['/vendor/mermaid-entry.mjs', '/vendor/math-entry.mjs'],
  plugins: [{ name: 'local-browser-dependencies', setup(builder) {
    builder.onResolve({ filter: /^\/vendor\/render-deps\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../render-deps.mjs', import.meta.url)) }));
    builder.onResolve({ filter: /^\/vendor\/icons-entry\.mjs$/ }, () => ({ path: fileURLToPath(new URL('../icons-entry.mjs', import.meta.url)) }));
  } }],
});
const { followupCard, followupView, card, FOLD_AT } = await import('data:text/javascript;base64,' + Buffer.from(outputFiles[0].text).toString('base64'));

const items = [
  { id: 'setup:google', section: 'Needs you', kind: 'account', title: 'Connect Gmail and Calendar', detail: 'No Google Cloud project or key is needed.',
    image: '/brands/google-color.png', action: { kind: 'use-subscription-google', label: 'Connect' } },
  { id: 'needs:inbox-1', section: 'Needs you', kind: 'inbox', title: 'Check NVIDIA stock next week', image: '/brands/nvidia-color.png',
    detail: 'Unread · Delayed by 18h55m0s. Scheduled Work needs attention: `OPENAI_API_KEY` is required' },
  { id: 'needs:inbox-2', section: 'Needs you', kind: 'inbox', title: 'Noids acceptance check',
    detail: 'Unread · Confirmed: the one-time catch-up reminder arrived once at **1:20:35 PM Singapore time**, ' + 'and nothing else was delivered twice. '.repeat(6) },
  { id: 'delayed:check-1', section: 'Delayed check', kind: 'check_delay', title: 'Weekly review', detail: 'The check is overdue.' },
];

test('signing in is a plain message with its button, not a card', () => {
  const step = { id: 'setup:coding', section: 'Setup', kind: 'setup', title: 'Sign in with ChatGPT', detail: 'Your browser opens to sign in.', action: { kind: 'sign-in', label: 'Sign in' } };
  const calls = [], node = followupCard({ items: [step] }, { act: item => calls.push(item.id) });
  assert.equal(node.querySelector('.info-card'), null);
  assert.equal(node.querySelector('p').textContent, step.detail);
  const buttons = [...node.querySelectorAll('button')];
  assert.deepEqual(buttons.map(button => button.textContent), ['Sign in', 'Dismiss']);
  buttons[0].click();
  assert.deepEqual(calls, ['setup:coding']);
});

test('every follow-up kind renders through the same card, varied only by its data', () => {
  const node = followupCard({ items }, {});
  const cards = [...node.querySelectorAll('li.info-card')];
  assert.equal(cards.length, 4);
  for (const [index, item] of items.entries()) {
    const view = cards[index];
    assert.ok(view.classList.contains('followup-item'));
    assert.equal(view.querySelector('.info-card-eyebrow').textContent, item.section);
    assert.equal(view.querySelector('.info-card-title').textContent, item.title);
    assert.equal(view.querySelectorAll('.info-card-actions button').length, 2);
  }
  assert.deepEqual([...cards[0].querySelectorAll('.info-card-actions button')].map(button => button.textContent), ['Connect', 'Dismiss']);
  assert.deepEqual([...cards[1].querySelectorAll('.info-card-actions button')].map(button => button.textContent), ['Ask about this', 'Dismiss']);
  // The same structure, whatever the kind: only data differs.
  const shape = view => [...view.querySelectorAll('*')].map(child => child.className).filter(name => name.startsWith('info-card')).filter(name => !/image|more|folded/.test(name));
  assert.deepEqual(shape(cards[3]), shape(cards[1]).filter(name => name !== 'info-card-image'));
});

test('a picture shows when the item has a same-origin one, and is dropped cleanly otherwise', () => {
  const node = followupCard({ items }, {});
  const [setup, nvidia, , plain] = node.querySelectorAll('li.info-card');
  const logo = nvidia.querySelector('img.info-card-image');
  assert.equal(logo.getAttribute('src'), '/brands/nvidia-color.png');
  assert.equal(logo.alt, '');
  assert.equal(logo.referrerPolicy, 'no-referrer');
  assert.ok(nvidia.classList.contains('has-image'));
  assert.ok(setup.querySelector('img.info-card-image'));
  assert.equal(plain.querySelector('img'), null);
  // A failing picture leaves the card as if it had none.
  logo.dispatchEvent(new window.Event('error'));
  assert.equal(nvidia.querySelector('img'), null);
  assert.ok(!nvidia.classList.contains('has-image'));
  // Never a remote or odd address in the page.
  for (const image of ['https://example.com/a.png', '//example.com/a.png', 'javascript:alert(1)', 'data:image/png;base64,AA', '/a b.png']) {
    assert.equal(card({ title: 'x', image }).querySelector('img'), null, image);
  }
});

test('bodies render as sanitized Markdown, and long ones fold behind More', () => {
  const node = followupCard({ items }, {});
  const [, nvidia, acceptance] = node.querySelectorAll('li.info-card');
  assert.equal(nvidia.querySelector('.info-card-body code').textContent, 'OPENAI_API_KEY');
  assert.equal(nvidia.querySelector('.info-card-more'), null);
  const body = acceptance.querySelector('.info-card-body');
  assert.equal(body.querySelector('strong').textContent, '1:20:35 PM Singapore time');
  assert.ok(!body.textContent.includes('**'));
  assert.ok(items[2].detail.length > FOLD_AT);
  assert.ok(body.classList.contains('folded'));
  const more = acceptance.querySelector('.info-card-more');
  assert.equal(more.getAttribute('aria-controls'), body.id);
  more.click();
  assert.ok(!body.classList.contains('folded'));
  assert.equal(more.textContent, 'Less');
  assert.equal(more.getAttribute('aria-expanded'), 'true');
  more.click();
  assert.ok(body.classList.contains('folded'));

  const unsafe = card({ title: 'x', body: 'Hi <script>alert(1)</script><img src=x onerror=alert(1)> [link](javascript:alert(1)) ![pixel](https://tracker.example/p.gif) [site](https://example.com) - a\n- b' });
  assert.equal(unsafe.querySelector('script'), null);
  assert.equal(unsafe.querySelector('img'), null, 'no picture from a body is loaded');
  assert.equal(unsafe.querySelector('[onerror]'), null);
  const links = [...unsafe.querySelectorAll('a')];
  assert.ok(links.every(link => !link.href || link.href.startsWith('https:')));
  assert.equal(links.find(link => link.textContent === 'site').rel, 'noopener noreferrer');
});

test('the card shows the longer body when there is one, else the detail', () => {
  assert.equal(followupView({ title: 'a', detail: 'short', body: 'long **one**' }).body, 'long **one**');
  assert.equal(followupView({ title: 'a', detail: 'short' }).body, 'short');
  assert.equal(followupView({ title: 'a', detail: 'short', body: 'step body', action: { label: 'Connect' } }).body, 'step body');
});

test('the card actions do what each kind needs', () => {
  const calls = [];
  const handlers = { ask: item => calls.push(['ask', item.id]), act: item => calls.push(['act', item.id]), drop: item => calls.push(['drop', item.id]) };
  const node = followupCard({ items }, handlers);
  document.body.replaceChildren(node);
  const button = name => [...node.querySelectorAll('button')].find(value => value.getAttribute('aria-label') === name || value.textContent === name);
  button('Connect: Connect Gmail and Calendar').click();
  button('Ask about Check NVIDIA stock next week').click();
  button('Dismiss Weekly review').click();
  // Two buttons a card, and none for the lot: the rest is said in the chat.
  assert.equal(node.querySelectorAll('button:not(.info-card-more)').length, 8);
  assert.deepEqual(calls, [['act', 'setup:google'], ['ask', 'needs:inbox-1'], ['drop', 'delayed:check-1']]);
  // At most three actions, whatever the data asks for.
  assert.equal(card({ title: 'x', actions: Array.from({ length: 5 }, (_, i) => ({ label: 'A' + i })) }).querySelectorAll('button').length, 3);
  assert.equal(followupView(items[0]).actions.length, 2);
  // A friend's question opens the basket instead of starting a chat about it.
  let opened;
  const asked = followupView({ kind: 'basket', title: 'Ben asks', detail: 'Lunch?' }, { basket: item => { opened = item.title; } });
  assert.deepEqual(asked.actions.map(action => action.label), ['Open basket', 'Dismiss']);
  asked.actions[0].onClick();
  assert.equal(opened, 'Ben asks');
});
