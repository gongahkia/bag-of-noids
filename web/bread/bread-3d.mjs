// The bread that stands for Hot Cross Buns: a small 3D character drawn with
// three.js, in the app's top bar, on the phone and in the browser
// extension's side panel. Everything is made in code (no model files): six
// kinds of bread, five surface textures, any crust colour, a few
// accessories, a face, and an animation for each mood (thinking, working at
// a laptop, browsing, waiting for you, happy, sleeping, upset).
//
// It is kept light for small machines: no shadows, at most 30 frames a
// second (8 while idle), nothing drawn while the page is hidden, and every
// GPU resource is released by dispose().
import {
  WebGLRenderer, Scene, PerspectiveCamera, Group, Mesh, HemisphereLight, DirectionalLight,
  SphereGeometry, CapsuleGeometry, TorusGeometry, BoxGeometry, CylinderGeometry, ConeGeometry,
  ExtrudeGeometry, TubeGeometry, Shape, CatmullRomCurve3, Vector3, Raycaster, Box3,
  MeshStandardMaterial, MeshPhysicalMaterial, MeshBasicMaterial, CanvasTexture, SpriteMaterial, Sprite,
  RepeatWrapping, SRGBColorSpace, ACESFilmicToneMapping, Color, MathUtils,
} from 'three';

import { MOODS, DEFAULT_LOOK, normalLook } from '../public/bread-look.mjs';
export { KINDS, TEXTURES, COLORS, ACCESSORIES, MOODS, MOOD_LABELS, DEFAULT_LOOK, normalLook, moodFor } from '../public/bread-look.mjs';

// ---------- surface textures, drawn on a small canvas ----------

function seeded(seed) {
  let value = seed >>> 0;
  return () => { value = (value * 1664525 + 1013904223) >>> 0; return value / 4294967296; };
}
function surface(color, texture) {
  const size = 256, canvas = document.createElement('canvas');
  canvas.width = canvas.height = size;
  const g = canvas.getContext('2d'), random = seeded(7 + texture.length * 131);
  const base = new Color(color), dark = base.clone().multiplyScalar(0.72), light = base.clone().lerp(new Color('#fff7e8'), 0.35);
  g.fillStyle = '#' + base.getHexString(); g.fillRect(0, 0, size, size);
  // A gentle mottle every bread has.
  for (let i = 0; i < 260; i++) {
    g.fillStyle = `rgba(${random() < 0.5 ? '255,240,220' : '60,30,10'},${0.025 + random() * 0.04})`;
    g.beginPath(); g.arc(random() * size, random() * size, 4 + random() * 22, 0, Math.PI * 2); g.fill();
  }
  if (texture === 'crusty') {
    for (let i = 0; i < 90; i++) {
      g.fillStyle = `rgba(${Math.round(dark.r * 255)},${Math.round(dark.g * 255)},${Math.round(dark.b * 255)},${0.25 + random() * 0.35})`;
      g.beginPath(); g.ellipse(random() * size, random() * size, 3 + random() * 14, 2 + random() * 6, random() * Math.PI, 0, Math.PI * 2); g.fill();
    }
    g.strokeStyle = 'rgba(255,236,205,.45)'; g.lineWidth = 1.4;
    for (let i = 0; i < 26; i++) {
      let x = random() * size, y = random() * size;
      g.beginPath(); g.moveTo(x, y);
      for (let s = 0; s < 4; s++) { x += (random() - 0.5) * 26; y += (random() - 0.5) * 26; g.lineTo(x, y); }
      g.stroke();
    }
  } else if (texture === 'seeded') {
    for (let i = 0; i < 150; i++) {
      const x = random() * size, y = random() * size, angle = random() * Math.PI;
      g.fillStyle = 'rgba(90,60,30,.25)';
      g.beginPath(); g.ellipse(x + 1, y + 1.2, 4.2, 2.1, angle, 0, Math.PI * 2); g.fill();
      g.fillStyle = random() < 0.15 ? '#3a3230' : '#f4e7c8';
      g.beginPath(); g.ellipse(x, y, 4, 2, angle, 0, Math.PI * 2); g.fill();
    }
  } else if (texture === 'glazed') {
    const shine = g.createLinearGradient(0, 0, size, size);
    shine.addColorStop(0, 'rgba(255,255,255,.18)'); shine.addColorStop(0.5, 'rgba(255,255,255,0)'); shine.addColorStop(1, 'rgba(120,60,10,.12)');
    g.fillStyle = shine; g.fillRect(0, 0, size, size);
  } else if (texture === 'floured') {
    for (let i = 0; i < 40; i++) {
      const glow = g.createRadialGradient(0, 0, 0, 0, 0, 1);
      glow.addColorStop(0, 'rgba(255,255,255,.55)'); glow.addColorStop(1, 'rgba(255,255,255,0)');
      g.save(); g.translate(random() * size, random() * size); g.scale(14 + random() * 34, 10 + random() * 24);
      g.fillStyle = glow; g.beginPath(); g.arc(0, 0, 1, 0, Math.PI * 2); g.fill(); g.restore();
    }
    for (let i = 0; i < 500; i++) { g.fillStyle = `rgba(255,255,255,${0.3 + random() * 0.5})`; g.fillRect(random() * size, random() * size, 1.4, 1.4); }
  } else {
    g.fillStyle = '#' + light.getHexString(); g.globalAlpha = 0.12;
    g.fillRect(0, 0, size, size * 0.45); g.globalAlpha = 1;
  }
  const map = new CanvasTexture(canvas);
  map.colorSpace = SRGBColorSpace; map.wrapS = map.wrapT = RepeatWrapping; map.anisotropy = 2;
  return map;
}

