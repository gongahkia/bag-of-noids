import { activityView } from './activity.mjs';
import { element, prose } from './text.mjs';
import { icon } from './icons.mjs';

const labels = { ConnectorID: 'Account', Recipient: 'To', ReceiptID: 'Receipt', ProviderResourceID: 'Message id', Error: 'Problem' };
const label = name => labels[name] || name.charAt(0).toUpperCase() + name.slice(1).replaceAll('_', ' ');
function facts(values) {
  const list = element('dl', undefined, 'view-facts');
  for (const field of values) list.append(element('dt', label(field.name)), element('dd', field.value));
  return list;
}
// Ids and raw values, for when something has to be looked into. Closed, and last on the page.
function technical(groups) {
  const details = element('details', undefined, 'task-evidence'); details.append(element('summary', 'Technical details'));
  for (const [title, values] of groups) if (values?.length) { if (title) details.append(element('h3', title)); details.append(facts(values)); }
  return details;
}
function button(text, glyph, run) {
  const node = element('button', undefined, 'quiet'); node.type = 'button'; node.append(icon(glyph), element('span', text)); node.addEventListener('click', run); return node;
}
const checks = {
  found: 'Found it in your Sent mail, so it was sent. That doesn’t show whether it arrived or was read.',
  ambiguous: 'Found more than one that could be it, so it’s still not certain. Don’t send it again.',
  unconfirmed: 'Didn’t find it. It may still have been sent, so don’t send it again yet.',
  not_checked: 'This hasn’t been checked yet.',
};
const when = value => { const at = new Date(value); return Number.isNaN(at.getTime()) ? value : at.toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' }); };
export function taskDetailView({ request, id, openChat, reply, decorateFiles, reviewPlans, profileRecovery }) {
  const root = element('section', undefined, 'task-detail-view');
  const body = element('div'), tools = element('div', undefined, 'view-tools');
  const issue = element('p', '', 'hint'); issue.hidden = true; issue.setAttribute('role', 'status');
  let pending = false, generation = 0;
  const refresh = button('Refresh', 'refresh-cw', () => void load()); tools.append(refresh);
  root.append(tools, issue, body);
  async function action(selection, verb, connections, target) {
    if (pending) return;
    pending = true; issue.hidden = true;
    const once = ['check_sent', 'prepare_retry', 'prepare_access'].includes(verb);
    const buttons = [...root.querySelectorAll('button, select')].map(node => [node, node.disabled]); for (const [node] of buttons) node.disabled = true;
    try {
      const result = await request({ op: 'task-control', selection, action: verb, ...(connections !== undefined ? { connections } : {}) });
      if (result.access) return result.access;
      target.replaceChildren(element('p', result.accepted ? 'Making a new plan for you to look over. Nothing has been approved or done again.' : checks[result.check?.status] || 'Finished checking, but it’s still not certain. Don’t send it again yet.', 'hint'));
      if (result.check?.checked_at) target.append(element('p', 'Checked ' + when(result.check.checked_at), 'hint'));
      if (result.check?.provider_id) target.append(technical([['', [{ name: 'ProviderResourceID', value: result.check.provider_id }]]]));
      if (result.accepted) target.append(button('See the plan', 'list-checks', reviewPlans));
    } catch (error) {
      issue.textContent = error.message + (once ? ' Nothing was sent or done again.' : ''); issue.hidden = false;
      if (once) target.replaceChildren(element('p', 'Refresh to see where things stand before you try again.', 'hint'));
    } finally { pending = false; for (const [node, disabled] of buttons) node.disabled = disabled; }
  }
  function confirmation(target, selection, verb, connections, text, yes) {
    const review = element('div', undefined, 'recovery-confirmation');
    review.append(element('p', text, 'hint'), button(yes, 'check', () => { void action(selection, verb, connections, target); }), button('Cancel', 'close', () => review.remove()));
    target.querySelector('.recovery-confirmation')?.remove(); target.append(review);
  }
  function recoveryControls(record, container) {
    if (!record.selection) return;
    const controls = element('div', undefined, 'task-recovery-controls');
    let connections, ready = !record.needs?.length;
    const accessBody = element('div');
    const prepare = button('Try again', 'list-checks', () => confirmation(controls, record.selection, record.needs?.length ? 'prepare_access' : 'prepare_retry', connections,
      'Your noid makes a new plan with the same model, which uses some of your usage. You look it over before anything happens.', 'Make a plan'));
    prepare.disabled = !ready || !record.retrySafe;
    async function reviewAccess() {
      const review = await action(record.selection, 'review_access', connections, accessBody); if (!review) return;
      ready = !!review.ready; connections = review.connections || (review.requirements || []).map(item => item.selected || '');
      accessBody.replaceChildren(element('p', review.summary || (ready ? 'The account is ready.' : 'This account needs attention first.'), 'hint'));
      for (const [index, requirement] of (review.requirements || []).entries()) {
        const field = element('label', 'Account'), select = element('select'); select.setAttribute('aria-label', 'Account ' + (index + 1));
        if (!(requirement.choices || []).some(choice => choice.id === connections[index])) {
          const missing = element('option', connections[index] || 'Choose an account'); missing.value = connections[index]; missing.disabled = true; select.append(missing);
        }
        for (const choice of requirement.choices || []) { const option = element('option', choice.label + (choice.issue ? ' · ' + choice.issue : '')); option.value = choice.id; option.disabled = !!choice.issue; select.append(option); }
        select.value = connections[index]; field.append(select); accessBody.append(field);
        accessBody.append(technical((requirement.choices || []).map(choice => [choice.label, ['destination', 'operation', 'permission'].filter(name => choice[name]).map(name => ({ name, value: choice[name] }))])));
        select.addEventListener('change', () => { ready = false; prepare.disabled = true; connections[index] = select.value; void reviewAccess(); });
      }
      prepare.disabled = !ready || !record.retrySafe;
    }
    if (record.needs?.length) controls.append(button('Choose account', 'link', () => void reviewAccess()), accessBody);
    if (record.retrySafe) controls.append(prepare);
    else controls.append(element('p', 'This can’t be tried again from here, because it may have already sent or changed something. Ask in chat instead.', 'hint'));
    container.append(controls);
  }
  function render(value) {
    const raw = [['', value.identity]];
    const nodes = [element('h3', value.title), element('p', value.state, 'hint')];
    if (!value.connected) nodes.push(element('p', 'This task isn’t connected right now, so this may be out of date.', 'hint'));
    if (!value.current) nodes.push(button('Open task', 'chevron-right', () => openChat(value.id)));
    if (value.summary) { const summary = element('details'); summary.append(element('summary', 'Summary'), element('p', value.summary)); nodes.push(summary); }
    if (value.canReply && reply) nodes.push(button('Reply', 'reply', () => reply(value.id)));
    if (value.history?.length) { const history = element('details', undefined, 'task-history'); history.append(element('summary', 'Messages')); for (const message of value.history) { const row = element('section'); row.append(element('h3', message.role === 'You' ? 'You' : 'Bag of Noids'), prose(message.text)); decorateFiles?.(row, message.run); history.append(row); } nodes.push(history); }
    if (value.artifacts?.length) { const files = element('section'); files.append(element('h3', 'Files')); for (const file of value.artifacts) { const row = element('p', file.name); decorateFiles?.(row, file.run); files.append(row); } nodes.push(files); }
    if (value.activity?.entries?.length) {
      const view = activityView('task-inspection:' + value.id, { remember: false, autoExpand: false });
      view.update({ ...value.activity, entries: value.activity.entries.map(step => ({ ...step, kind: step.tool ? 'tool' : 'status' })) }, { active: value.activity.active, waiting: value.activity.state === 'waiting', disconnected: !value.connected });
      nodes.push(view.element);
    }
    for (const notice of value.notices || []) nodes.push(element('p', notice, 'hint'));
    for (const record of value.records || []) {
      const row = element('section', undefined, 'recovery-record'); row.append(element('h3', record.title), element('p', record.state, 'hint'));
      for (const text of [record.detail, record.repair]) if (text) row.append(element('p', text, 'hint'));
      raw.push([record.title, record.fields]); recoveryControls(record, row); nodes.push(row);
    }
    for (const receipt of value.receipts || []) {
      const row = element('section', undefined, 'recovery-record'); row.append(element('h3', receipt.title));
      if (receipt.about) row.append(element('p', receipt.about));
      row.append(element('p', receipt.state, 'hint'));
      if (receipt.live) row.append(element('p', 'This is still going. Losing the connection doesn’t mean it failed.', 'hint'));
      if (receipt.uncertain) row.append(element('p', 'This may or may not have gone through. Check before you do it again.', 'hint'));
      raw.push([receipt.title, receipt.fields]);
      if (receipt.selection) {
        const controls = element('div', undefined, 'task-recovery-controls');
        controls.append(button('Check Sent mail', 'mail', () => confirmation(controls, receipt.selection, 'check_sent', undefined, 'Look for this email in your Gmail Sent folder? This never sends anything.', 'Look now')), button('Last check', 'history', () => void action(receipt.selection, 'inspect', undefined, controls)));
        row.append(controls);
      }
      nodes.push(row);
    }
    if (value.plans?.length) nodes.push(button('See the plan', 'list-checks', reviewPlans));
    if (!value.history?.length && !value.activity?.entries?.length && !value.records?.length && !value.receipts?.length) nodes.push(element('p', 'Nothing here needs you.', 'hint'));
    const more = technical(raw); if (profileRecovery) more.append(button('Repair setup', 'settings', profileRecovery));
    nodes.push(more); body.replaceChildren(...nodes);
  }
  async function load() {
    if (pending) return;
    const owned = ++generation; refresh.disabled = true; issue.hidden = true;
    try { const value = await request({ op: 'task-inspect', id }); if (owned === generation) render(value); }
    catch (error) { if (owned === generation) { issue.textContent = error.message; issue.hidden = false; } }
    finally { if (owned === generation) refresh.disabled = false; }
  }
  return { element: root, load };
}
