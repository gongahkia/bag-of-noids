// The shapes a noid can have. Every noid is one bold thing in one colour with two
// eyes. A drawing is a list of pieces joined by "/", in a square from 0 0 (top
// left) to 100 100:
//   50 9, 64 13, 72 23!   a filled outline, closed by itself. The edge is a
//                         smooth curve through the points; "!" makes a sharp corner
//   o 50 40 20 15         a filled oval: its middle, then how far it reaches
//                         sideways and up
//   ~ 20 60, 50 66        a darker line on top, or "~ o …" for a darker ring
//   @ 38 44, 62 44        the eyes, which sit on the filled part
// The filled pieces melt into one silhouette. Bag of Noids draws new ones in the
// same form (cmd/bag-of-noids/work_noid_line.go); these are its examples too.
export const SHAPES = Object.freeze([
  // id, label, what it stands for, points, plain: it stands for no job in particular
  { id: 'bag', label: 'Bag', reason: 'a bag tied at the neck, with everyone inside',
    points: '22 46, 12 68, 20 88, 50 94, 80 88, 88 68, 78 46, 62 33!, 38 33! / 38 34!, 26 12!, 40 18!, 50 8!, 60 18!, 74 12!, 62 34! / ~ 36 34, 50 38, 64 34 / @ 38 62, 62 62' },
  { id: 'pebble', label: 'Pebble', reason: 'a smooth pebble', plain: true,
    points: '12 60, 18 34, 44 16, 74 22, 90 50, 82 76, 54 86, 24 80 / @ 38 48, 62 48' },
  { id: 'cloud', label: 'Cloud', reason: 'a passing cloud', plain: true,
    points: 'o 26 60 20 18 / o 50 42 25 24 / o 75 60 19 18 / 26 78!, 76 78!, 76 50!, 26 50! / @ 40 54, 62 54' },
  { id: 'star', label: 'Star', reason: 'a star', plain: true,
    points: '50 8!, 64 34!, 93 38!, 72 59!, 77 88!, 50 75!, 23 88!, 28 59!, 7 38!, 36 34! / @ 41 50, 59 50' },
  { id: 'drop', label: 'Drop', reason: 'a drop of water', plain: true,
    points: '50 4!, 68 34, 82 62, 72 86, 50 94, 28 86, 18 62, 32 34 / @ 38 62, 62 62' },
  { id: 'flower', label: 'Flower', reason: 'a flower with six petals', plain: true,
    points: '50 7, 64 24, 87 29, 79 50, 87 71, 64 76, 50 93, 36 76, 13 71, 21 50, 13 29, 36 24 / @ 39 48, 61 48' },
  { id: 'bean', label: 'Bean', reason: 'a jumping bean', plain: true,
    points: '30 12, 54 9, 70 24, 72 44, 86 62, 82 84, 60 92, 36 84, 22 62, 15 34 / @ 34 36, 56 33' },
  { id: 'wisp', label: 'Wisp', reason: 'a little wisp', plain: true,
    points: '50 7, 78 20, 86 52, 86 92!, 68 80!, 50 92!, 32 80!, 14 92!, 14 52, 22 20 / @ 38 42, 62 42' },
  { id: 'mushroom', label: 'Mushroom', reason: 'a mushroom', plain: true,
    points: '6 50, 16 22, 50 8, 84 22, 94 50, 72 58, 28 58 / 33 52!, 67 52!, 72 88, 50 93, 28 88 / @ 41 71, 59 71' },
  { id: 'jelly', label: 'Jellyfish', reason: 'a jellyfish drifting along', plain: true,
    points: '8 74, 14 40, 30 16, 50 10, 70 16, 86 40, 92 74, 78 92, 64 78, 50 92, 36 78, 22 92 / @ 38 46, 62 46' },
  { id: 'loaf', label: 'Loaf', reason: 'a loaf of bread',
    points: '15 46!, 6 32, 20 14, 50 9, 80 14, 94 32, 85 46!, 85 88!, 15 88! / ~ 36 18, 32 27 / ~ 54 16, 50 25 / ~ 72 19, 68 28 / @ 37 54, 63 54' },
  { id: 'magnifier', label: 'Magnifier', reason: 'a magnifying glass, for looking closely',
    points: 'o 40 40 33 33 / 56 66!, 66 56!, 94 82!, 82 94! / ~ o 40 40 24 24 / @ 30 40, 50 40' },
  { id: 'check', label: 'Tick', reason: 'a badge with a tick: gone over and checked',
    points: 'o 50 50 43 43 / ~ 33 68!, 46 79!, 69 62! / @ 36 40, 64 40' },
  { id: 'shield', label: 'Shield', reason: 'a shield, for keeping things safe',
    points: '50 5!, 88 18!, 88 50, 72 78, 50 95!, 28 78, 12 50, 12 18! / @ 37 42, 63 42' },
  { id: 'clock', label: 'Alarm clock', reason: 'an alarm clock keeping time',
    points: 'o 50 54 37 37 / o 22 18 13 12 / o 78 18 13 12 / 26 80!, 34 86!, 22 97!, 16 92! / 74 80!, 66 86!, 78 97!, 84 92! / ~ 50 60!, 50 76!, 62 80! / @ 37 46, 63 46' },
  { id: 'calendar', label: 'Calendar', reason: 'a calendar page',
    points: '10 18!, 90 18!, 90 92!, 10 92! / 25 6!, 35 6!, 35 24!, 25 24! / 65 6!, 75 6!, 75 24!, 65 24! / ~ 12 37, 88 37 / @ 37 62, 63 62' },
  { id: 'envelope', label: 'Envelope', reason: 'an envelope with a letter in it',
    points: '7 20!, 93 20!, 93 82!, 7 82! / ~ 9 22!, 50 52!, 91 22! / @ 34 64, 66 64' },
  { id: 'bubble', label: 'Speech bubble', reason: 'a speech bubble with something to say',
    points: '50 9, 80 17, 94 41, 80 66, 50 74, 20 66, 6 41, 20 17 / 22 60!, 18 93!, 50 70! / @ 37 41, 63 41' },
  { id: 'house', label: 'House', reason: 'a house with its door shut',
    points: '5 48!, 50 7!, 95 48! / 17 44!, 83 44!, 83 91!, 17 91! / ~ 41 89!, 41 71!, 59 71!, 59 89! / @ 36 54, 64 54' },
  { id: 'plane', label: 'Paper plane', reason: 'a paper plane on its way',
    points: '95 9!, 4 44!, 34 58!, 42 92!, 55 71!, 77 85! / ~ 35 57, 86 17 / @ 61 58, 77 53' },
  { id: 'route', label: 'Map pin', reason: 'a pin on a map',
    points: '50 95!, 27 62, 15 38, 25 14, 50 5, 75 14, 85 38, 73 62 / @ 37 37, 63 37' },
  { id: 'car', label: 'Car', reason: 'a small car',
    points: '5 54!, 17 50!, 29 24!, 69 24!, 83 50!, 95 56!, 95 76!, 5 76! / o 26 78 12 12 / o 75 78 12 12 / ~ 8 62, 92 62 / @ 39 42, 61 42' },
  { id: 'book', label: 'Open book', reason: 'an open book',
    points: '50 24!, 30 14, 5 18!, 5 78!, 30 75, 50 86!, 70 75, 95 78!, 95 18!, 70 14 / ~ 50 27, 50 83 / @ 30 45, 70 45' },
  { id: 'pen', label: 'Pencil', reason: 'a pencil ready to write',
    points: '70 5!, 95 30!, 37 88!, 7 93!, 12 63! / ~ 15 65!, 35 85! / ~ 61 17, 83 39 / @ 42 53, 59 47' },
  { id: 'heart', label: 'Heart', reason: 'a heart',
    points: '50 92!, 14 57, 6 31, 27 11, 50 28!, 73 11, 94 31, 86 57 / @ 35 42, 65 42' },
  { id: 'pulse', label: 'Heartbeat', reason: 'a heart and its beat',
    points: '50 92!, 14 57, 6 31, 27 11, 50 28!, 73 11, 94 31, 86 57 / ~ 20 57!, 37 57!, 44 47!, 53 72!, 61 57!, 80 57! / @ 33 36, 67 36' },
  { id: 'cup', label: 'Cup', reason: 'a cup of something warm',
    points: '10 28!, 72 28!, 70 64, 58 88, 24 88, 12 64 / 68 37!, 92 38, 93 63, 64 74!, 66 63!, 82 57, 82 48, 69 48! / ~ 12 38, 71 38 / @ 30 58, 52 58' },
  { id: 'pot', label: 'Cooking pot', reason: 'a pot on the stove',
    points: '14 42!, 86 42!, 82 88!, 18 88! / 11 42!, 22 27, 50 21, 78 27, 89 42! / o 50 15 8 7 / 2 50!, 98 50!, 98 60!, 2 60! / ~ 15 44, 85 44 / @ 37 64, 63 64' },
  { id: 'plant', label: 'Pot plant', reason: 'a plant in its pot',
    points: '20 58!, 80 58!, 72 94!, 28 94! / 50 62!, 36 34, 50 4!, 64 34 / 46 62!, 16 54, 6 24!, 36 34 / 54 62!, 84 54, 94 24!, 64 34 / ~ 22 66, 78 66 / @ 39 79, 61 79' },
  { id: 'leaf', label: 'Leaf', reason: 'a leaf on its stem',
    points: '91 7!, 93 44, 74 76, 40 84, 16 66, 21 34, 50 14 / 28 64!, 37 74!, 13 96!, 5 89! / ~ 33 70, 47 58 / @ 45 43, 68 41' },
  { id: 'chart', label: 'Rising steps', reason: 'a chart that climbs',
    points: '5 62!, 35 62!, 35 37!, 65 37!, 65 10!, 95 10!, 95 91!, 5 91! / ~ 35 65, 35 88 / ~ 65 40, 65 88 / @ 50 58, 80 58' },
  { id: 'coin', label: 'Coins', reason: 'a stack of coins being counted',
    points: 'o 50 25 40 17 / 10 25!, 90 25!, 90 74!, 10 74! / o 50 75 40 17 / ~ 12 31, 29 41, 50 44, 71 41, 88 31 / @ 36 64, 64 64' },
  { id: 'note', label: 'Music note', reason: 'a music note',
    points: 'o 36 72 30 21 / 53 72!, 53 6!, 66 6!, 66 72! / 60 6!, 84 18, 93 46!, 62 33! / @ 25 71, 47 71' },
  { id: 'bell', label: 'Bell', reason: 'a bell about to ring',
    points: '50 6, 74 19, 81 50, 95 79!, 5 79!, 19 50, 26 19 / o 50 84 13 10 / ~ 17 68, 83 68 / @ 37 46, 63 46' },
  { id: 'bulb', label: 'Light bulb', reason: 'a light bulb, for ideas',
    points: '50 5, 78 16, 87 42, 67 70!, 33 70!, 13 42, 22 16 / 34 66!, 66 66!, 62 94!, 38 94! / ~ 37 75, 63 75 / ~ 39 84, 61 84 / @ 37 40, 63 40' },
  { id: 'brackets', label: 'Laptop', reason: 'a laptop with code on it',
    points: '14 13!, 86 13!, 86 70!, 14 70! / 3 70!, 97 70!, 90 88!, 10 88! / ~ 27 30!, 20 41!, 27 52! / ~ 73 30!, 80 41!, 73 52! / ~ 9 73, 91 73 / @ 39 41, 61 41' },
  { id: 'mountain', label: 'Mountains', reason: 'two mountains side by side',
    points: '2 87!, 34 18!, 50 48!, 67 29!, 98 87! / ~ 24 43!, 30 50!, 35 43!, 40 50!, 45 41! / @ 37 68, 62 68' },
  { id: 'dumbbell', label: 'Dumbbell', reason: 'a dumbbell between sets',
    points: '14 20!, 30 20!, 30 80!, 14 80! / 86 20!, 70 20!, 70 80!, 86 80! / 28 34!, 72 34!, 72 66!, 28 66! / 4 36!, 14 36!, 14 64!, 4 64! / 96 36!, 86 36!, 86 64!, 96 64! / @ 40 50, 60 50' },
  { id: 'cart', label: 'Shopping trolley', reason: 'a shopping trolley',
    points: '19 28!, 95 28!, 84 70!, 30 70! / 2 10!, 21 10!, 33 70!, 25 70!, 14 19!, 2 19! / o 40 86 9 9 / o 75 86 9 9 / @ 45 49, 69 49' },
  { id: 'paw', label: 'Paw', reason: 'a paw print',
    points: '50 43, 72 57, 82 79, 66 92, 50 86, 34 92, 18 79, 28 57 / o 13 47 10 13 / o 36 22 11 14 / o 64 22 11 14 / o 87 47 10 13 / @ 39 68, 61 68' },
  { id: 'cat', label: 'Cat', reason: 'a cat keeping an eye on things',
    points: '13 6!, 37 22!, 63 22!, 87 6!, 92 52, 74 84, 50 92, 26 84, 8 52 / ~ 42 69, 46 74, 50 69!, 54 74, 58 69 / @ 33 51, 67 51' },
  { id: 'fish', label: 'Fish', reason: 'a fish going its own way',
    points: '4 52, 24 26, 52 21, 76 44!, 97 22!, 97 80!, 76 58!, 52 80, 24 76 / ~ 58 38, 63 50, 58 63 / @ 21 47, 42 47' },
]);
export const MOST_POINTS = 90, POINTS_LENGTH = 900, REASON_LENGTH = 120;
export const PARTS = 6, MARKS = 4;