function crustMaterial(look, maps) {
  const map = surface(look.color, look.texture);
  maps.push(map);
  const glazed = look.texture === 'glazed';
  return new MeshPhysicalMaterial({
    map, roughness: glazed ? 0.32 : look.texture === 'floured' ? 0.95 : look.texture === 'crusty' ? 0.85 : 0.7,
    clearcoat: glazed ? 0.9 : 0, clearcoatRoughness: 0.25, sheen: glazed ? 0 : 0.4, sheenColor: new Color('#fff1d6'), sheenRoughness: 0.8,
  });
}
const crumbColor = color => new Color(color).lerp(new Color('#fbf1dc'), 0.78);

// ---------- bread bodies ----------

// Flattens the bottom of a geometry so the bread sits on the table.
function flattenBottom(geometry, floor) {
  const position = geometry.attributes.position;
  for (let i = 0; i < position.count; i++) {
    const y = position.getY(i);
    if (y < floor) position.setY(i, floor + (y - floor) * 0.18);
  }
  geometry.computeVertexNormals();
  return geometry;
}

function body(look, crust, own) {
  const group = new Group(), add = (geometry, material = crust) => {
    own.push(geometry); const mesh = new Mesh(geometry, material); group.add(mesh); return mesh;
  };
  const icing = new MeshPhysicalMaterial({ color: '#fbf7ef', roughness: 0.45, clearcoat: 0.4 });
  own.push(icing);
  switch (look.kind) {
    case 'loaf': {
      const geometry = new BoxGeometry(1.7, 1.05, 1.15, 24, 16, 16), p = geometry.attributes.position;
      // Round the box's corners, then dome its top.
      for (let i = 0; i < p.count; i++) {
        const v = new Vector3(p.getX(i), p.getY(i), p.getZ(i)), half = new Vector3(0.85, 0.525, 0.575), r = 0.22;
        const inner = new Vector3(MathUtils.clamp(v.x, -half.x + r, half.x - r), MathUtils.clamp(v.y, -half.y + r, half.y - r), MathUtils.clamp(v.z, -half.z + r, half.z - r));
        const out = v.clone().sub(inner); if (out.lengthSq() > 0) out.setLength(r);
        const rounded = inner.add(out);
        if (rounded.y > 0) rounded.y += 0.32 * (1 - (rounded.x / 0.85) ** 2) * (rounded.y / 0.525);
        p.setXYZ(i, rounded.x, rounded.y - 0.05, rounded.z);
      }
      geometry.computeVertexNormals();
      add(geometry);
      break;
    }
    case 'toast': {
      const shape = new Shape(), w = 0.72, h = 0.62;
      shape.moveTo(-w, -h); shape.lineTo(w, -h); shape.lineTo(w, h * 0.55);
      shape.bezierCurveTo(w + 0.22, h + 0.25, 0.15, h + 0.38, 0, h + 0.18);
      shape.bezierCurveTo(-0.15, h + 0.38, -w - 0.22, h + 0.25, -w, h * 0.55);
      shape.lineTo(-w, -h);
      const geometry = new ExtrudeGeometry(shape, { depth: 0.26, bevelEnabled: true, bevelThickness: 0.07, bevelSize: 0.07, bevelSegments: 4, curveSegments: 24 });
      geometry.translate(0, 0, -0.13);
      const uv = geometry.attributes.uv;
      for (let i = 0; i < uv.count; i++) uv.setXY(i, uv.getX(i) * 0.5, uv.getY(i) * 0.5);
      const crumb = new MeshStandardMaterial({ color: crumbColor(look.color), roughness: 0.95, map: crust.map });
      own.push(crumb);
      const mesh = new Mesh(geometry, [crumb, crust]); own.push(geometry); group.add(mesh);
      break;
    }
    case 'croissant': {
      // Five lobes along a crescent, largest in the middle.
      const lobes = [[-0.92, 0.26, 0.24], [-0.5, 0.06, 0.34], [0, 0, 0.46], [0.5, 0.06, 0.34], [0.92, 0.26, 0.24]];
      lobes.forEach(([x, y, r], index) => {
        const geometry = new SphereGeometry(r, 32, 20);
        const mesh = add(geometry);
        mesh.position.set(x, y - 0.05, index === 2 ? 0.02 : -0.04);
        mesh.scale.set(index === 2 ? 1.15 : 1.25, 0.82, 1.05);
        mesh.rotation.z = (2 - index) * -0.35;
      });
      break;
    }
    case 'baguette': {
      const geometry = new CapsuleGeometry(0.36, 1.85, 12, 32);
      geometry.rotateZ(Math.PI / 2); geometry.scale(1, 0.86, 1);
      add(geometry).rotation.y = -0.18;
      const score = new MeshStandardMaterial({ color: new Color(look.color).lerp(new Color('#fff4dc'), 0.45), roughness: 0.9 });
      own.push(score);
      for (const x of [-0.6, 0, 0.6]) {
        const cut = add(new CapsuleGeometry(0.045, 0.34, 4, 10), score);
        cut.position.set(x * Math.cos(0.18), 0.3, -x * Math.sin(0.18) + 0.03); cut.rotation.set(0.5, 0, 0.9);
      }
      break;
    }
    case 'brioche': {
      add(flattenBottom(new SphereGeometry(0.88, 48, 32), -0.3)).scale.set(1, 0.78, 1);
      const knot = add(new SphereGeometry(0.42, 32, 20));
      knot.position.set(0, 0.68, -0.08);
      break;
    }
    default: { // bun
      const geometry = flattenBottom(new SphereGeometry(1, 56, 36), -0.32);
      geometry.scale(1, 0.72, 1);
      add(geometry);
      // A piped cross that follows the top of the bun.
      for (const along of ['x', 'z']) {
        const points = [];
        for (let t = -0.82; t <= 0.821; t += 0.082) {
          const y = 0.72 * Math.sqrt(Math.max(0, 1 - t * t)) + 0.01;
          points.push(along === 'x' ? new Vector3(t, y, 0) : new Vector3(0, y, t));
        }
        const piped = add(new TubeGeometry(new CatmullRomCurve3(points), 48, 0.075, 10, false), icing);
        piped.scale.set(1, 1, 1);
      }
      break;
    }
  }
  return group;
}

