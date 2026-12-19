// The send animation: a copy of the typed text flies from the box into the
// sent message's bubble, which stays hidden until it lands; a failed send
// puts the text back, and Reduce motion turns it off.
import assert from 'node:assert/strict';
import test from 'node:test';
import { JSDOM } from 'jsdom';
import { sendFlight } from '../public/send-flight.mjs';

function page({ reduced = false } = {}) {
  const dom = new JSDOM('<div class="rich-composer"><div class="cm-content"><div class="cm-line"></div></div></div><textarea id="message"></textarea><div id="transcript"></div>');
  const { window } = dom, document = window.document;
  window.matchMedia = () => ({ matches: reduced });
  // jsdom has no layout or animations: give the editor a box, and record each animation.
  window.HTMLElement.prototype.getClientRects = function () { return [{}]; };
  const animations = [];
  window.Element.prototype.animate = function (frames) {
    let done; const finished = new Promise(resolve => { done = resolve; });
    const animation = { frames, finished, finish: () => done() };
    animations.push(animation); return animation;
  };
  globalThis.Element = window.Element;
  const input = document.getElementById('message'), transcript = document.getElementById('transcript');
  const sent = text => {
    const article = document.createElement('article'); article.className = 'turn user';
    const content = document.createElement('div'); content.className = 'response-content'; content.innerHTML = '<p>' + text + '</p>';
    article.append(content); transcript.append(article); return content;
  };
  return { window, document, input, transcript, animations, sent, flight: sendFlight({ input, transcript, root: document }) };
}
const settle = () => new Promise(done => setTimeout(done, 5));

test('the text flies into its own new bubble, which shows once it lands', async () => {
  const { document, animations, sent, flight } = page();
  sent('hello');
  flight.launch('Book a  table\nfor two');
  assert.equal(document.querySelectorAll('.send-flight').length, 1);
  assert.ok(document.querySelector('.rich-composer').classList.contains('sending'));
  // An older message with other text is not the target.
  flight.rendered();
  assert.equal(animations.length, 0);
  const bubble = sent('Book a table for two');
  flight.rendered();
  assert.equal(animations.length, 1);
  assert.ok(bubble.classList.contains('arriving'));
  animations[0].finish(); await settle();
  assert.equal(document.querySelectorAll('.send-flight').length, 0);
  assert.equal(bubble.classList.contains('arriving'), false);
});

test('a failed send puts the text back, and Reduce motion draws nothing', async () => {
  const one = page();
  one.flight.launch('Try again later');
  one.flight.cancel(); await settle();
  assert.equal(one.document.querySelectorAll('.send-flight, .sending').length, 0);
  const two = page({ reduced: true });
  two.flight.launch('Quiet please');
  assert.equal(two.document.querySelectorAll('.send-flight, .sending').length, 0);
});
