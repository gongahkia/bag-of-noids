// "Do this regularly…": turns something that worked in a chat into a routine.
// The person picks how often and when; this writes a plain request (with the
// exact cron line and time zone) that goes to the assistant, which proposes
// the scheduled check through the usual review. Nothing is scheduled until
// the person approves that review.
// Plain DOM only, so the schedule rules also load outside a browser (tests).
function element(tag, text, className) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
}

export const DAYS = Object.freeze(['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']);
export const EVERY = Object.freeze({ day: 'Every day', weekday: 'Every weekday', week: 'Every week', month: 'Every month' });

// A choice: { every: day|weekday|week|month, day: 0-6 (week), date: 1-28
// (month), time: 'HH:MM' }. Returns a normalised copy or throws.
export function routineChoice(value = {}) {
  const every = Object.hasOwn(EVERY, value.every) ? value.every : 'week';
  const match = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(String(value.time ?? '09:00'));
  if (!match) throw new Error('Choose a time like 09:00.');
  const day = Number.isInteger(Number(value.day)) && Number(value.day) >= 0 && Number(value.day) <= 6 ? Number(value.day) : 1;
  const date = Number.isInteger(Number(value.date)) && Number(value.date) >= 1 && Number(value.date) <= 28 ? Number(value.date) : 1;
  return { every, day, date, time: match[0] };
}

// Standard five-field cron: minute hour day-of-month month day-of-week.
export function routineCron(value) {
  const { every, day, date, time } = routineChoice(value);
  const [hour, minute] = time.split(':').map(Number);
  const tail = every === 'day' ? '* * *' : every === 'weekday' ? '* * 1-5' : every === 'week' ? `* * ${day}` : `${date} * *`;
  return `${minute} ${hour} ${tail}`;
}

const ordinal = n => n + (n % 10 === 1 && n !== 11 ? 'st' : n % 10 === 2 && n !== 12 ? 'nd' : n % 10 === 3 && n !== 13 ? 'rd' : 'th');

export function routineLabel(value) {
  const { every, day, date, time } = routineChoice(value);
  const when = every === 'day' ? 'every day' : every === 'weekday' ? 'every weekday' : every === 'week' ? `every ${DAYS[day]}` : `on the ${ordinal(date)} of every month`;
  return `${when} at ${time}`;
}

// The message sent to the assistant. The request is quoted as written.
export function routineRequest(request, value, timezone) {
  const text = String(request || '').trim().slice(0, 4000);
  if (!text) throw new Error('This response has no request to repeat.');
  const zone = typeof timezone === 'string' && /^[A-Za-z_]+(\/[A-Za-z0-9_+-]+)*$/.test(timezone) ? timezone : 'UTC';
  return `Make this a routine: ${routineLabel(value)} (${zone}; cron "${routineCron(value)}"), do again what I asked here:\n\n> ` +
    text.split('\n').join('\n> ') + '\n\nPropose it as a scheduled check for me to review.';
}

// The picker. Resolves to the message text, or undefined if cancelled.
export function chooseRoutine({ request, doc = document, timezone = Intl.DateTimeFormat().resolvedOptions().timeZone, now = new Date() }) {
  return new Promise(resolve => {
    const dialog = doc.createElement('dialog');
    dialog.className = 'routine-dialog';
    dialog.setAttribute('aria-labelledby', 'routine-title');
    const title = element('h2', 'Do this regularly');
    title.id = 'routine-title';
    const quote = element('blockquote', request.length > 240 ? request.slice(0, 240) + '…' : request, 'routine-request');
    const form = doc.createElement('form');
    form.method = 'dialog';
    const field = (label, control) => { const wrap = element('label', undefined, 'routine-field'); control.setAttribute('aria-label', label); wrap.append(element('span', label), control); return wrap; };
    const select = (options, value) => { const node = doc.createElement('select'); for (const [key, text] of options) { const option = doc.createElement('option'); option.value = key; option.textContent = text; node.append(option); } node.value = String(value); return node; };
    const every = select(Object.entries(EVERY), 'week');
    const day = select(DAYS.map((name, index) => [index, name]), now.getDay());
    const date = select(Array.from({ length: 28 }, (_, index) => [index + 1, ordinal(index + 1)]), Math.min(now.getDate(), 28));
    const time = doc.createElement('input');
    time.type = 'time'; time.value = '09:00'; time.required = true;
    const dayField = field('On', day), dateField = field('On the', date);
    const summary = element('p', '', 'routine-summary hint');
    summary.setAttribute('aria-live', 'polite');
    const note = element('p', `Times are in ${timezone}. Hot Cross Buns will propose the scheduled check; nothing runs until you approve it.`, 'hint');
    const issue = element('p', '', 'routine-issue');
    issue.setAttribute('role', 'alert');
    const choice = () => ({ every: every.value, day: day.value, date: date.value, time: time.value });
    const update = () => {
      dayField.hidden = every.value !== 'week';
      dateField.hidden = every.value !== 'month';
      try { summary.textContent = 'Runs ' + routineLabel(choice()) + '.'; issue.textContent = ''; } catch (error) { summary.textContent = ''; issue.textContent = error.message; }
    };
    for (const control of [every, day, date, time]) control.addEventListener('input', update);
    const actions = element('div', undefined, 'routine-actions');
    const cancel = element('button', 'Cancel', 'quiet'); cancel.type = 'button';
    const confirm = element('button', 'Ask to schedule it', 'primary'); confirm.type = 'submit';
    actions.append(cancel, confirm);
    form.append(field('How often', every), dayField, dateField, field('At', time), summary, note, issue, actions);
    dialog.append(title, quote, form);
    let result;
    form.addEventListener('submit', event => {
      try { result = routineRequest(request, choice(), timezone); }
      catch (error) { event.preventDefault(); issue.textContent = error.message; }
    });
    cancel.addEventListener('click', () => dialog.close());
    dialog.addEventListener('close', () => { dialog.remove(); resolve(result); });
    doc.body.append(dialog);
    update();
    dialog.showModal();
    every.focus();
  });
}