const number = '(\\d{1,3}(?:\\.\\d)?)', pair = new RegExp(`^${number} ${number}(!?)$`), oval = new RegExp(`^o ${number} ${number} ${number} ${number}$`);
// A smooth closed curve through eight points is an oval to within a hair.
const ring = ([cx, cy, rx, ry]) => Array.from({ length: 8 }, (_, i) => ({ x: cx + rx * Math.sin(Math.PI * i / 4), y: cy - ry * Math.cos(Math.PI * i / 4), sharp: false }));
function within(points, x, y) {
  let inside = false;
  for (let i = 0, j = points.length - 1; i < points.length; j = i++) {
    const a = points[i], b = points[j];
    if (a.y > y !== b.y > y && x < (b.x - a.x) * (y - a.y) / (b.y - a.y) + a.x) inside = !inside;
  }
  return inside;
}

// A drawing as { parts, marks, eyes }, or undefined if it cannot be drawn. The
// same rules are in checkLine in cmd/bag-of-noids/work_noid_line.go.
export function readDrawing(text) {
  if (typeof text !== 'string' || text.length > POINTS_LENGTH) return undefined;
  const parts = [], marks = [];
  let eyes, count = 0;
  for (const written of text.split('/')) {
    let piece = written.trim();
    const kind = piece[0] === '~' || piece[0] === '@' ? piece[0] : '';
    if (kind) piece = piece.slice(1).trim();
    const round = oval.exec(piece);
    let points;
    if (round) {
      const at = round.slice(1).map(Number);
      if (kind === '@' || at.some(value => value > 100) || at[2] < 3 || at[3] < 3) return undefined;
      points = ring(at); points.closed = true; count += 4;
    } else {
      points = [];
      for (const part of piece.split(',')) {
        const found = pair.exec(part.trim());
        if (!found || +found[1] > 100 || +found[2] > 100) return undefined;
        points.push({ x: +found[1], y: +found[2], sharp: !!found[3] });
      }
      count += points.length;
    }
    if (kind === '@') { if (eyes || points.length !== 2) return undefined; eyes = points; }
    else if (kind) { if (points.length < 2) return undefined; marks.push(points); }
    else { if (points.length < 3) return undefined; points.closed = true; parts.push(points); }
  }
  if (!eyes || !parts.length || parts.length > PARTS || marks.length > MARKS || count > MOST_POINTS) return undefined;
  const span = key => { const all = parts.flat().map(point => point[key]); return Math.max(...all) - Math.min(...all); };
  if (Math.max(span('x'), span('y')) < 50 || Math.hypot(eyes[0].x - eyes[1].x, eyes[0].y - eyes[1].y) < 10) return undefined;
  return eyes.every(eye => parts.some(part => within(part, eye.x, eye.y))) ? { parts, marks, eyes } : undefined;
}