// ---------- face, accessories and props ----------

function surfacePoint(target, x, y, fromAbove = false) {
  const ray = new Raycaster(fromAbove ? new Vector3(x, 5, y) : new Vector3(x, y, 5), fromAbove ? new Vector3(0, -1, 0) : new Vector3(0, 0, -1));
  const hit = ray.intersectObject(target, true)[0];
  return hit ? { point: hit.point, normal: hit.face ? hit.face.normal.clone().transformDirection(hit.object.matrixWorld) : new Vector3(0, 0, 1) } : undefined;
}

function face(bread, own, kind) {
  const group = new Group();
  const ink = new MeshBasicMaterial({ color: '#2b2420' }), cheek = new MeshBasicMaterial({ color: '#ff8f8f', transparent: true, opacity: 0.42, depthWrite: false });
  const shine = new MeshBasicMaterial({ color: '#ffffff' });
  own.push(ink, cheek, shine);
  const eyeY = { toast: 0.12, croissant: 0.05, baguette: 0.05, brioche: 0.05, loaf: 0.12 }[kind] ?? 0.12;
  const spread = { baguette: 0.2, croissant: 0.2 }[kind] ?? 0.24;
  bread.updateMatrixWorld(true);
  const place = (mesh, x, y, lift = 0.012) => {
    const hit = surfacePoint(bread, x, y);
    if (!hit) { mesh.visible = false; return mesh; }
    mesh.position.copy(hit.point).addScaledVector(hit.normal, lift);
    mesh.lookAt(hit.point.clone().addScaledVector(hit.normal, 2));
    group.add(mesh); return mesh;
  };
  const eyeGeometry = new SphereGeometry(0.075, 20, 14), shineGeometry = new SphereGeometry(0.022, 10, 8);
  const cheekGeometry = new CylinderGeometry(0.085, 0.085, 0.005, 24);
  cheekGeometry.rotateX(Math.PI / 2);
  own.push(eyeGeometry, shineGeometry, cheekGeometry);
  const eyes = [-spread, spread].map(x => {
    const eye = place(new Mesh(eyeGeometry, ink), x, eyeY);
    eye.scale.set(1, 1.25, 0.45);
    const glint = new Mesh(shineGeometry, shine); glint.position.set(0.025, 0.03, 0.06); eye.add(glint);
    return eye;
  });
  for (const x of [-spread - 0.14, spread + 0.14]) place(new Mesh(cheekGeometry, cheek), x, eyeY - 0.13, 0.006);
  const smile = new TorusGeometry(0.075, 0.018, 8, 20, Math.PI);
  own.push(smile);
  const mouth = place(new Mesh(smile, ink), 0, eyeY - 0.13);
  mouth.rotateZ(Math.PI);
  const o = new TorusGeometry(0.045, 0.018, 8, 20);
  own.push(o);
  const surprised = new Mesh(o, ink); surprised.visible = false;
  if (mouth.parent) { surprised.position.copy(mouth.position); surprised.quaternion.copy(mouth.quaternion); group.add(surprised); }
  return { group, eyes, mouth, surprised, eyeY };
}

