// The lines a noid can be drawn with. A line is one stroke, written as the
// points the pen passes through: "x y" from 0 0 (top left) to 100 100, joined by
// smooth curves. "!" after a point makes it a sharp corner. The stroke is closed
// when it ends where it began. Bag of Noids draws new ones in the same form for a
// noid whose job these do not suit; the ones here are its examples too.
export const LINES = Object.freeze([
  // id, label, what it stands for, points, plain: it stands for no job in particular
  { id: 'knot', label: 'Looping knot', reason: 'three loops that never end: many threads, one helper', plain: true,
    points: '50 9, 64 13, 72 23, 75 36, 72 46, 67 53, 64 58, 61 64, 58 71, 50 79, 38 83, 25 80, 14 71, 11 57, 16 44, 25 36, 36 33, 44 33, 50 34, 56 33, 64 33, 75 36, 84 44, 89 57, 86 71, 75 80, 62 83, 50 79, 42 71, 39 64, 36 58, 33 53, 28 46, 25 36, 28 23, 36 13, 50 9' },
  { id: 'bloom', label: 'Four loops', reason: 'four loops round one middle', plain: true,
    points: '50 8, 47 10, 45 16, 46 24, 50 34, 57 43, 66 50, 76 54, 84 55, 90 53, 92 50, 90 47, 84 45, 76 46, 66 50, 57 57, 50 66, 46 76, 45 84, 47 90, 50 92, 53 90, 55 84, 54 76, 50 66, 43 57, 34 50, 24 46, 16 45, 10 47, 8 50, 10 53, 16 55, 24 54, 34 50, 43 43, 50 34, 54 24, 55 16, 53 10, 50 8' },
  { id: 'coil', label: 'Handwriting', reason: 'a row of loops, like joined-up writing', plain: true,
    points: '13 32, 20 36, 25 45, 26 56, 24 65, 21 68, 18 63, 17 54, 19 43, 24 35, 31 33, 38 38, 42 47, 42 58, 40 66, 37 67, 34 62, 33 51, 36 40, 42 33, 49 33, 55 39, 58 50, 58 61, 56 67, 52 67, 50 60, 50 49, 54 38, 60 33, 67 34, 72 42, 75 53, 74 62, 71 67, 68 65, 66 57, 67 46, 71 37, 78 32, 85 35, 90 44, 91 55, 90 64, 87 68' },
  { id: 'ribbon', label: 'Ribbon', reason: 'a ribbon that crosses itself', plain: true,
    points: '50 50, 58 63, 66 73, 73 78, 80 76, 85 69, 89 58, 91 47, 92 38, 91 33, 89 33, 85 36, 80 41, 73 45, 66 48, 58 50, 50 50, 42 50, 34 52, 27 55, 20 59, 15 64, 11 67, 9 67, 8 62, 9 53, 11 42, 15 31, 20 24, 27 22, 34 27, 42 37, 50 50' },
  { id: 'spiral', label: 'Spiral', reason: 'a line winding outwards', plain: true,
    points: '50 47, 52 47, 54 47, 55 49, 56 52, 55 55, 53 58, 49 59, 44 58, 40 55, 38 50, 38 44, 42 38, 48 35, 55 34, 62 38, 67 44, 69 53, 66 62, 60 69, 50 72, 39 71, 30 64, 25 54, 25 42, 31 31, 41 23, 55 21, 68 26, 78 36, 82 50, 80 65, 70 78, 55 85, 39 84, 24 76, 14 62, 11 44, 18 26, 31 13, 50 8' },
  { id: 'endless', label: 'Endless loop', reason: 'a loop with no end', plain: true,
    points: '50 50, 59 59, 68 67, 76 71, 83 71, 88 67, 91 59, 92 50, 91 41, 88 33, 83 29, 76 29, 68 33, 59 41, 50 50, 41 59, 32 67, 24 71, 17 71, 12 67, 9 59, 8 50, 9 41, 12 33, 17 29, 24 29, 32 33, 41 41, 50 50' },
  { id: 'pentagram', label: 'Five-point star', reason: 'a star drawn without lifting the pen', plain: true,
    points: '50 9!, 76 89!, 8 39!, 92 39!, 24 89!, 50 9!' },
  { id: 'wave', label: 'Wave', reason: 'a wave rolling by', plain: true,
    points: '8 50, 11 57, 14 62, 17 66, 20 66, 23 62, 26 57, 29 50, 32 43, 35 38, 38 34, 41 34, 44 38, 47 43, 50 50, 53 57, 56 62, 59 66, 62 66, 65 62, 68 57, 71 50, 74 43, 77 38, 80 34, 83 34, 86 38, 89 43, 92 50' },
  { id: 'petals', label: 'Six petals', reason: 'six petals drawn in one go', plain: true,
    points: '50 8, 54 11, 57 19, 57 28, 57 35, 57 38, 60 37, 66 33, 74 28, 82 27, 86 29, 86 34, 81 40, 73 45, 66 48, 63 50, 66 52, 73 55, 81 60, 86 66, 86 71, 82 73, 74 72, 66 67, 60 63, 57 62, 57 65, 57 72, 57 81, 54 89, 50 92, 46 89, 43 81, 43 72, 43 65, 43 62, 40 63, 34 67, 26 72, 18 73, 14 71, 14 66, 19 60, 27 55, 34 52, 37 50, 34 48, 27 45, 19 40, 14 34, 14 29, 18 27, 26 28, 34 33, 40 37, 43 38, 43 35, 43 28, 43 19, 46 11, 50 8' },
  { id: 'magnifier', label: 'Magnifier', reason: 'a magnifying glass, for looking closely',
    points: '63 63, 55 69, 45 72, 34 71, 25 67, 17 59, 13 50, 12 39, 15 29, 21 21, 29 15, 39 12, 50 13, 59 17, 67 25, 71 34, 72 45, 69 55, 63 63, 63 63!, 92 92' },
  { id: 'check', label: 'Checked circle', reason: 'a circle that ends in a tick: gone over and checked',
    points: '89 35, 92 47, 91 59, 87 70, 79 80, 69 87, 57 91, 45 92, 33 88, 23 82, 15 73, 10 61, 8 49, 10 37, 16 26, 24 17, 35 11, 47 8, 59 9, 71 14, 81 21, 48 66!, 30 47' },
  { id: 'clock', label: 'Clock', reason: 'a clock face that runs into its hands',
    points: '50 8, 63 10, 75 16, 84 25, 90 37, 92 50, 90 63, 84 75, 75 84, 63 90, 50 92, 37 90, 25 84, 16 75, 10 63, 8 50, 10 37, 16 25, 25 16, 37 10, 50 8!, 50 50!, 70 62' },
  { id: 'envelope', label: 'Envelope', reason: 'an envelope and its flap',
    points: '10 24!, 90 24!, 90 78!, 10 78!, 10 24!, 50 56!, 90 24!' },
  { id: 'bubble', label: 'Speech bubble', reason: 'a speech bubble with something to say',
    points: '34 74!, 20 92!, 20 70, 9 46, 24 20, 50 13, 76 20, 91 46, 78 68, 54 75, 34 74!' },
  { id: 'house', label: 'House', reason: 'a house with its door open',
    points: '42 88!, 14 88!, 14 46!, 50 12!, 86 46!, 86 88!, 60 88!, 60 60!, 42 60!, 42 88!' },
  { id: 'plane', label: 'Paper plane', reason: 'a paper plane on its way',
    points: '90 12!, 8 46!, 36 58!, 90 12!, 44 90!, 36 58!' },
  { id: 'route', label: 'Route and pin', reason: 'a road that ends at a map pin',
    points: '6 88, 26 80, 42 88, 58 80, 68 66!, 48 40, 50 18, 68 8, 86 18, 88 40, 68 66!' },
  { id: 'book', label: 'Open book', reason: 'an open book',
    points: '50 82!, 30 72, 8 76!, 8 22!, 30 18, 50 28!, 70 18, 92 22!, 92 76!, 70 72, 50 82!, 50 28!' },
  { id: 'pen', label: 'Pen and line', reason: 'a pen at the end of its line',
    points: '6 88, 18 78, 28 88, 40 82, 50 74!, 54 58!, 82 12!, 94 20!, 66 66!, 50 74!' },
  { id: 'heart', label: 'Heart', reason: 'a heart',
    points: '50 88!, 14 54, 10 28, 30 13, 50 32!, 70 13, 90 28, 86 54, 50 88!' },
  { id: 'pulse', label: 'Heartbeat', reason: 'a heartbeat',
    points: '4 54, 26 54!, 34 40!, 44 84!, 56 14!, 66 62!, 72 54!, 96 54' },
  { id: 'cup', label: 'Cup', reason: 'a cup of something warm',
    points: '72 34!, 14 34!, 18 66, 32 82, 56 82, 68 66, 72 34!, 90 36, 90 56, 69 62' },
  { id: 'pot', label: 'Cooking pot', reason: 'a pot on the stove',
    points: '16 40!, 5 40!, 5 50!, 16 50!, 16 80!, 84 80!, 84 50!, 95 50!, 95 40!, 84 40!, 16 40!, 24 24, 50 18, 76 24, 84 40!' },
  { id: 'leaf', label: 'Leaf', reason: 'a leaf on its stem',
    points: '14 90!, 30 70, 22 44, 40 20, 86 12!, 80 56, 58 76, 30 70!, 62 36' },
  { id: 'chart', label: 'Rising line', reason: 'a line that dips and climbs',
    points: '6 78!, 28 50!, 46 64!, 88 18!, 66 20!, 88 18!, 88 42!' },
  { id: 'coin', label: 'Coins', reason: 'a stack of coins being counted',
    points: '50 14, 84 22, 84 30, 50 38, 16 30, 16 22, 50 14, 84 24, 86 46, 50 58, 14 46, 14 52, 50 66, 86 58, 86 72, 50 86, 14 72' },
  { id: 'note', label: 'Music note', reason: 'two notes joined together',
    points: '34 76, 22 86, 10 78, 20 66, 34 74!, 34 18!, 86 10!, 86 66, 74 76, 62 68, 72 56, 86 64' },
  { id: 'bell', label: 'Bell', reason: 'a bell about to ring',
    points: '40 80!, 10 80!, 22 62, 24 36, 50 12, 76 36, 78 62, 90 80!, 60 80!, 50 92, 40 80!' },
  { id: 'bulb', label: 'Light bulb', reason: 'a light bulb, for ideas',
    points: '38 90!, 62 90!, 62 72, 80 50, 74 22, 50 10, 26 22, 20 50, 38 72!, 38 80!, 62 80!' },
  { id: 'brackets', label: 'Code', reason: 'the brackets round a piece of code',
    points: '32 22!, 6 50!, 32 78!, 58 14!, 40 88!, 68 78!, 94 50!, 68 22!' },
  { id: 'mountain', label: 'Mountains', reason: 'mountains with a path over them',
    points: '4 82!, 34 28!, 48 54!, 62 36!, 96 82!, 4 82!' },
  { id: 'dumbbell', label: 'Dumbbell', reason: 'a dumbbell mid-set',
    points: '30 50!, 30 26!, 14 26!, 14 74!, 30 74!, 30 50!, 70 50!, 70 26!, 86 26!, 86 74!, 70 74!, 70 50!' },
  { id: 'cart', label: 'Shopping cart', reason: 'a shopping cart',
    points: '4 20!, 18 20!, 30 66!, 80 66!, 92 30!, 21 30!, 30 66!, 38 78, 32 88, 26 80, 36 76, 74 76, 80 86, 72 88, 70 78' },
]);
export const MOST_POINTS = 64, POINTS_LENGTH = 700, REASON_LENGTH = 120;