// The edge through the points as a dense run of places.
function curve(points) {
  const closed = !!points.closed, size = points.length, pieces = closed ? size : size - 1, dense = [];
  const at = i => closed ? points[(i % size + size) % size] : points[Math.max(0, Math.min(size - 1, i))];
  for (let i = 0; i < pieces; i++) {
    const a = at(i), b = at(i + 1), before = at(i - 1), after = at(i + 2), far = Math.hypot(b.x - a.x, b.y - a.y);
    // Through a point the edge runs along the line between its neighbours, no
    // faster than the piece it is drawing. It stops at a sharp corner.
    const through = (point, from, to) => { const wide = Math.hypot(to.x - from.x, to.y - from.y) || 1; return point.sharp ? [0, 0] : [(to.x - from.x) / wide * far, (to.y - from.y) / wide * far]; };
    const [ax, ay] = through(a, before, b), [bx, by] = through(b, a, after);
    for (let k = 0; k < 12; k++) {
      const t = k / 12, t2 = t * t, t3 = t2 * t, h = [2 * t3 - 3 * t2 + 1, t3 - 2 * t2 + t, 3 * t2 - 2 * t3, t3 - t2];
      dense.push([h[0] * a.x + h[1] * ax + h[2] * b.x + h[3] * bx, h[0] * a.y + h[1] * ay + h[2] * b.y + h[3] * by]);
    }
  }
  dense.push(closed ? dense[0] : [points[size - 1].x, points[size - 1].y]);
  return dense;
}
function spread(dense, count, closed) {
  const along = [0], steps = closed ? count : count - 1, out = [];
  for (let i = 1; i < dense.length; i++) along.push(along[i - 1] + Math.hypot(dense[i][0] - dense[i - 1][0], dense[i][1] - dense[i - 1][1]));
  for (let i = 0, j = 0; i < count; i++) {
    const want = along.at(-1) * i / steps;
    while (j < along.length - 2 && along[j + 1] < want) j++;
    const part = Math.min(1, (want - along[j]) / (along[j + 1] - along[j] || 1));
    out.push([dense[j][0] + (dense[j + 1][0] - dense[j][0]) * part, dense[j][1] + (dense[j + 1][1] - dense[j][1]) * part]);
  }
  return out;
}

