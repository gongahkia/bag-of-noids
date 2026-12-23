import test from 'node:test';
import assert from 'node:assert/strict';
import { companion, runtime, scenario, site, until, wait, click } from './browser-extension-fixture.mjs';

// Quitting mid-task ends tab sharing. The task must wait for its tabs, go on
// from where it was, and never repeat a step that already happened.
for (const saved of [false, true]) {
  test('a browser task cut off ' + (saved ? 'just after' : 'before') + ' saving resumes with tabs shared again and saves once', {
    skip: !runtime && 'set NOIDS_BROWSER_EVAL_RUNTIME to run', timeout: 180000,
  }, async t => {
    const submitted = [];
    let hold = saved, tab_id;
    const form = await site(t, (req, res) => {
      if (req.method !== 'POST') {
        return res.end('<!doctype html><title>Form</title><label>New room<input id=room></label><button id=save>Save change</button><p id=result></p>' +
          '<script>save.onclick=async()=>{const r=await fetch("/save",{method:"POST",body:room.value});save.disabled=true;result.textContent=await r.text()}</script>');
      }
      let text = '';
      req.on('data', part => { text += part; });
      req.on('end', () => { submitted.push(text); setTimeout(() => res.end('Receipt HAZEL-914'), hold ? 500 : 0); });
    });
    const look = () => ['snapshot', { tab_id }];
    const plan = scenario([
      look,
      ({ ref }) => ['fill', { tab_id, ref: ref('New room'), value: 'Juniper' }],
      ({ ref }) => ['click', { tab_id, ref: ref('Save change') }],
      ({ results }) => { assert.match(results.at(-1).content, /may or may not have happened/); return look(); },
      ({ result, ref }) => saved ? void assert.match(result.text, /HAZEL-914/) : ['click', { tab_id, ref: ref('Save change') }],
      ({ result }) => { assert.match(result.text, /HAZEL-914/); },
    ]);
    const link = await companion(t, plan);
    const { panel, desktop, app, status } = link;
    const allow = async action => {
      await until(async () => (await status()).review?.action === action, action + ' review');
      await click(panel, 'Allow once');
    };
    await link.pair();
    const page = await link.add(form);
    tab_id = (await link.share()).tabs[0].id;
    await link.send('Save the new room, Juniper, once.');
    await allow('fill');
    if (saved) { await allow('click'); await until(() => submitted.length, 'the save'); }
    else await until(async () => (await status()).review?.action === 'click', 'the unanswered save');
    await app.restart();
    hold = false;

    await desktop.goto(app.url);
    await panel.reload();
    await page.bringToFront();
    await link.pair();
    await wait(500);
    if (!await panel.locator('#choices li').count()) await panel.locator('#add').evaluate(button => button.click());
    await until(async () => await panel.locator('#choices li').count() === 1, 'the tab again');
    tab_id = (await link.share()).tabs[0].id;
    await desktop.locator('#detail').evaluate(dialog => dialog.close());
    await desktop.locator('.queue-bar').click();
    await desktop.locator('.queue-more').first().click();
    await desktop.getByRole('menuitem', { name: 'Resume from checkpoint' }).click();
    if (!saved) await allow('click');
    await until(async () => (await desktop.locator('#transcript').innerText()).includes('Checked the latest fixture evidence.'), 'the finished task', 30000);
    assert.deepEqual(plan.issues, []);
    assert.deepEqual(submitted, ['Juniper']);
  });
}
