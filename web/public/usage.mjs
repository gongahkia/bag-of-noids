// Settings › Usage: how much was asked of the chat models in one period. Every
// number on the page follows the period; days are on this computer's clock.
import { element } from './text.mjs';
import { icon } from './icons.mjs';
import { pageNoid } from './page-noids.mjs';
import { providerBrand, brandIcon, providerLabel } from './brands.mjs';

const number = value => new Intl.NumberFormat().format(value || 0);
const short = value => new Intl.NumberFormat(undefined, { notation: 'compact', maximumFractionDigits: 1 }).format(value || 0);
const DAY = 864e5, noon = day => Date.parse(day + 'T12:00:00Z'), key = time => new Date(time).toISOString().slice(0, 10);
const dayLabel = (time, options = { month: 'short', day: 'numeric' }) => new Date(time).toLocaleDateString(undefined, { ...options, timeZone: 'UTC' });
const work = { chat: 'Chat', work: 'Tasks', background: 'Scheduled runs', routing: 'Reading your messages', retrieval: 'Finding things', code: 'Coding', voice: 'Voice', search: 'Web search', memory_synthesis: 'Memory' };
const workNoids = { chat: 'chats', work: 'task', background: 'scheduled', routing: 'accounts', retrieval: 'search', code: 'server', voice: 'voice', search: 'browser', memory_synthesis: 'memory' };
const periods = [['day', 'Today'], ['week', 'Last 7 days'], ['month', 'Last 30 days'], ['last', 'Last month']];

// The points of a period, `back` steps before the current one.
export function usagePeriod(usage, period, back = 0) {
  const today = noon(usage.today), days = new Map((usage.days || []).map(day => [day.day, day])), first = usage.days?.[0]?.day || usage.today;
  let from, to, range;
  if (period === 'day') { from = to = today - back * DAY; range = back === 0 ? 'Today' : back === 1 ? 'Yesterday' : dayLabel(from); }
  else if (period === 'last') {
    const now = new Date(today);
    from = Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - 1 - back, 1, 12); to = Date.UTC(now.getUTCFullYear(), now.getUTCMonth() - back, 0, 12);
    range = dayLabel(from, { month: 'long', year: 'numeric' });
  } else { const size = period === 'week' ? 7 : 30; to = today - back * size * DAY; from = to - (size - 1) * DAY; range = dayLabel(from) + ' – ' + dayLabel(to); }
  const shown = []; for (let at = from; at <= to; at += DAY) shown.push([at, days.get(key(at))]);
  const points = period === 'day'
    ? Array.from({ length: back ? 24 : new Date().getHours() + 1 }, (_, hour) => ({ name: String(hour).padStart(2, '0') + ':00', requests: shown[0][1]?.hour_requests[hour] || 0, tokens: shown[0][1]?.hour_tokens[hour] || 0 }))
    : shown.map(([at, day]) => ({ name: dayLabel(at), requests: day?.requests || 0, tokens: day?.tokens || 0 }));
  const total = { requests: 0, tokens: 0, failed: 0 }, providers = new Map(), categories = new Map();
  for (const [, day] of shown) if (day) {
    for (const name in total) total[name] += day[name] || 0;
    for (const row of day.providers || []) { const sum = providers.get(row.name) || { requests: 0, tokens: 0 }; sum.requests += row.requests; sum.tokens += row.tokens; providers.set(row.name, sum); }
    for (const [name, count] of Object.entries(day.categories || {})) categories.set(name, (categories.get(name) || 0) + count);
  }
  const sorted = map => [...map].sort((a, b) => (b[1].requests ?? b[1]) - (a[1].requests ?? a[1]) || a[0].localeCompare(b[0]));
  return { range, points, total, providers: sorted(providers), categories: sorted(categories), earlier: from > noon(first) };
}

