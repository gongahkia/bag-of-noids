// Pages and buttons that plugins add to the app. The app's own program lists
// them, runs the plugin's sandboxed script and checks what it answers
// (cmd/bag-of-noids/work_plugin_screens.go); this only passes one press
// along and hands the page the checked data.
import { spawn } from 'node:child_process';

const LONGEST = 130000, MOST = 1024 * 1024, AT_ONCE = 12;

function runBinary(host, args, input) { return command(host, ['plugin-screen', ...args], input, 'The plugin did not answer.'); }
// Asks the chat model to draw the person's own noid (work_noid_line.go).
export const drawNoid = (host, words) => command(host, ['noid-line'], words, 'The noid could not be drawn.');
// Noids the person made that were drawn in an older form get a new drawing.
export const drawOldNoids = host => command(host, ['noid-line', 'old'], {}, 'The noids could not be drawn.');

// The summary at the top of the Memory page (about_you.go).
export const aboutYou = (host, have) => command(host, ['about-you'], have, 'No summary this time.');
// A noid for each answer to a question, and its Settings switch (answer_noids.go).
export const drawAnswers = (host, args, words) => command(host, ['answer-noids', ...args], words, 'The noids could not be drawn.');
// The composer's suggested next message and its Settings switch (suggest_reply.go).
export const suggestReply = (host, args, turns) => command(host, ['suggest-reply', ...args], turns && { turns }, 'No suggestion this time.');

// Settings › Daily limit: reads it, or saves a new one (usage daily).
export const dailyLimit = (host, requests) => command(host, ['usage', 'daily', ...(requests === undefined ? [] : [String(requests)])], undefined, 'The daily limit could not be changed.');

function command(host, args, input, silent) {
  return new Promise((resolve, reject) => {
    const child = spawn(host.binary, args, { cwd: host.workspace,
      env: { ...host.env, BAG_OF_NOIDS_STATE_DIR: host.backendStateRoot }, stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true });
    let output = '', problem = '', stopped = false;
    const timer = setTimeout(() => { stopped = true; child.kill(); }, LONGEST); timer.unref?.();
    child.stdout.on('data', chunk => { output += chunk; if (output.length > MOST) { stopped = true; child.kill(); } });
    child.stderr.on('data', chunk => { if (problem.length < 4096) problem += chunk; });
    child.stdin.on('error', () => {});
    child.on('error', error => { clearTimeout(timer); reject(error); });
    child.on('close', code => {
      clearTimeout(timer);
      if (code !== 0 || stopped) return reject(new Error(problem.trim().split('\n').at(-1)?.replace(/^(bag-of-noids|error): */i, '').slice(0, 400) || silent));
      try { resolve(JSON.parse(output)); } catch { reject(new Error(silent)); }
    });
    child.stdin.end(input === undefined ? '' : JSON.stringify(input));
  });
}

const text = (value, most) => typeof value === 'string' && value.length <= most;

export function pluginScreens(host, run = runBinary) {
  let running = 0;
  // One press at a time per plugin: two at once could overwrite each other's
  // saved data.
  const last = new Map();
  return {
    list: () => run(host, ['list']),
    async press(body) {
      if (!text(body.plugin, 64) || !text(body.hash, 64) || !text(body.name, 64) || !['page', 'button'].includes(body.kind) || !['open', 'change', 'press'].includes(body.event) ||
        body.item !== undefined && !text(body.item, 64) || !['undefined', 'boolean'].includes(typeof body.value) && !text(body.value, 2000) ||
        body.draft !== undefined && !text(body.draft, 131072) || body.reply !== undefined && !text(body.reply, 131072)) throw new Error('That press could not be read.');
      if (running >= AT_ONCE) throw new Error('Plugins are still busy. Try again in a moment.');
      running++;
      try {
        const { plugin, hash, kind, name, event, item, value, draft, reply } = body;
        const turn = (last.get(plugin) || Promise.resolve()).then(() => run(host, ['run'], { plugin, hash, kind, name, event, item, value, draft, reply }));
        const settled = turn.catch(() => {});
        last.set(plugin, settled);
        try { return await turn; } finally { if (last.get(plugin) === settled) last.delete(plugin); }
      } finally { running--; }
    },
  };
}
