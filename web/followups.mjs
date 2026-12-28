// Follow-ups Bag of Noids raises in the main chat when you come back: what
// needs you, what is due now, what is blocked and which checks are delayed,
// read from the same local overview as the scheduled attention digest
// (`bag-of-noids overview --json`; no model calls and no account reads).
// "Dismiss" drops one item for as long as it stays the same: if its title or
// detail changes it is raised again, and once it leaves the overview it is
// forgotten. Saying "later" in the chat hides it until the next day, and
// saying no dismisses it (card-answers.mjs).
//
// A setup step with words of its own (`say`, setup-checklist.mjs) is asked once
// as an ordinary message (`ask`) instead of shown as a card, and again when it
// changes or "later" is over.
//
// The laptop also checks on its own every few minutes (server.mjs), so a new
// item appears in an open page without a reload, and a paired phone gets one
// notification per check that finds something new (`announce`). Items seen
// before are remembered, so a restart or a returning item already announced
// stays quiet, and the very first check announces nothing (it would only
// repeat what was already pending).
import { spawn } from 'node:child_process';
import { readFile, writeFile, rename, mkdir } from 'node:fs/promises';
import { dirname } from 'node:path';

// Reads the local overview through the app's own command line.
export function readOverview(host) {
  return new Promise((resolve, reject) => {
    const child = spawn(host.binary, ['overview', '--json'], { cwd: host.workspace,
      env: { ...host.env, BAG_OF_NOIDS_STATE_DIR: host.backendStateRoot }, stdio: ['ignore', 'pipe', 'ignore'], windowsHide: true });
    let output = '', failed = false;
    const timer = setTimeout(() => { failed = true; child.kill(); }, 15000); timer.unref?.();
    child.stdout.on('data', chunk => { output += chunk; if (output.length > 1024 * 1024) { failed = true; child.kill(); } });
    child.on('error', error => { clearTimeout(timer); reject(error); });
    child.on('close', code => {
      clearTimeout(timer);
      if (code !== 0 || failed) return reject(new Error('The overview could not be read.'));
      try { resolve(JSON.parse(output)); } catch { reject(new Error('The overview could not be read.')); }
    });
  });
}

const SECTIONS = { needs: 'Needs you', next: 'Due now', blocked: 'Blocked', delayed: 'Delayed check' };
const QUIET = 20 * 60 * 60 * 1000, REFRESH = 10 * 60 * 1000, LIMIT = 4, IMAGES = 12;

// The items to raise from an overview, most pressing first. Items the
// person's saved preferences mute ("less about newsletters") are left out;
// ones they asked for ("always tell me about invoices") come first.
export function followupItems(overview, now = Date.now()) {
  const items = [], raised = [];
  for (const id of ['needs', 'next', 'blocked', 'delayed']) {
    const section = (overview?.sections || []).find(value => value?.id === id);
    for (const item of section?.items || []) {
      if (typeof item?.id !== 'string' || typeof item.title !== 'string') continue;
      // "What happens next" counts only once it is due.
      if (id === 'next' && (!item.at || Date.parse(item.at) > now)) continue;
      // Work under way shows its own progress in its chat.
      if (id === 'next' && item.id.startsWith('running-')) continue;
      if (item.steered === 'muted') continue;
      (item.steered === 'raised' ? raised : items).push({ id: id + ':' + item.id, section: SECTIONS[id], kind: String(item.kind || ''),
        title: item.title.slice(0, 200), detail: String(item.detail || '').slice(0, 240),
        // The longer Markdown the card folds behind "More" (overview.go BodyLimit).
        ...(typeof item.body === 'string' && item.body ? { body: item.body.slice(0, 1201) } : {}),
        // A picture reference (followup-images.mjs turns it into a same-origin one).
        ...(typeof item.image === 'string' && item.image && item.image.length <= 512 ? { image: item.image } : {}) });
    }
  }
  return [...raised, ...items];
}

// What an item says; a dropped item returns when this changes.
const mark = item => item.title + '\n' + item.detail;

// Each item's picture reference becomes a same-origin address the page may
// load (images.resolve), or the item goes without one. The reference itself
// never reaches the page.
async function withImages(items, images) {
  return Promise.all(items.map(async (item, index) => {
    const { image, ...rest } = item;
    if (!image || !images || index >= IMAGES) return rest;
    const src = await images.resolve(image).catch(() => undefined);
    return src ? { ...rest, image: src } : rest;
  }));
}