function accessory(kind, bread, own, eyes) {
  const group = new Group();
  if (kind === 'none') return group;
  const top = surfacePoint(bread, 0, 0.1, true)?.point.y ?? 0.8;
  const material = color => { const m = new MeshStandardMaterial({ color, roughness: 0.55 }); own.push(m); return m; };
  const mesh = (geometry, mat) => { own.push(geometry); const m = new Mesh(geometry, mat); group.add(m); return m; };
  if (kind === 'glasses') {
    const frame = material('#2d2a2a');
    for (const eye of eyes) {
      const ring = mesh(new TorusGeometry(0.115, 0.018, 8, 28), frame);
      ring.position.copy(eye.position).add(new Vector3(0, 0, 0.05));
    }
    const bridge = mesh(new CylinderGeometry(0.012, 0.012, Math.abs(eyes[1].position.x - eyes[0].position.x) - 0.23, 8), frame);
    bridge.rotation.z = Math.PI / 2;
    bridge.position.copy(eyes[0].position).lerp(eyes[1].position, 0.5).add(new Vector3(0, 0.02, 0.05));
  } else if (kind === 'beret') {
    const felt = material('#c2413b');
    const cap = mesh(new SphereGeometry(0.5, 32, 16), felt);
    cap.scale.set(1, 0.32, 1); cap.position.set(0.1, top + 0.06, -0.05); cap.rotation.z = -0.25;
    const stalk = mesh(new CylinderGeometry(0.025, 0.035, 0.1, 8), felt);
    stalk.position.set(0.06, top + 0.24, -0.05); stalk.rotation.z = -0.25;
  } else if (kind === 'chef') {
    const cloth = material('#ffffff');
    const band = mesh(new CylinderGeometry(0.3, 0.3, 0.22, 28), cloth);
    band.position.set(0, top + 0.08, -0.05);
    for (const [x, y, z, r] of [[0, 0.36, 0, 0.24], [-0.17, 0.3, 0, 0.18], [0.17, 0.3, 0, 0.18], [0, 0.3, -0.15, 0.18], [0, 0.3, 0.13, 0.17]]) {
      mesh(new SphereGeometry(r, 20, 14), cloth).position.set(x, top + y, z - 0.05);
    }
  } else if (kind === 'bow') {
    const ribbon = material('#3f6fb5');
    const front = surfacePoint(bread, 0, -0.32);
    const at = front ? front.point.clone().add(new Vector3(0, 0, 0.06)) : new Vector3(0, -0.3, 0.9);
    for (const side of [-1, 1]) {
      const wing = mesh(new ConeGeometry(0.11, 0.2, 16), ribbon);
      wing.rotation.z = side * Math.PI / 2; wing.position.copy(at).add(new Vector3(side * 0.1, 0, 0));
    }
    mesh(new SphereGeometry(0.05, 12, 10), ribbon).position.copy(at);
  }
  return group;
}

function sprite(text, color, own, size = 64) {
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = size;
  const g = canvas.getContext('2d');
  g.font = `600 ${size * 0.7}px system-ui, sans-serif`; g.textAlign = 'center'; g.textBaseline = 'middle';
  g.fillStyle = color; g.fillText(text, size / 2, size / 2 + 2);
  const map = new CanvasTexture(canvas); map.colorSpace = SRGBColorSpace;
  const material = new SpriteMaterial({ map, transparent: true, depthWrite: false });
  own.push(map, material);
  return new Sprite(material);
}

