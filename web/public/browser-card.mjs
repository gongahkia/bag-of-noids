import { button, el } from './browser-activity.mjs';

// A card at the end of the conversation while tabs are shared: what Noids is
// doing, the steps so far, the latest approved capture and a way to bring the
// tab forward. It shows only what the sharing session already reports.
const done = {
  snapshot: 'read page', navigate: 'opened', click: 'clicked', fill: 'filled in', select: 'chose',
  press: 'pressed a key', screenshot: 'captured page', download: 'downloaded', upload: 'uploaded',
};
const doing = {
  snapshot: 'Reading the page', navigate: 'Opening a page', click: 'Clicking', fill: 'Filling in a field',
  select: 'Choosing an option', press: 'Pressing a key', screenshot: 'Capturing the page',
  download: 'Downloading', upload: 'Uploading',
};

const style = `
.noids-card{margin:14px 0 6px;padding:12px 14px;border-radius:14px;border:1px solid #54cead66;background:var(--surface,#fff);display:grid;gap:8px}
.noids-card-head{display:flex;gap:8px;align-items:baseline;flex-wrap:wrap}
.noids-card-now{color:var(--muted,#667);font-size:.92em}
.noids-card-summary{all:unset;cursor:pointer;color:var(--muted,#667);font-size:.92em;justify-self:start}
.noids-card-summary:disabled{cursor:default}
.noids-card-summary:focus-visible{outline:2px solid #54cead;border-radius:4px}
.noids-card-steps{margin:0;padding-left:20px;font-size:.9em;color:var(--muted,#667)}
.noids-card-picture{width:100%;max-height:200px;object-fit:cover;object-position:top;border-radius:10px;border:1px solid #0001;background:#f6f7f8;cursor:zoom-in}
.noids-card-picture[data-full]{max-height:none;object-fit:contain;cursor:zoom-out}
.noids-card-head>button.noids-quiet{margin-left:auto}`;

export function browserCard({ request, anchor }) {
  if (!document.getElementById('noids-card-style')) {
    const sheet = document.createElement('style');
    sheet.id = 'noids-card-style';
    sheet.textContent = style;
    document.head.append(sheet);
  }
  const card = el('section', '', 'noids-card');
  card.setAttribute('aria-label', 'Shared browser');
  const head = el('div', '', 'noids-card-head');
  const now = el('span', '', 'noids-card-now');
  head.append(el('strong', 'Browser'), now);
  const summary = el('button', '', 'noids-card-summary');
  summary.type = 'button';
  summary.setAttribute('aria-expanded', 'false');
  const steps = el('ol', '', 'noids-card-steps');
  steps.hidden = true;
  summary.addEventListener('click', () => {
    steps.hidden = !steps.hidden;
    summary.setAttribute('aria-expanded', String(!steps.hidden));
  });
  const picture = el('img', '', 'noids-card-picture');
  picture.alt = 'Latest approved capture of a shared tab';
  picture.hidden = true;
  // A preview strip by default; a click shows the whole capture.
  picture.addEventListener('click', () => picture.toggleAttribute('data-full'));
  const show = button('Show tab', () => focus(), 'noids-quiet');
  head.append(show);
  card.append(head, summary, steps, picture);
  card.hidden = true;
  anchor.after(card);
  let state = {}, shown, loading;

  const site = tab => { try { return new URL(state.tabs.find(item => item.id === tab)?.url).host; } catch { return ''; } };
  const label = tab => {
    const index = state.tabs?.findIndex(item => item.id === tab) ?? -1;
    return index < 0 ? '' : 'Tab ' + (index + 1) + ' · ' + site(tab);
  };
  async function focus() {
    const tab = state.activity?.tab || state.preview?.tab || state.tabs?.[0]?.id;
    if (tab) await request({ op: 'focus', session: state.session, tab }).catch(() => {});
  }
  async function load() {
    const { at, session } = state.preview || {};
    if (!at || at === shown || loading) return;
    loading = true;
    try {
      const { png } = await request({ op: 'preview', session });
      if (state.preview?.at === at && /^[A-Za-z0-9+/=]+$/.test(png)) {
        picture.src = 'data:image/png;base64,' + png;
        picture.hidden = false;
        shown = at;
      }
    } catch {} finally { loading = false; }
  }
  function update(value) {
    const next = value || {};
    // After sharing ends the card stays as a record of what happened, with
    // the tabs it named, until another session starts or the panel unpairs.
    const ended = !next.session && !!state.session;
    if (!next.paired || next.session && state.sessionId && next.session !== state.sessionId) clear();
    if (!next.paired || !next.session && !ended && card.hidden) { card.hidden = true; state = next; return; }
    const sessionId = next.session || state.sessionId;
    state = next.session ? next : { ...next, tabs: state.tabs, ended: true };
    state.sessionId = sessionId;
    if (state.preview && state.preview.session !== sessionId) state.preview = undefined;
    card.hidden = false;
    show.hidden = !!state.ended;
    const action = state.activity?.action;
    now.textContent = state.ended ? 'Finished · tabs no longer shared' : state.paused ? 'Paused · you’re in control' : state.review ? 'Waiting for your approval' :
      action ? [doing[action] || 'Working', label(state.activity.tab)].filter(Boolean).join(' · ') :
      state.running ? 'Working' : 'Ready';
    // Only steps since the latest share belong to this card.
    const all = state.history || [];
    const history = all.slice(all.findLastIndex(item => item.action === 'share') + 1).filter(item => done[item.action]);
    const verbs = [...new Set(history.map(item => done[item.action]))];
    const text = verbs.length ? verbs.join(', ') + ' in ' + history.length + (history.length === 1 ? ' step' : ' steps') : 'No steps yet';
    summary.textContent = text[0].toUpperCase() + text.slice(1) + (history.length ? ' ›' : '');
    summary.disabled = !history.length;
    steps.replaceChildren(...history.map(item => el('li', [doing[item.action], label(item.tab), item.status === 'observed' ? '' : item.status].filter(Boolean).join(' · '))));
    if (!state.preview) { picture.hidden = true; picture.removeAttribute('src'); shown = undefined; }
    void load();
  }
  function clear() {
    picture.hidden = true; picture.removeAttribute('src'); shown = undefined;
    steps.hidden = true; summary.setAttribute('aria-expanded', 'false');
  }
  return { update };
}
