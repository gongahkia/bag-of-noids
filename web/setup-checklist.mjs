// The setup checklist observes setup instead of walking through it: each
// time follow-ups are checked it looks at what is actually true (a coding
// subscription signed in, Gmail and Calendar answering a real read through
// it, a daily brief scheduled, notifications reaching you on this computer
// or a paired phone) and raises only the next missing step, as a
// follow-up with a button that does it. A step that becomes true disappears;
// "Dismiss" leaves a step alone for as long as it stays the same
// (followups.mjs). The Gmail and Calendar read runs at most every six hours,
// or at once after a change in setup.
import { spawn } from 'node:child_process';

const GOOGLE_EVERY = 6 * 60 * 60 * 1000;

// Runs `bag-of-noids setup …` and parses its JSON.
export function runSetup(host, args) {
  return new Promise((resolve, reject) => {
    const child = spawn(host.binary, ['setup', ...args], { cwd: host.workspace,
      env: { ...host.env, BAG_OF_NOIDS_STATE_DIR: host.backendStateRoot }, stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true });
    let output = '', errors = '', failed = false;
    const timer = setTimeout(() => { failed = true; child.kill(); }, 240000); timer.unref?.();
    child.stdout.on('data', chunk => { output += chunk; if (output.length > 256 * 1024) { failed = true; child.kill(); } });
    child.stderr.on('data', chunk => { errors = (errors + chunk).slice(-400); });
    child.on('error', error => { clearTimeout(timer); reject(error); });
    child.on('close', code => {
      clearTimeout(timer);
      if (code !== 0 || failed) return reject(new Error(errors.trim().split('\n').pop() || 'Setup could not be checked.'));
      try { resolve(JSON.parse(output)); } catch { reject(new Error('Setup could not be checked.')); }
    });
  });
}

// notifications(): { desktop, phones } — whether this computer shows
// notifications and how many paired phones can receive them. Without it the
// notifications step is not raised.
export function setupChecklist({ clis, read, notifications, now = () => Date.now(), gotModel = () => {} }) {
  let google, googleAt = -Infinity, modelled = false;
  return {
    // After a setup change, read Gmail and Calendar again on the next check.
    changed() { googleAt = -Infinity; modelled = false; },
    async items() {
      const tools = await clis.list().catch(() => []);
      if (!tools.some(tool => tool.signed_in)) {
        const codex = tools.find(tool => tool.kind === 'codex' && tool.installed);
        if (codex) {
          return [{ id: 'setup:coding', section: 'Setup', kind: 'setup', title: codex.signing_in ? 'Finish signing in' : 'Sign in with ChatGPT', image: 'brand:codex',
            detail: codex.signing_in ? 'Finish in the browser window that opened. This goes away by itself.' : 'Bag of Noids thinks with the ChatGPT plan you already have. Your browser opens to sign in, and then you can start.',
            action: { kind: 'sign-in', label: codex.signing_in ? 'Open it again' : 'Sign in' } }];
        }
        const installed = tools.filter(tool => tool.installed).map(tool => tool.name);
        return [{ id: 'setup:coding', section: 'Setup', kind: 'setup', title: 'Sign in to your coding subscription',
          detail: installed.length ? `Bag of Noids works through your plan. ${installed.join(' or ')} is installed but not signed in.` : 'Bag of Noids works through your Codex or Claude plan. Install Codex or Claude Code, then sign in.',
          action: { kind: 'models-cli', label: 'Sign in…' } }];
      }
      // Signing in is enough: someone who has no model yet gets their plan's.
      if (tools.some(tool => tool.kind === 'codex' && tool.signed_in) && !modelled) {
        const first = await read(['check', '--json']).catch(() => undefined);
        if (first?.model === false) await read(['use-codex']).then(() => gotModel()).catch(() => {});
        modelled = first !== undefined;
      }
      const fresh = now() - googleAt >= GOOGLE_EVERY;
      const status = await read(fresh ? ['check', '--google', '--json'] : ['check', '--json']).catch(() => undefined);
      if (!status) return [];
      if (fresh && Array.isArray(status.google)) { google = status.google; googleAt = now(); }
      if (!status.subscription_google) {
        return [{ id: 'setup:google', section: 'Setup', kind: 'setup', title: 'Use Gmail and Calendar through your subscription',
          detail: 'Briefs and checks can read your mail and calendar through your Codex plan’s own connectors. No Google Cloud project or key is needed.',
          image: 'brand:google', action: { kind: 'use-subscription-google', label: 'Connect' } }];
      }
      const broken = (google || []).filter(check => !check.ok);
      if (broken.length) {
        return [{ id: 'setup:google-check', section: 'Setup', kind: 'setup', title: broken.map(check => check.service).join(' and ') + (broken.length > 1 ? ' aren’t' : ' isn’t') + ' answering yet',
          detail: broken[0].detail.slice(0, 240), image: 'brand:google', action: { kind: 'recheck-google', label: 'Check again' } }];
      }
      if (google?.length && !status.daily_brief) {
        return [{ id: 'setup:brief', section: 'Setup', kind: 'setup', title: 'Want a short brief each morning?',
          detail: 'Each weekday I can read your mail and calendar and tell you what needs you, including any clashes.',
          action: { kind: 'ask', label: 'Yes, set it up', text: 'Set up a daily brief each weekday at 8am: what needs me in my mail and calendar today, and any calendar clashes.' } }];
      }
      const reach = notifications ? await notifications().catch(() => undefined) : undefined;
      if (reach && !reach.desktop && !reach.phones) {
        return [{ id: 'setup:notifications', section: 'Setup', kind: 'setup', title: 'Turn on notifications',
          detail: 'So a brief or a follow-up reaches you when this page is closed. Show them on this computer, or pair your phone in Phone access.',
          action: { kind: 'notifications-on', label: 'Turn on' } }];
      }
      return [];
    },
  };
}