const pair = /^(\d{1,3}(?:\.\d)?) (\d{1,3}(?:\.\d)?)(!?)$/;
// The points of a line, or undefined if it cannot be drawn. The same rules are
// in cmd/bag-of-noids/work_app_look.go.
export function linePoints(text) {
  if (typeof text !== 'string' || text.length > POINTS_LENGTH) return undefined;
  const points = [];
  for (const part of text.split(',')) {
    const found = pair.exec(part.trim());
    if (!found) return undefined;
    points.push({ x: +found[1], y: +found[2], sharp: !!found[3] });
  }
  if (points.length < 3 || points.length > MOST_POINTS || points.some(({ x, y }) => x > 100 || y > 100)) return undefined;
  const span = key => Math.max(...points.map(point => point[key])) - Math.min(...points.map(point => point[key]));
  return Math.max(span('x'), span('y')) >= 30 ? points : undefined;
}

// The person's own noid is always a circle: the line goes round once and runs on
// into its drawing, from whichever place of the drawing is nearest the ring.
export function inRing(points) {
  const xs = points.map(point => point.x), ys = points.map(point => point.y), x = (Math.min(...xs) + Math.max(...xs)) / 2, y = (Math.min(...ys) + Math.max(...ys)) / 2;
  const far = point => Math.hypot(point.x - x, point.y - y), scale = 37 / Math.max(...points.map(far)), last = points.length - 1;
  let inside = points;
  if (Math.hypot(points[0].x - points[last].x, points[0].y - points[last].y) < 2) {
    const loop = points.slice(0, last), start = loop.reduce((best, point, i) => far(point) > far(loop[best]) ? i : best, 0);
    inside = [...loop.slice(start), ...loop.slice(0, start + 1)];
  } else if (far(points[last]) > far(points[0])) inside = [...points].reverse();
  inside = inside.map(point => ({ x: 50 + (point.x - x) * scale, y: 50 + (point.y - y) * scale, sharp: point.sharp }));
  const from = Math.atan2(inside[0].y - 50, inside[0].x - 50);
  const ring = Array.from({ length: 25 }, (_, i) => ({ x: 50 + 46 * Math.cos(from + i / 24 * Math.PI * 2), y: 50 + 46 * Math.sin(from + i / 24 * Math.PI * 2), sharp: i === 24 }));
  return [...ring, { ...inside[0], sharp: true }, ...inside.slice(1)];
}