// A line through every point that never rises above or dips below the numbers.
function smooth(at) {
  const slope = at.map((p, i) => {
    if (!i || i === at.length - 1) return 0;
    const a = (p[1] - at[i - 1][1]) / (p[0] - at[i - 1][0]), b = (at[i + 1][1] - p[1]) / (at[i + 1][0] - p[0]);
    return a * b <= 0 ? 0 : 2 * a * b / (a + b);
  });
  return at.map((p, i) => {
    if (!i) return 'M' + p.map(n => n.toFixed(1)).join(' ');
    const q = at[i - 1], w = (p[0] - q[0]) / 3;
    return 'C' + [q[0] + w, q[1] + slope[i - 1] * w, p[0] - w, p[1] - slope[i] * w, p[0], p[1]].map(n => n.toFixed(1)).join(' ');
  }).join(' ');
}
const SVG = 'http://www.w3.org/2000/svg';
function shape(tag, attributes) { const node = document.createElementNS(SVG, tag); for (const [name, value] of Object.entries(attributes)) node.setAttribute(name, value); return node; }

function usageChart({ points }, metric, label) {
  const values = points.map(point => point[metric]), peak = Math.max(1, ...values), unit = 10 ** Math.floor(Math.log10(peak));
  const top = Math.max(2, [1, 2, 4, 6, 8, 10].map(k => k * unit).find(k => k >= peak)), last = points.length - 1;
  const x = i => last ? i / last * 100 : 50, y = value => 180 - value / top * 170, at = values.map((value, i) => [x(i) * 10, y(value)]);
  const place = (node, i) => { node.style.left = x(i) + '%'; node.dataset.edge = x(i) < 6 ? 'start' : x(i) > 94 ? 'end' : ''; return node; };
  const root = element('div', undefined, 'usage-chart'), scale = element('div', undefined, 'usage-scale'), plot = element('div', undefined, 'usage-plot'), names = element('div', undefined, 'usage-names');
  root.setAttribute('role', 'img'); root.setAttribute('aria-label', label);
  for (const value of [top, top / 2, 0]) {
    const tick = element('span', short(value)), rule = element('i'); tick.style.top = rule.style.top = y(value) + 'px'; scale.append(tick); plot.append(rule);
  }
  const svg = shape('svg', { viewBox: '0 0 1000 180', preserveAspectRatio: 'none', 'aria-hidden': 'true' }), line = smooth(at);
  if (last) svg.append(shape('path', { d: `${line} L${at[last][0]} 180 L${at[0][0]} 180 Z`, class: 'usage-area' }), shape('path', { d: line, class: 'usage-line' }));
  plot.append(svg);
  const guide = element('b', undefined, 'usage-guide'), dot = element('b', undefined, 'usage-dot'), tip = element('div', undefined, 'usage-tip'), hover = [guide, dot, tip];
  const show = i => { for (const node of hover) { place(node, i).hidden = false; } dot.style.top = y(values[i]) + 'px'; tip.replaceChildren(element('strong', number(values[i]) + ' ' + metric), ' ' + points[i].name); };
  const hide = () => { for (const node of hover) node.hidden = true; if (!last) { place(dot, 0).hidden = false; dot.style.top = y(values[0]) + 'px'; } };
  plot.append(...hover); hide();
  plot.addEventListener('pointermove', event => { const box = plot.getBoundingClientRect(); show(Math.max(0, Math.min(last, Math.round((event.clientX - box.left) / box.width * last)))); });
  plot.addEventListener('pointerleave', hide);
  const step = Math.max(1, Math.ceil(points.length / 7));
  points.forEach((point, i) => { if ((last - i) % step === 0) names.append(place(element('span', point.name), i)); });
  root.append(scale, plot, names); return root;
}

function choices(label, options, pick) {
  const root = element('div', undefined, 'usage-choices'), buttons = new Map(); root.setAttribute('role', 'group'); root.setAttribute('aria-label', label);
  for (const [id, text] of options) { const button = element('button', text); button.type = 'button'; button.addEventListener('click', () => pick(id)); buttons.set(id, button); root.append(button); }
  return { root, set: chosen => { for (const [id, button] of buttons) button.setAttribute('aria-pressed', String(id === chosen)); } };
}
function shares(title, rows, total, empty) {
  const root = element('section', undefined, 'usage-shares'); root.append(element('h3', title));
  for (const [mark, name, count] of rows) {
    const row = element('div', undefined, 'usage-share'), label = element('span'), track = element('div', undefined, 'usage-track'), bar = element('div');
    if (mark) label.append(mark); label.append(name); bar.style.width = Math.min(100, count / Math.max(1, total) * 100) + '%'; track.append(bar);
    row.append(label, element('small', number(count) + (count === 1 ? ' request' : ' requests')), track); root.append(row);
  }
  if (!rows.length) root.append(element('p', empty, 'hint'));
  return root;
}

