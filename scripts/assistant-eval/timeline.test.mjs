import assert from 'node:assert/strict';
import { test } from 'node:test';
import { stories } from './stories.mjs';
import { timeline } from './timeline.mjs';

test('the clock uses stable, separate cases and reserves search plus independent corroboration', () => {
  const seen = new Set();
  for (const split of ['development', 'held-out']) {
    for (const story of stories(split)) {
      const item = timeline(story);
      assert.deepEqual(item, timeline(story));
      assert.ok(!seen.has(item.id));
      seen.add(item.id);
      assert.equal(item.weeks.length, 7);
      assert.equal(item.discovery === 'search_files', split === 'held-out');
      assert.equal(!!item.authority, split === 'held-out');
      const notices = item.weeks.map(week => JSON.parse(week[item.path]));
      assert.equal(notices[0].open, false);
      if (item.authority) {
        assert.equal(notices[1].owner, item.primary);
        assert.notEqual(JSON.parse(item.weeks[1][item.authority]).accepted, notices[1].reference);
      } else assert.notEqual(notices[1].owner, item.primary);
      assert.deepEqual(notices[2], notices[3]);
      assert.deepEqual(notices[3], notices[4]);
      assert.equal(notices[5].open, false);
      assert.equal(notices[6].open, true);
      assert.notEqual(notices[6].reference, notices[4].reference);
      assert.equal(notices[6].text, notices[4].text);
    }
  }
  assert.equal(seen.size, 38);
});