export function followups({ read, file, now = () => Date.now(), changed = () => {}, announce, setup, record = () => {}, images, show, ask, act }) {
  // record(event): what happened to each item, for the scorecard (Go topic
  // scorecard): raised, acted, corrected, dismissed or not_now.
  const score = (outcome, item) => { try { record({ at: new Date(now()).toISOString(), outcome, id: item.id, section: item.section, title: item.title }); } catch {} };
  // announced: item ID → when it was first seen; undefined until the first
  // successful check (nothing is announced then).
  let items = [], loadedAt = 0, loading, dismissed = new Map(), dropped = new Map(), asked = new Map(), announced, ready;
  const load = async () => {
    if (!file) return;
    try {
      const saved = JSON.parse(await readFile(file, 'utf8'));
      if (saved?.version === 1 && saved.dismissed && typeof saved.dismissed === 'object') {
        dismissed = new Map(Object.entries(saved.dismissed).filter(([, at]) => Number.isFinite(at)));
      }
      if (saved?.version === 1 && saved.dropped && typeof saved.dropped === 'object') {
        dropped = new Map(Object.entries(saved.dropped).filter(([, mark]) => typeof mark === 'string'));
      }
      if (saved?.version === 1 && saved.asked && typeof saved.asked === 'object') {
        asked = new Map(Object.entries(saved.asked).filter(([, mark]) => typeof mark === 'string'));
      }
      if (saved?.version === 1 && saved.announced && typeof saved.announced === 'object') {
        announced = new Map(Object.entries(saved.announced).filter(([, at]) => Number.isFinite(at)));
      }
    } catch {}
  };
  const save = async () => {
    if (!file) return;
    const kept = Object.fromEntries([...dismissed].filter(([, at]) => now() - at < QUIET));
    await mkdir(dirname(file), { recursive: true, mode: 0o700 });
    const temporary = file + '.' + process.pid + '.tmp';
    await writeFile(temporary, JSON.stringify({ version: 1, dismissed: kept, ...(dropped.size ? { dropped: Object.fromEntries(dropped) } : {}), ...(asked.size ? { asked: Object.fromEntries(asked) } : {}), ...(announced ? { announced: Object.fromEntries(announced) } : {}) }), { mode: 0o600 });
    await rename(temporary, file);
  };
  // New items since the last check: remembered, and announced together.
  const notice = async () => {
    const first = !announced;
    announced ||= new Map();
    const current = new Set(items.map(item => item.id));
    const fresh = visible().filter(item => !announced.has(item.id));
    for (const item of items) if (!announced.has(item.id)) { announced.set(item.id, now()); if (!first) score('raised', item); }
    // Forget items that are gone, so one that comes back is new again.
    let pruned = false;
    for (const id of announced.keys()) if (!current.has(id)) { announced.delete(id); pruned = true; }
    for (const id of dropped.keys()) if (!current.has(id)) { dropped.delete(id); pruned = true; }
    for (const id of asked.keys()) if (!current.has(id)) { asked.delete(id); pruned = true; }
    if (first || fresh.length || pruned) await save().catch(() => {});
    if (!first && fresh.length && announce) {
      try { await announce(fresh); } catch {}
    }
  };
  // Tells the noid which cards are on screen, in order (card-answers.mjs).
  let showing = Promise.resolve(), shownNow;
  const tell = () => {
    const cards = visible(), key = JSON.stringify(cards);
    if (!show || key === shownNow) return showing;
    shownNow = key;
    return showing = showing.then(() => show(cards)).catch(() => { shownNow = undefined; });
  };
  const visible = () => items.filter(item => !(now() - (dismissed.get(item.id) ?? -Infinity) < QUIET) && dropped.get(item.id) !== mark(item)).slice(0, LIMIT);
  // Asks about shown items that have words of their own, once each.
  const speak = async () => {
    if (!ask) return;
    for (const item of visible()) {
      if (!item.say || asked.get(item.id) === mark(item)) continue;
      try { await ask(item.say); } catch { continue; } // tried again on the next check
      asked.set(item.id, mark(item));
      await save().catch(() => {});
    }
  };
  return {
    // The cards the main chat shows now; what is asked in words is not one.
    current() { const shown = visible().filter(item => !ask || !item.say); return shown.length ? { items: shown } : undefined; },
    // Reads the overview again unless it was read in the last ten minutes.
    async refresh(force = false) {
      ready ||= load();
      await ready;
      if (loading) return loading;
      if (!force && now() - loadedAt < REFRESH) return;
      loading = (async () => {
        try {
          await ready;
          const before = JSON.stringify(visible());
          // Setup steps (setup-checklist.mjs) come first, one at a time.
          const steps = setup ? await setup().catch(() => []) : [];
          // Signing in brings a model, so it is not asked for twice.
          const signingIn = steps.some(step => step.id === 'setup:coding');
          items = await withImages([...steps, ...followupItems(await read(), now()).filter(item => !signingIn || item.kind !== 'model')], images);
          loadedAt = now();
          await tell();
          await speak();
          if (JSON.stringify(visible()) !== before) changed();
          await notice();
        } catch {
          loadedAt = now(); // a failing overview is retried later, not on every page load
        } finally { loading = undefined; }
      })();
      return loading;
    },
    // Tells the noid again, after something about the cards changed.
    reshow() { shownNow = undefined; return tell(); },
    // Drops one shown item while it stays as it is.
    async drop(id) {
      ready ||= load();
      await ready;
      const item = visible().find(value => value.id === id);
      if (!item) return;
      dropped.set(id, mark(item));
      score('dismissed', item);
      await save();
      await tell();
      changed();
    },
    // The person said yes to an asked item: do it, and look what comes next. A
    // step that is still open afterwards is asked about again.
    async accept(id) {
      const item = visible().find(value => value.id === id);
      if (!item?.say || !item.action || !act) return;
      score('acted', item);
      try { await act(item.action); }
      catch { await ask?.('I couldn’t do that just now. Tell me to try again whenever you like.').catch(() => {}); return; }
      asked.delete(id);
      await loading; await this.refresh(true);
    },
    // The person took an item up (asked about it, or did a setup step).
    acted(id) { const item = visible().find(value => value.id === id); if (item) score('acted', item); },
    async dismiss(ids) {
      ready ||= load();
      await ready;
      for (const item of visible()) if (Array.isArray(ids) && ids.includes(item.id)) { dismissed.set(item.id, now()); asked.delete(item.id); score('not_now', item); }
      await save();
      await tell();
      changed();
    },
  };
}
