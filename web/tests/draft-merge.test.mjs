import assert from 'node:assert/strict';
import test from 'node:test';
import { changed, merge3, mapPosition, draftVersions } from '../public/draft-merge.mjs';

test('separate edits on two devices both apply', () => {
  assert.equal(merge3('Dear Sam, see you Friday.', 'Dear Sam, see you on Friday.', 'Dear Sam, see you Friday. Thanks!'), 'Dear Sam, see you on Friday. Thanks!');
  assert.equal(merge3('abc', 'Xabc', 'abcY'), 'XabcY');
  assert.equal(merge3('abc', 'abc', 'abcY'), 'abcY');
  assert.equal(merge3('abc', 'abcX', 'abc'), 'abcX');
});

test('typing at the same place keeps both, mine first, and nothing typed is lost', () => {
  assert.equal(merge3('Hi ', 'Hi there', 'Hi you'), 'Hi thereyou');
  const merged = merge3('one two three', 'one TWO three', 'one 2 three');
  assert.ok(merged.includes('TWO') && merged.includes('2'), merged);
  assert.equal(merge3('same', 'same!', 'same!'), 'same!');
});

test('emoji are never split', () => {
  const region = changed('a😀b', 'a😃b');
  assert.equal(region.insert, '😃');
  assert.equal(merge3('😀', '😀x', 'y😀'), 'y😀x');
});

test('a caret keeps its place when text changes before or after it', () => {
  assert.equal(mapPosition('hello world', 'hello big world', 11), 15);
  assert.equal(mapPosition('hello world', 'hello world!', 5), 5);
  assert.equal(mapPosition('hello world', 'hi world', 3), 2);
});

test('the server merges a save made from an older version', () => {
  const versions = draftVersions();
  const v1 = versions.current('chat', 'Book the venue');
  assert.equal(versions.merge('chat', v1, 'Book the venue for May', 'Book the venue'), 'Book the venue for May');
  const v2 = versions.stored('chat', 'Book the venue for May');
  assert.ok(v2 > v1);
  // The phone typed from v1 while the laptop's save landed.
  assert.equal(versions.merge('chat', v1, 'Please book the venue', 'Book the venue for May'), 'Please book the venue for May');
  // An unknown base replaces, as before.
  assert.equal(versions.merge('chat', 999, 'fresh', 'Book the venue for May'), 'fresh');
  assert.equal(versions.stored('chat', 'Book the venue for May'), v2, 'unchanged text keeps its version');
});
