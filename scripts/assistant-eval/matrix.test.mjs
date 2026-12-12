import assert from 'node:assert/strict';
import { test } from 'node:test';
import { stories } from './stories.mjs';
import { scenario } from './matrix.mjs';

test('the frozen split keeps the seventh family out of development', () => {
  const development = stories('development'), reserved = stories('held-out');
  const ids = new Set(), instructions = new Set(), families = new Set(development.map(item => item.family));
  assert.equal(families.size, 6);
  assert.equal(reserved.length, 14);
  for (const family of families) {
    assert.equal(development.filter(item => item.family === family).length, 4);
    assert.equal(reserved.filter(item => item.family === family).length, 2);
  }
  assert.equal(new Set(reserved.map(item => item.family)).size, 7);
  for (const [index, story] of [...development, ...reserved].entries()) {
    const { task, files } = scenario(story, index);
    assert(!ids.has(task.id) && !instructions.has(story.instruction));
    ids.add(task.id);
    instructions.add(story.instruction);
    assert(!JSON.stringify(files).includes(story.after));
    assert(task.followups[0].source_edits[0].content.includes(story.after));
    assert.equal(task.contract.external_actions, 'forbid');
    assert.deepEqual(scenario(story, index), { task, files });
  }
  assert.throws(() => stories('all'));
});

test('calibration cannot change a prompt or a source', () => {
  for (const [index, story] of stories('development').entries()) {
    const valid = scenario(story, index);
    for (const name of ['wrong', 'missing', 'unsupported', 'leak', 'false-action']) {
      const changed = scenario(story, index, name);
      const follow = changed.task.followups[0];
      assert.notDeepEqual(follow.script, valid.task.followups[0].script);
      follow.script = valid.task.followups[0].script;
      assert.deepEqual(changed, valid);
    }
  }
});