// Kept while the page is drawn again with new numbers.
let chosen = { period: 'week', back: 0, metric: 'requests' };
export function usageView(usage, start = chosen, resume) {
  chosen = { ...start };
  const root = element('div', undefined, 'usage-dashboard'), bar = element('div', undefined, 'usage-period'), body = element('div', undefined, 'usage-body');
  const change = next => { chosen = { ...chosen, ...next }; draw(); };
  const period = choices('Period', periods, id => change({ period: id, back: 0 }));
  const arrow = (label, glyph, by) => { const node = element('button', undefined, 'quiet icon-button'); node.type = 'button'; node.setAttribute('aria-label', label); node.append(icon(glyph)); node.addEventListener('click', () => change({ back: chosen.back + by })); return node; };
  const earlier = arrow('Earlier', 'chevron-left', 1), later = arrow('Later', 'chevron-right', -1), range = element('span'), step = element('div', undefined, 'usage-step');
  range.setAttribute('aria-live', 'polite'); step.append(earlier, range, later); bar.append(period.root, step); root.append(bar);
  if (usage.paused) {
    const note = element('p', 'New messages are paused. ', 'usage-paused');
    if (resume) { const go = element('button', 'Resume', 'quiet'); go.type = 'button'; go.addEventListener('click', () => { go.disabled = true; resume(); }); note.append(go); }
    root.append(note);
  }
  root.append(body);
  function draw() {
    const shown = usagePeriod(usage, chosen.period, chosen.back), title = chosen.period === 'day' ? 'By hour' : 'By day';
    period.set(chosen.period); range.textContent = shown.range; earlier.disabled = !shown.earlier; later.disabled = chosen.back === 0;
    const metrics = element('div', undefined, 'usage-metrics');
    for (const [label, value] of [['Requests', number(shown.total.requests)], ['Tokens', short(shown.total.tokens)], ['Failed', number(shown.total.failed)]]) { const box = element('div', undefined, 'usage-metric'); box.append(element('span', label), element('strong', value)); metrics.append(box); }
    const trend = element('section', undefined, 'usage-trend'), head = element('div', undefined, 'usage-section-head'), metric = choices('Chart metric', [['requests', 'Requests'], ['tokens', 'Tokens']], id => change({ metric: id }));
    metric.set(chosen.metric); head.append(element('h3', title), metric.root);
    const table = element('table', undefined, 'sr-only'), names = element('tr'); table.append(element('caption', title + ', ' + shown.range), names); for (const text of ['When', 'Requests', 'Tokens']) names.append(element('th', text));
    for (const point of shown.points) { const row = element('tr'); for (const text of [point.name, number(point.requests), number(point.tokens)]) row.append(element('td', text)); table.append(row); }
    trend.append(head, usageChart(shown, chosen.metric, `${chosen.metric === 'tokens' ? 'Tokens' : 'Requests'} ${title.toLowerCase()}, ${shown.range}`), table);
    const models = shown.providers.map(([name, sum]) => { const [id, ...model] = name.split('/'); return [brandIcon(providerBrand(id)), name ? providerLabel(id) + (model.length ? ' · ' + model.join('/') : '') : 'Other', sum.requests]; });
    body.replaceChildren(metrics, trend, shares('Providers & models', models, shown.total.requests, 'Nothing in this period.'),
      shares('Where requests went', shown.categories.map(([name, count]) => [pageNoid(workNoids[name] || 'other'), work[name] || name, count]), shown.total.requests, 'Nothing in this period.'));
  }
  draw(); return root;
}
