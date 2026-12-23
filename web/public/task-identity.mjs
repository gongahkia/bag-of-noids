import { lookFor, taskMood } from './noid-look.mjs';
import { mountNoid, noidElement, noidIcon, SMALL } from './noid.mjs';

// Each task has its own noid, worked out from the task's id, so it is the same
// on every screen and after a reload. A given look (one of the person's own
// noids) is used instead. A task that is under way moves.
export function taskNoid(id, { look, state = '' } = {}) {
  const value = look?.line || look?.points ? look : lookFor(id || 'task'), mood = taskMood(state);
  if (mood === 'idle' || typeof matchMedia !== 'function' || matchMedia('(prefers-reduced-motion: reduce)').matches) return noidIcon(value, { mood });
  const svg = noidElement(); svg.setAttribute('class', 'noid-icon');
  mountNoid(svg, { look: value, mood, follow: false, weight: SMALL });
  return svg;
}