// The stroke as `count` evenly spaced places, [x0, y0, x1, y1, …], centred on
// 0 0 and reaching at most `reach` from it.
export function trace(points, count, reach) {
  const last = points.length - 1, closed = Math.hypot(points[0].x - points[last].x, points[0].y - points[last].y) < 2;
  const at = i => closed ? points[(i % last + last) % last] : points[Math.max(0, Math.min(last, i))];
  const dense = [];
  for (let i = 0; i < last; i++) {
    const a = at(i), b = i + 1 === last && !closed ? points[last] : at(i + 1), before = at(i - 1), after = at(i + 2), far = Math.hypot(b.x - a.x, b.y - a.y);
    // How the pen moves through a point: along the line between its neighbours,
    // no faster than the piece it is drawing. It stops at a sharp corner.
    const through = (point, from, to) => { const wide = Math.hypot(to.x - from.x, to.y - from.y) || 1; return point.sharp ? [0, 0] : [(to.x - from.x) / wide * far, (to.y - from.y) / wide * far]; };
    const [ax, ay] = through(a, before, b), [bx, by] = through(b, a, after);
    for (let k = 0; k < 12; k++) {
      const t = k / 12, t2 = t * t, t3 = t2 * t, h = [2 * t3 - 3 * t2 + 1, t3 - 2 * t2 + t, 3 * t2 - 2 * t3, t3 - t2];
      dense.push([h[0] * a.x + h[1] * ax + h[2] * b.x + h[3] * bx, h[0] * a.y + h[1] * ay + h[2] * b.y + h[3] * by]);
    }
  }
  dense.push([points[last].x, points[last].y]);
  const along = [0];
  for (let i = 1; i < dense.length; i++) along.push(along[i - 1] + Math.hypot(dense[i][0] - dense[i - 1][0], dense[i][1] - dense[i - 1][1]));
  const low = [0, 1].map(axis => Math.min(...dense.map(point => point[axis]))), high = [0, 1].map(axis => Math.max(...dense.map(point => point[axis])));
  const middle = [(low[0] + high[0]) / 2, (low[1] + high[1]) / 2], scale = reach / Math.max(...dense.map(point => Math.hypot(point[0] - middle[0], point[1] - middle[1])));
  const places = new Array(count * 2);
  for (let i = 0, j = 0; i < count; i++) {
    const want = along.at(-1) * i / (count - 1);
    while (j < along.length - 2 && along[j + 1] < want) j++;
    const part = Math.min(1, (want - along[j]) / (along[j + 1] - along[j] || 1));
    for (const axis of [0, 1]) places[i * 2 + axis] = (dense[j][axis] + (dense[j + 1][axis] - dense[j][axis]) * part - middle[axis]) * scale;
  }
  return places;
}
