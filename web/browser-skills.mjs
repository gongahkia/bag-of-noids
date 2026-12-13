import { randomUUID } from 'node:crypto';
import { shareableName, shareableSkill } from '../browser-extension/private-text.mjs';

const identity = row => ({ id: row.id, revision: row.revision });
const identified = row => typeof row?.id === 'string' && /^[a-z][a-z0-9-]{0,63}$/.test(row.id) &&
  typeof row.revision === 'string' && /^[0-9a-f]{64}$/.test(row.revision);
const available = row => identified(row) && row.enabled === true && shareableName(row.name);
const unavailable = () => { throw Object.assign(Error('This skill is unavailable. Check its current version in Memory.'), { status: 409 }); };
const denied = () => { throw Object.assign(Error('Allow saved skills in Browser sharing first.'), { status: 403 }); };

// The panel can only pick a skill. All changes belong to the ordinary chat
// consent and Memory controls. Each withdrawal invalidates late reads.
export function browserSkills({ owner, initial, connected, changed, mutable, serialized }) {
  let grant = initial ? randomUUID() : undefined;
  let accessID = randomUUID();
  function check(expected) {
    if (!grant || grant !== expected || !connected()) denied();
  }
  return {
    panel: () => ({ skillGrant: grant }),
    desktop: () => ({ skillAccess: !!grant, accessID }),
    access(body) {
      if (!connected() || body.accessID !== accessID || typeof body.allowed !== 'boolean') denied();
      accessID = randomUUID();
      grant = body.allowed ? randomUUID() : undefined;
      changed();
      return {};
    },
    request(body) {
      const expected = body.grant;
      check(expected);
      if (body.action !== 'list' && body.action !== 'read') denied();
      if (body.action === 'read' && !identified(body)) unavailable();
      return serialized(async () => {
        check(expected);
        mutable();
        const request_id = randomUUID();
        const list = body.action === 'list';
        const result = await owner.personalMemory({ request_id, action: list ? 'skill_list' : 'skill_read', ...(!list && identity(body)) });
        check(expected);
        if (result?.request_id !== request_id || result.error) unavailable();
        const rows = result.skills || [];
        if (list) return { skills: rows.filter(available).slice(0, 64).map(row => ({ ...identity(row), name: row.name })) };
        const [row] = rows;
        if (!available(row) || row.id !== body.id || row.revision !== body.revision || !shareableSkill(row)) unavailable();
        return { skill: { ...identity(row), name: row.name, text: row.text } };
      });
    },
  };
}