function props(own) {
  const group = new Group();
  const mat = (options) => { const m = new MeshStandardMaterial(options); own.push(m); return m; };
  const add = (parent, geometry, material) => { own.push(geometry); const m = new Mesh(geometry, material); parent.add(m); return m; };
  // A laptop on the table in front, its back to the viewer, screen glowing.
  const laptop = new Group();
  const shell = mat({ color: '#c9ccd1', roughness: 0.35, metalness: 0.6 });
  const base = add(laptop, new BoxGeometry(0.9, 0.04, 0.55), shell); base.position.set(0, 0, 0);
  const lid = new Group(); lid.position.set(0, 0.02, 0.27); laptop.add(lid);
  const lidMesh = add(lid, new BoxGeometry(0.9, 0.58, 0.035), shell); lidMesh.position.y = 0.29;
  const glow = mat({ color: '#9fd0ff', emissive: '#6fb6ff', emissiveIntensity: 0.6, roughness: 0.4 });
  const screen = add(lid, new BoxGeometry(0.8, 0.48, 0.01), glow); screen.position.set(0, 0.29, -0.022);
  const logo = add(lid, new SphereGeometry(0.035, 12, 8), mat({ color: '#f4f4f6', emissive: '#ffffff', emissiveIntensity: 0.3 }));
  logo.position.set(0, 0.3, 0.022); logo.scale.z = 0.2;
  lid.rotation.x = 0.28;
  laptop.position.set(0, -0.78, 1.05); laptop.scale.setScalar(0.85);
  laptop.userData = { glow };
  group.add(laptop);
  // Three thinking dots above and to the right.
  const thought = new Group();
  const dotMaterial = mat({ color: '#ffffff', emissive: '#ffffff', emissiveIntensity: 0.25, roughness: 0.6, transparent: true });
  const dots = [0, 1, 2].map(i => { const d = add(thought, new SphereGeometry(0.06 + i * 0.012, 14, 10), dotMaterial); d.position.set(i * 0.17, i * 0.12, 0); return d; });
  thought.position.set(0.72, 0.9, 0.3);
  group.add(thought);
  // A magnifying glass for browsing.
  const lens = new Group();
  add(lens, new TorusGeometry(0.16, 0.03, 8, 24), mat({ color: '#6a4f3a', roughness: 0.5 }));
  const glass = add(lens, new CylinderGeometry(0.15, 0.15, 0.01, 24), mat({ color: '#cfe8ff', transparent: true, opacity: 0.45, roughness: 0.05 }));
  glass.rotation.x = Math.PI / 2;
  const handle = add(lens, new CylinderGeometry(0.028, 0.032, 0.28, 10), mat({ color: '#6a4f3a', roughness: 0.5 }));
  handle.position.set(0.17, -0.2, 0); handle.rotation.z = 0.7;
  lens.position.set(0.85, 0.05, 0.8);
  group.add(lens);
  // Signs: z for sleeping, ! for waiting, sparkle for happy, a drop for upset.
  const sleep = [0, 1, 2].map(() => sprite('z', '#7d8a99', own));
  for (const z of sleep) group.add(z);
  const alert = sprite('!', '#e07a2f', own); alert.position.set(0.8, 0.95, 0.3); alert.scale.setScalar(0.36); group.add(alert);
  const sparkles = [0, 1, 2].map(() => sprite('✦', '#f4c430', own));
  for (const s of sparkles) group.add(s);
  const drop = new Mesh(new SphereGeometry(0.06, 12, 10), mat({ color: '#7fc4ff', roughness: 0.1, transparent: true, opacity: 0.85 }));
  own.push(drop.geometry); drop.scale.set(1, 1.4, 0.6); drop.position.set(0.78, 0.5, 0.7); group.add(drop);
  return { group, laptop, thought, dots, lens, sleep, alert, sparkles, drop };
}

// ---------- following the pointer ----------

// One set of listeners for the whole page, however many breads are drawn:
// each bread reads where the pointer is when it next draws. Touch is not
// followed (a finger lifts and leaves no pointer behind).
const pointer = { x: 0, y: 0, inside: false, moved: 0, users: 0 };
function pointerMoved(event) {
  pointer.inside = event.pointerType !== 'touch';
  pointer.x = event.clientX; pointer.y = event.clientY; pointer.moved = performance.now();
}
function pointerGone(event) {
  if (event.type === 'pointerout' && event.relatedTarget) return;
  pointer.inside = false; pointer.moved = performance.now();
}
function watchPointer() {
  if (pointer.users++ === 0) {
    addEventListener('pointermove', pointerMoved, { passive: true });
    document.addEventListener('pointerout', pointerGone, { passive: true });
    addEventListener('blur', pointerGone);
  }
  let watching = true;
  return () => {
    if (!watching) return;
    watching = false;
    if (--pointer.users === 0) {
      removeEventListener('pointermove', pointerMoved);
      document.removeEventListener('pointerout', pointerGone);
      removeEventListener('blur', pointerGone);
    }
  };
}
// How far the bread turns toward the pointer (radians), how far away the
// pointer must be to reach that, and how much each mood lets it look.
const FOLLOW = { turn: 0.42, pitch: 0.24, reach: 280, rate: 7 };
const FOLLOWS = { idle: 1, waiting: 1, thinking: 0.6, upset: 0.5, working: 0.35, browsing: 0, happy: 0, sleeping: 0 };

// ---------- the scene ----------