// A drawing as evenly spaced places centred on 0 0 and reaching at most `reach`
// from it: `each` places for every one of PARTS outlines, starting at the top
// and going clockwise, so any two can melt into each other. An outline that is
// not used sits in the middle with no size.
export function trace({ parts, marks, eyes }, each, reach) {
  const edges = parts.map(curve), all = edges.flat();
  const low = [0, 1].map(axis => Math.min(...all.map(point => point[axis]))), high = [0, 1].map(axis => Math.max(...all.map(point => point[axis])));
  const middle = [(low[0] + high[0]) / 2, (low[1] + high[1]) / 2], scale = reach / Math.max(...all.map(point => Math.hypot(point[0] - middle[0], point[1] - middle[1])));
  const place = point => [(point[0] - middle[0]) * scale, (point[1] - middle[1]) * scale];
  const outlines = edges.map(edge => {
    const turning = edge.reduce((sum, point, i) => { const next = edge[(i + 1) % edge.length]; return sum + point[0] * next[1] - next[0] * point[1]; }, 0);
    const ordered = turning < 0 ? [...edge].reverse() : edge, open = ordered.slice(0, -1);
    const mid = [0, 1].map(axis => open.reduce((sum, point) => sum + point[axis], 0) / open.length);
    let top = 0, best = 9;
    open.forEach((point, i) => { const off = Math.abs(Math.atan2(point[0] - mid[0], mid[1] - point[1])); if (off < best) { best = off; top = i; } });
    const from = [...open.slice(top), ...open.slice(0, top)];
    return spread([...from, from[0]], each, true).flatMap(place);
  });
  const lines = marks.map(points => {
    // Only what lies on the shape shows, so a slip never leaves the silhouette.
    const kept = curve(points).filter(([x, y]) => edges.some(edge => within(edge.map(point => ({ x: point[0], y: point[1] })), x, y)));
    return kept.length > 1 ? spread(kept, each / 2, false).flatMap(place) : [];
  });
  const fill = (list, most, length) => Array.from({ length: most }, (_, i) => list[i]?.length ? list[i] : new Array(length).fill(0));
  return { outlines: fill(outlines, PARTS, each * 2), used: outlines.length, marks: fill(lines, MARKS, each), marked: Array.from({ length: MARKS }, (_, i) => lines[i]?.length ? 1 : 0), eyes: eyes.flatMap(eye => place([eye.x, eye.y])) };
}
