import { randomUUID } from 'node:crypto';
import { shareableName, shareableSkill } from '../browser-extension/private-text.mjs';

const identity = row => ({ id: row.id, revision: row.revision });
const identified = row => typeof row?.id === 'string' && /^[a-z][a-z0-9-]{0,63}$/.test(row.id) &&
  typeof row.revision === 'string' && /^[0-9a-f]{64}$/.test(row.revision);
const available = row => identified(row) && row.enabled === true && shareableName(row.name);
const unavailable = () => { throw Object.assign(Error('This skill is unavailable. Check its current version in Memory.'), { status: 409 }); };
const denied = () => { throw Object.assign(Error('Allow saved skills in Browser sharing first.'), { status: 403 }); };

// One short-lived permission per pairing. Each withdrawal invalidates requests
// already queued, including a late reply after access was granted again.
export function browserSkills({ owner, initial, now, changed, connected, mutable, idle, serialized }) {
  let grant = initial ? randomUUID() : undefined;
  let accessID = randomUUID(), pending, decision;
  function settle(state) {
    decision = { id: pending.id, state };
    pending = undefined;
    changed();
  }
  function expire() {
    if (pending && pending.until <= now()) settle('expired');
  }
  function check(expected) {
    expire();
    if (!grant || grant !== expected || !connected()) denied();
  }
  async function call(expected, action, args = {}) {
    check(expected);
    mutable();
    const request_id = randomUUID();
    const result = await owner.personalMemory({ request_id, action: 'skill_' + action, ...args });
    check(expected);
    if (result?.request_id !== request_id || result.error) unavailable();
    return result.skills || [];
  }
  async function read(expected, query) {
    if (!identified(query)) unavailable();
    const [row] = await call(expected, 'read', identity(query));
    if (!available(row) || row.id !== query.id || row.revision !== query.revision || !shareableSkill(row)) unavailable();
    return { ...identity(row), name: row.name, text: row.text };
  }
  return {
    expire,
    panel() {
      return { skillGrant: grant, skillDecision: decision };
    },
    desktop() {
      return { skillAccess: !!grant, accessID, pendingSkill: pending, skillDecision: decision };
    },
    access(body) {
      if (!connected() || body.accessID !== accessID || typeof body.allowed !== 'boolean') denied();
      accessID = randomUUID();
      grant = body.allowed ? randomUUID() : undefined;
      decision = pending = undefined;
      changed();
      return {};
    },
    request(body) {
      const expected = body.grant;
      check(expected);
      return serialized(async () => {
        check(expected);
        const action = body.action;
        if (action === 'cancel') {
          if (!pending || pending.id !== body.id) unavailable();
          settle('cancelled');
          return {};
        }
        if (action === 'list') {
          const rows = await call(expected, 'list');
          check(expected);
          return { skills: rows.filter(available).slice(0, 64).map(row => ({ ...identity(row), name: row.name })) };
        }
        if (action === 'read') {
          const skill = await read(expected, body);
          check(expected);
          return { skill };
        }
        if (!['create', 'edit', 'forget'].includes(action) || pending || !idle()) unavailable();
        if (action === 'create' && (body.id !== undefined || body.revision !== undefined)) unavailable();
        if (action !== 'forget' && !shareableSkill(body)) unavailable();
        const before = action === 'create' ? undefined : await read(expected, body);
        check(expected);
        if (!idle()) unavailable();
        const change = action === 'forget' ? {} : { name: body.name.trim(), text: body.text.trim() };
        pending = { id: randomUUID(), action, before, ...change, until: now() + 120000 };
        decision = { id: pending.id, state: 'pending' };
        changed();
        return { proposal: pending.id };
      });
    },
    review(body) {
      const expected = grant;
      return serialized(async () => {
        check(expected);
        if (!pending || pending.id !== body.id || typeof body.approved !== 'boolean') unavailable();
        if (!body.approved) {
          settle('declined');
          return {};
        }
        if (!idle()) unavailable();
        const saved = pending;
        const target = saved.before ? identity(saved.before) : {};
        const change = saved.action === 'forget' ? {} : { name: saved.name, text: saved.text };
        // Consume this decision before dispatch. A timeout is never retried.
        settle('saving');
        try {
          const rows = await call(expected, saved.action, { ...target, ...change });
          check(expected);
          if (saved.action !== 'forget' && (!available(rows[0]) || rows[0].name !== change.name ||
              saved.before && rows[0].id !== saved.before.id)) unavailable();
          decision = { id: saved.id, state: saved.action === 'forget' ? 'removed' : 'saved' };
          changed();
          return {};
        } catch {
          if (grant === expected && connected()) {
            decision = { id: saved.id, state: 'check' };
            changed();
          }
          unavailable();
        }
      });
    },
  };
}