export function mountBread(canvas, { look = DEFAULT_LOOK, mood = 'idle', stage = false, motion = true, still = false } = {}) {
  // `still` keeps the drawn frame readable, for turning the bread into an icon.
  const renderer = new WebGLRenderer({ canvas, alpha: true, antialias: true, powerPreference: 'low-power', preserveDrawingBuffer: still });
  renderer.setPixelRatio(Math.min(2, globalThis.devicePixelRatio || 1));
  renderer.toneMapping = ACESFilmicToneMapping; renderer.toneMappingExposure = 1.05;
  const scene = new Scene(), camera = new PerspectiveCamera(stage ? 30 : 28, 1, 0.1, 40);
  scene.add(new HemisphereLight('#fff7ea', '#8a6f5a', 1.6));
  const key = new DirectionalLight('#fff1dc', 2.2); key.position.set(2.5, 4, 3.5); scene.add(key);
  const rim = new DirectionalLight('#cfe2ff', 0.8); rim.position.set(-3, 1.5, -2); scene.add(rim);

  const character = new Group(); scene.add(character);
  const lean = new Group(); character.add(lean);
  const extras = []; const signs = props(extras); scene.add(signs.group);
  let own = [], maps = [], parts, currentLook, currentMood = MOODS.includes(mood) ? mood : 'idle';
  let changedAt = performance.now(), frame = 0, last = 0, disposed = false, nextBlink = 1.5, blinkUntil = 0;
  const pose = { y: 0, tilt: 0, turn: 0, squash: 1, lean: 0 };
  // Where the bread is looking: -1..1 across and down, eased toward the pointer.
  const gaze = { x: 0, y: 0, aimX: 0, aimY: 0, seen: -1, at: 0 };
  // The camera, kept here so the face can be placed at the middle of its view.
  const view = stage ? { y: 0.9, distance: 5.4, at: 0.05 } : { y: 0.55, distance: 4.7, at: 0.02 };
  const stopWatching = motion && !still ? watchPointer() : () => {};

  function build(next) {
    for (const item of own) item.dispose?.();
    for (const map of maps) map.dispose();
    own = []; maps = [];
    lean.clear();
    currentLook = normalLook(next);
    const crust = crustMaterial(currentLook, maps);
    own.push(crust);
    // Built apart from the scene, so the face and accessories are placed on
    // the bread at its own size, whatever the scene's scale and pose.
    const holder = new Group(), bread = body(currentLook, crust, own);
    holder.add(bread);
    const faces = face(bread, own, currentLook.kind);
    holder.add(faces.group);
    holder.add(accessory(currentLook.accessory, bread, own, faces.eyes));
    // Fit the bread (with its hat) to the frame whatever its shape.
    const box = new Box3().setFromObject(holder), size = box.getSize(new Vector3()), center = box.getCenter(new Vector3());
    if (still) {
      // Icons keep the whole bread centred.
      const fit = 0.8 / Math.max(size.x / 2, size.y / 2 * 1.15);
      holder.scale.setScalar(fit);
      holder.position.set(-center.x * fit, -center.y * fit + 0.08, -center.z * fit);
    } else {
      // On screen the face is the middle of the frame, as a character
      // looking at you: the bread is fitted around its face, not its middle.
      const marks = [...faces.eyes, faces.mouth].filter(mark => mark.parent);
      const middle = marks.reduce((sum, mark) => sum.add(mark.position), new Vector3()).divideScalar(marks.length || 1);
      if (!marks.length) middle.copy(center);
      const across = Math.max(box.max.x - middle.x, middle.x - box.min.x), up = Math.max(box.max.y - middle.y, middle.y - box.min.y);
      // In the small circle, long breads may reach its edge so they read at a glance.
      const fit = (stage ? 0.86 : 0.94) / Math.max(across * (stage ? 1 : 0.88), up * 1.15);
      holder.scale.setScalar(fit);
      // Put the face on the camera's line of sight.
      const z = (middle.z - center.z) * fit, toward = new Vector3(0, view.at - view.y, -view.distance).normalize();
      const y = view.y + toward.y * (z - view.distance) / toward.z;
      holder.position.set(-middle.x * fit, y - middle.y * fit, -center.z * fit);
    }
    lean.add(holder);
    parts = { bread, ...faces };
    draw();
  }

  function resize() {
    const width = canvas.clientWidth || canvas.width, height = canvas.clientHeight || canvas.height;
    renderer.setSize(width, height, false);
    camera.aspect = width / height;
    camera.position.set(0, view.y, view.distance);
    camera.lookAt(0, view.at, 0);
    camera.updateProjectionMatrix();
    gaze.seen = -1;
  }

  // Where the pointer is from this bread, softened so it turns less the
  // closer it already is to facing it, and never more than FOLLOW allows.
  function aim() {
    if (gaze.seen === pointer.moved) return;
    gaze.seen = pointer.moved;
    gaze.aimX = gaze.aimY = 0;
    if (!pointer.inside) return;
    const box = canvas.getBoundingClientRect();
    if (!box.width) return;
    const soft = distance => distance / Math.hypot(distance, FOLLOW.reach);
    gaze.aimX = soft(pointer.x - (box.left + box.width / 2));
    gaze.aimY = soft(pointer.y - (box.top + box.height / 2));
  }
  // Whether the bread is still turning toward where it should look.
  function following() {
    const weight = FOLLOWS[currentMood] ?? 0;
    return Math.abs(gaze.aimX * weight - gaze.x) + Math.abs(gaze.aimY * weight - gaze.y) > 0.002;
  }

  function animate(now) {
    const t = now / 1000, since = (now - changedAt) / 1000, mood = currentMood;
    const ease = (from, to, rate = 0.12) => from + (to - from) * rate;
    let y = 0, tilt = 0, turn = 0, squash = 1, forward = 0;
    const breathe = Math.sin(t * 2.1);
    // Turn toward the pointer, easing at the same speed whatever the frame rate.
    const step = Math.min(0.25, Math.max(0, (now - (gaze.at || now)) / 1000)), weight = FOLLOWS[mood] ?? 0;
    const pull = 1 - Math.exp(-step * FOLLOW.rate);
    gaze.at = now;
    gaze.x += (gaze.aimX * weight - gaze.x) * pull; gaze.y += (gaze.aimY * weight - gaze.y) * pull;
    // Looking around on its own only while it is not looking at the pointer.
    const wander = motion ? Math.max(0, 1 - Math.hypot(gaze.x, gaze.y) * 2) : 0;
    if (mood === 'idle') { y = breathe * 0.025; squash = 1 + breathe * 0.012; turn = Math.sin(t * 0.4) * 0.12 * wander; }
    if (mood === 'thinking') { tilt = 0.16 + Math.sin(t * 1.3) * 0.04; turn = 0.2; y = Math.sin(t * 1.6) * 0.02; }
    if (mood === 'working') { forward = 0.16; y = Math.abs(Math.sin(t * 9)) * 0.025; squash = 1 - Math.abs(Math.sin(t * 9)) * 0.02; }
    if (mood === 'browsing') { turn = Math.sin(t * 1.4) * 0.45; y = breathe * 0.02; forward = 0.06; }
    if (mood === 'waiting') { const hop = Math.max(0, Math.sin(t * 5)); y = hop * 0.14; squash = 1 - (1 - hop) * 0.05; turn = Math.sin(t * 1.1) * 0.08; }
    if (mood === 'happy') { const hop = Math.abs(Math.sin(t * 6)); y = hop * 0.2; turn = Math.min(1, since / 1.1) * Math.PI * 2; squash = 1 + (hop - 0.5) * 0.06; }
    if (mood === 'sleeping') { y = -0.04 + breathe * 0.012; squash = 1 + Math.sin(t * 1.1) * 0.025; tilt = -0.12; }
    if (mood === 'upset') { y = -0.03; tilt = Math.sin(t * 14) * 0.03 * Math.max(0, 1 - since / 1.2) - 0.05; forward = -0.04; squash = 0.97; }
    pose.y = ease(pose.y, y, 0.25); pose.tilt = ease(pose.tilt, tilt); pose.lean = ease(pose.lean, forward);
    pose.turn = mood === 'happy' ? turn : ease(pose.turn % (Math.PI * 2), turn);
    pose.squash = ease(pose.squash, squash, 0.25);
    character.position.y = pose.y;
    character.rotation.set(pose.lean + gaze.y * FOLLOW.pitch, pose.turn + gaze.x * FOLLOW.turn, pose.tilt);
    character.scale.set(1 + (1 - pose.squash) * 0.6, pose.squash, 1 + (1 - pose.squash) * 0.6);

    // Eyes: blink now and then, close to sleep, glance up to think, down at the laptop.
    if (t > nextBlink) { blinkUntil = t + 0.12; nextBlink = t + 2.4 + Math.random() * 3; }
    const closed = mood === 'sleeping' || t < blinkUntil;
    const look = mood === 'thinking' ? [0.02, 0.035] : mood === 'working' ? [0, -0.035] : mood === 'browsing' ? [Math.sin(t * 2.8) * 0.03, 0] : [0, 0];
    for (const eye of parts.eyes) {
      eye.scale.y = ease(eye.scale.y, closed ? 0.12 : mood === 'waiting' ? 1.45 : 1.25, 0.5);
      eye.userData.base ??= eye.position.clone();
      eye.position.set(eye.userData.base.x + look[0] + gaze.x * 0.03, eye.userData.base.y + look[1] - gaze.y * 0.025, eye.userData.base.z);
    }
    if (parts.mouth.parent) {
      parts.mouth.visible = !['waiting', 'upset'].includes(mood);
      parts.surprised.visible = !parts.mouth.visible;
      parts.mouth.scale.setScalar(mood === 'happy' ? 1.4 : mood === 'sleeping' ? 0.6 : 1);
    }

    // Props.
    signs.laptop.visible = mood === 'working';
    signs.laptop.userData.glow.emissiveIntensity = 0.5 + Math.abs(Math.sin(t * 7)) * 0.4;
    signs.thought.visible = mood === 'thinking';
    signs.dots.forEach((dot, i) => { const pulse = (Math.sin(t * 4 - i * 0.9) + 1) / 2; dot.scale.setScalar(0.75 + pulse * 0.4); dot.material.opacity = 0.55 + pulse * 0.45; });
    signs.lens.visible = mood === 'browsing';
    signs.lens.position.x = 0.85 + Math.sin(t * 1.4) * 0.1; signs.lens.rotation.z = Math.sin(t * 1.4) * 0.2;
    signs.sleep.forEach((z, i) => {
      const phase = (t * 0.45 + i / 3) % 1;
      z.visible = mood === 'sleeping'; z.position.set(0.6 + phase * 0.35, 0.6 + phase * 0.6, 0.3);
      z.scale.setScalar(0.16 + phase * 0.16); z.material.opacity = Math.sin(phase * Math.PI);
    });
    signs.alert.visible = mood === 'waiting'; signs.alert.position.y = 0.95 + Math.max(0, Math.sin(t * 5)) * 0.1;
    signs.sparkles.forEach((s, i) => {
      const angle = t * 1.8 + (i * Math.PI * 2) / 3;
      s.visible = mood === 'happy'; s.position.set(Math.cos(angle) * 1.1, 0.55 + Math.sin(t * 3 + i) * 0.15, Math.sin(angle) * 0.4 + 0.3);
      s.scale.setScalar(0.18 + Math.sin(t * 6 + i) * 0.05);
    });
    signs.drop.visible = mood === 'upset'; signs.drop.position.y = 0.5 - ((t * 0.4) % 1) * 0.15;
  }

  function draw() {
    if (disposed) return;
    const now = performance.now();
    animate(now);
    renderer.render(scene, camera);
    last = now;
  }

  function loop(now) {
    frame = 0;
    if (disposed) return;
    aim();
    // Smooth while it turns toward the pointer; slow once it is settled.
    const interval = following() || !(currentMood === 'idle' || currentMood === 'sleeping') ? 1000 / 30 : 1000 / 8;
    if (!document.hidden && now - last >= interval - 2) draw();
    if (motion) frame = requestAnimationFrame(loop);
  }

  resize(); build(look);
  if (motion) frame = requestAnimationFrame(loop);
  const observer = globalThis.ResizeObserver ? new ResizeObserver(() => { resize(); draw(); }) : undefined;
  observer?.observe(canvas);

  return {
    get look() { return { ...currentLook }; },
    get mood() { return currentMood; },
    // Where it is looking, -1..1 across and down (0, 0 is straight ahead).
    get gaze() { return { x: gaze.x, y: gaze.y }; },
    // Where the middle of the face is drawn, 0..1 across and down the canvas.
    get face() {
      const marks = [...parts.eyes, parts.mouth].filter(mark => mark.parent);
      scene.updateMatrixWorld(true);
      const middle = marks.reduce((sum, mark) => sum.add(mark.getWorldPosition(new Vector3())), new Vector3()).divideScalar(marks.length || 1).project(camera);
      return { x: (middle.x + 1) / 2, y: (1 - middle.y) / 2 };
    },
    setLook(next) {
      const normal = normalLook(next);
      if (JSON.stringify(normal) !== JSON.stringify(currentLook)) build(normal);
    },
    setMood(next) {
      const value = MOODS.includes(next) ? next : 'idle';
      if (value === currentMood) return;
      currentMood = value; changedAt = performance.now();
      if (!motion) draw();
    },
    dispose() {
      disposed = true;
      stopWatching();
      if (frame) cancelAnimationFrame(frame);
      observer?.disconnect();
      for (const item of [...own, ...extras]) item.dispose?.();
      for (const map of maps) map.dispose();
      renderer.dispose();
      renderer.forceContextLoss?.();
    },
  };
}

// The bread as app icons: for Home Screen sizes a warm tile with the bread
// inside the safe zone that phones keep when they crop icons into shapes;
// for tab and toolbar sizes the bread alone on a clear background.
// Returns a PNG Blob for each size.
export async function breadIcons(look = DEFAULT_LOOK, sizes = [512, 192, 32]) {
  const large = Math.max(...sizes), canvas = document.createElement('canvas');
  canvas.width = canvas.height = large;
  canvas.style.cssText = `position:fixed;left:-${large * 2}px;top:0;width:${large}px;height:${large}px;pointer-events:none`;
  document.body.append(canvas);
  const bread = mountBread(canvas, { look, motion: false, still: true, stage: true });
  try {
    const tile = document.createElement('canvas');
    tile.width = tile.height = large;
    const g = tile.getContext('2d');
    const glow = g.createRadialGradient(large / 2, large * 0.38, large * 0.05, large / 2, large / 2, large * 0.72);
    glow.addColorStop(0, '#fffaf0'); glow.addColorStop(0.7, '#f4e6d0'); glow.addColorStop(1, '#ead6b8');
    g.fillStyle = glow; g.fillRect(0, 0, large, large);
    // Phones crop to about the middle 80%; the framed bread stays inside it.
    const inner = large * 1.3, offset = (large - inner) / 2;
    g.drawImage(canvas, offset, offset + large * 0.02, inner, inner);
    const blobs = {};
    for (const size of sizes) {
      const out = document.createElement('canvas');
      out.width = out.height = size;
      const o = out.getContext('2d');
      o.imageSmoothingQuality = 'high';
      // Tab and toolbar icons are tiny: the bread alone, nearly filling them.
      if (size < 128) o.drawImage(canvas, -size * 0.375, -size * 0.34, size * 1.75, size * 1.75);
      else o.drawImage(tile, 0, 0, size, size);
      blobs[size] = await new Promise(resolve => out.toBlob(resolve, 'image/png'));
    }
    return blobs;
  } finally { bread.dispose(); canvas.remove(); }
}
