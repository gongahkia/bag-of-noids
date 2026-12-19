// What the bread can wear and hold, and its face parts, drawn with three.js
// primitives. The choices themselves (ids, labels, words) are in
// web/public/bread-look.mjs; this file only draws them.
//
// Each builder gets a `ctx` from bread-3d.mjs (see dress()):
//   own        array: push every geometry, material and texture made
//   material   (color, options) => MeshStandardMaterial, already in own
//   ink        the face's dark material
//   body       Group in body coordinates (the crumb face looks along +Z)
//   face       Group for cheeks; parts are laid onto the bread where put
//   surface    (x, y, fromAbove) => { point, normal } on the bread
//   top, box   the top of the bread over its middle, and its Box3
//   hands      [left, right] Groups at the stick ends (-Y along the stick)
//   feet       [left, right] Groups at the leg ends (+Z forward, ground at y 0)
//   eyeY, eyeSpread, mouthY, side (for eyes: -1 or 1), kind, color
// Eyes and mouths return their mesh, centred, facing +Z; the rest add
// themselves where they belong.
import {
  BoxGeometry, CatmullRomCurve3, CircleGeometry, CylinderGeometry, DoubleSide, ExtrudeGeometry,
  Group, Mesh, Shape, ShapeGeometry, SphereGeometry, TorusGeometry, TubeGeometry, Vector3,
} from 'three';

const sides = [-1, 1], pi = Math.PI;
const cream = '#fff3d8', gold = '#ffba23', cherry = '#df3451', navy = '#24203e', teal = '#13aaab';

function mesh(ctx, geometry, material) {
  ctx.own.push(geometry);
  return new Mesh(geometry, typeof material === 'string' ? ctx.material(material) : material);
}

function put(parent, object, x = 0, y = 0, z = 0) {
  object.position.set(x, y, z);
  parent.add(object);
  return object;
}
const group = (parent, ...at) => put(parent, new Group(), ...at);

function ball(ctx, parent, mat, x, y, z, rx, ry = rx, rz = rx) {
  const part = put(parent, mesh(ctx, new SphereGeometry(1, 16, 10), mat), x, y, z);
  part.scale.set(rx, ry, rz);
  return part;
}

function dome(ctx, parent, mat, y, radius, height) {
  const shell = new SphereGeometry(1, 24, 10, 0, 2 * pi, 0, pi / 2);
  const part = put(parent, mesh(ctx, shell, mat), 0, y, 0);
  part.scale.set(radius, height, radius);
  return part;
}

function drum(ctx, parent, mat, x, y, z, top, bottom, height) {
  return put(parent, mesh(ctx, new CylinderGeometry(top, bottom, height, 24), mat), x, y, z);
}

function block(ctx, parent, mat, x, y, z, width, height, depth) {
  return put(parent, mesh(ctx, new BoxGeometry(width, height, depth), mat), x, y, z);
}

function ring(ctx, parent, mat, x, y, z, radius, thickness, arc = 2 * pi) {
  return put(parent, mesh(ctx, new TorusGeometry(radius, thickness, 8, 28, arc), mat), x, y, z);
}

function stroke(ctx, parent, mat, radius, points) {
  const path = new CatmullRomCurve3(points.map(p => new Vector3(...p)));
  return put(parent, mesh(ctx, new TubeGeometry(path, points.length * 4, radius, 8), mat));
}

function disk(ctx, parent, mat, x, y, z, rx, ry = rx) {
  const part = put(parent, mesh(ctx, new CircleGeometry(rx, 24), mat), x, y, z);
  part.scale.y = ry / rx;
  return part;
}

// Flat ink for the face, a soft bevel for cut-out accessories.
function cut(ctx, parent, mat, x, y, z, outline, depth = 0) {
  const shape = new Shape();
  shape.moveTo(...outline[0]);
  for (const point of outline.slice(1)) shape.lineTo(...point);
  shape.closePath();
  const bevel = Math.min(0.009, depth / 3);
  const geometry = depth ? new ExtrudeGeometry(shape, {
    depth, bevelThickness: bevel, bevelSize: bevel, bevelSegments: 2,
  }) : new ShapeGeometry(shape);
  return put(parent, mesh(ctx, geometry, mat), x, y, z);
}

function star(radius) {
  return Array.from({ length: 10 }, (_, i) => {
    const angle = i * pi / 5, r = i % 2 ? radius * 0.52 : radius;
    return [r * Math.sin(angle), r * Math.cos(angle)];
  });
}

function flower(ctx, parent, petals, center, x, y, z, radius) {
  const bloom = group(parent, x, y, z);
  const outline = Array.from({ length: 40 }, (_, i) => {
    const a = i * pi / 20, r = radius * (0.8 - 0.2 * Math.sin(5 * a));
    return [r * Math.cos(a), r * Math.sin(a)];
  });
  cut(ctx, bloom, petals, 0, 0, 0, outline, 0.024);
  ball(ctx, bloom, center, 0, 0, 0.032, radius * 0.4, radius * 0.4, 0.028);
  return bloom;
}

function bow(ctx, parent, color, knot) {
  const ribbon = ctx.material(color);
  for (const side of sides) {
    const wing = drum(ctx, parent, ribbon, side * 0.094, 0, 0, 0.028, 0.1, 0.17);
    wing.rotation.z = side * pi / 2;
    wing.scale.z = 0.6;
  }
  ball(ctx, parent, knot, 0, 0, 0.025, 0.06, 0.066, 0.06);
}

// Limit the width on long loaves and flatten the crown in depth on toast.
function hat(ctx) {
  const size = ctx.box.getSize(new Vector3());
  const root = group(ctx.body, 0, ctx.top, ctx.box.getCenter(new Vector3()).z);
  root.scale.set(Math.min(1.2, size.x / 1.65), 0.78 + size.y * 0.14, Math.min(1.1, Math.max(0.56, size.z / 1.3)));
  return root;
}

const front = (ctx, x, y) => ctx.surface(x, y)?.point.z ?? ctx.box.max.z;

function lens(ctx, side) {
  const x = side * ctx.eyeSpread, y = ctx.eyeY;
  const frame = group(ctx.body, x, y, front(ctx, x, y) + 0.055);
  frame.rotation.y = Math.atan2(front(ctx, x - 0.08, y) - front(ctx, x + 0.08, y), 0.16);
  return frame;
}

function bridge(ctx, mat, span = 0.11) {
  const x = ctx.eyeSpread - span, y = ctx.eyeY + 0.02;
  stroke(ctx, ctx.body, mat, 0.019, [-x, 0, x].map(t => [t, y + (t ? 0 : 0.023), front(ctx, t, y) + 0.059]));
}

// The short breads curve under the mouth. Let the ends hang from the last
// stretch of front-facing crust instead of following the bottom of the loaf.
function collarPoint(ctx, x, drop, lift = 0.04) {
  const y = ctx.mouthY - drop;
  return [x, y, front(ctx, x, Math.max(y, ctx.mouthY - 0.15)) + lift];
}

function pendant(ctx, mat, drop) {
  const points = [-1, -0.5, 0, 0.5, 1].map(t => collarPoint(ctx, t * 0.32, drop - (drop - 0.09) * Math.abs(t)));
  stroke(ctx, ctx.body, mat, 0.025, points);
  return group(ctx.body, ...collarPoint(ctx, 0, drop, 0.058));
}

// The idle right arm swings out by half a radian. Angle the grip back so
// tall props point up and slightly out, clear of the arm.
function grip(ctx, angle = -0.73) {
  const item = group(ctx.hands[1]);
  item.rotation.z = angle;
  // Big enough to read in the 40 px circle.
  item.scale.setScalar(1.5);
  return item;
}

function shoes(ctx, draw) {
  const shoe = group(ctx.feet[0]);
  shoe.scale.setScalar(1.4);
  draw(shoe);
  ctx.feet[1].add(shoe.clone());
}

function cheeks(ctx, draw) {
  for (const side of sides) {
    const cheek = group(ctx.face, side * (ctx.eyeSpread + 0.133), ctx.mouthY + 0.015, 0.009);
    draw(cheek, side);
  }
}

// Place decorations off the centre line, clear of the face and the bun's icing.
function mark(ctx, across, height) {
  const x = across * ctx.box.max.x, y = ctx.eyeY + height * (ctx.top - ctx.eyeY);
  const hit = ctx.surface(x, y) ?? ctx.surface(x, ctx.eyeY);
  const patch = group(ctx.body);
  if (hit) {
    patch.position.copy(hit.point);
    if (hit.normal) patch.quaternion.setFromUnitVectors(new Vector3(0, 0, 1), hit.normal);
  } else patch.position.set(x, y, ctx.box.max.z);
  patch.translateZ(0.008);
  return patch;
}

export const BUILDERS = {
  hat: {
    beret(ctx) {
      const cap = hat(ctx), felt = ctx.material('#cd3544');
      drum(ctx, cap, '#97213a', 0, 0.016, 0, 0.37, 0.34, 0.115);
      ball(ctx, cap, felt, 0.065, 0.12, 0, 0.53, 0.18, 0.48).rotation.z = -0.21;
      drum(ctx, cap, felt, 0.046, 0.33, 0, 0.032, 0.04, 0.11).rotation.z = -0.25;
    },
    chef(ctx) {
      const cap = hat(ctx), cloth = ctx.material('#fffdf6');
      drum(ctx, cap, cloth, 0, 0.084, 0, 0.32, 0.3, 0.24);
      for (const [x, y, z, r] of [[0, 0.38, 0, 0.25], [-0.22, 0.32, 0, 0.2], [0.22, 0.32, 0, 0.2], [0, 0.3, -0.205, 0.195], [0, 0.3, 0.205, 0.195]]) {
        ball(ctx, cap, cloth, x, y, z, r);
      }
    },
    beanie(ctx) {
      const cap = hat(ctx), wool = ctx.material('#198e96');
      dome(ctx, cap, wool, 0.04, 0.44, 0.39);
      drum(ctx, cap, '#5bd0bb', 0, 0.06, 0, 0.465, 0.47, 0.165);
      ball(ctx, cap, cream, 0, 0.49, 0, 0.13);
    },
    cap(ctx) {
      const cap = hat(ctx), denim = ctx.material('#3866c1');
      dome(ctx, cap, denim, -0.028, 0.455, 0.38);
      ball(ctx, cap, '#214485', 0, 0.032, 0.424, 0.445, 0.049, 0.34).rotation.x = 0.1;
      ball(ctx, cap, denim, 0, 0.353, 0, 0.055, 0.036, 0.055);
      cut(ctx, cap, cream, 0, 0.18, 0.381, star(0.085), 0.02).rotation.x = -0.51;
    },
    'top-hat'(ctx) {
      const cap = hat(ctx), felt = ctx.material(navy);
      drum(ctx, cap, felt, 0, 0.023, 0, 0.51, 0.5, 0.079);
      drum(ctx, cap, felt, 0, 0.29, 0, 0.365, 0.3, 0.5);
      drum(ctx, cap, cherry, 0, 0.135, 0, 0.333, 0.317, 0.12);
    },
    crown(ctx) {
      const cap = hat(ctx), metal = ctx.material(gold, { metalness: 0.2, roughness: 0.35, side: DoubleSide });
      drum(ctx, cap, metal, 0, 0.058, 0, 0.38, 0.355, 0.18);
      const rim = new CylinderGeometry(0.44, 0.375, 0.28, 16, 1, true);
      const p = rim.attributes.position;
      for (let i = 1; i < 16; i += 2) p.setY(i, -0.067);
      rim.computeVertexNormals();
      put(cap, mesh(ctx, rim, metal), 0, 0.258, 0);
      const tips = ctx.material('#ffe485');
      for (let i = 0; i < 8; i++) {
        const a = i * pi / 4;
        ball(ctx, cap, tips, 0.44 * Math.sin(a), 0.398, 0.44 * Math.cos(a), 0.043);
      }
      ball(ctx, cap, '#ed2451', 0, 0.14, 0.383, 0.078, 0.096, 0.046);
    },
    party(ctx) {
      const cap = hat(ctx), cone = ctx.material('#ef4573');
      drum(ctx, cap, cone, 0, 0.278, 0, 0.015, 0.34, 0.65);
      for (const y of [0.123, 0.35]) {
        const r = 0.325 - y * 0.5;
        drum(ctx, cap, y < 0.2 ? gold : teal, 0, y, 0, r - 0.025, r + 0.025, 0.1);
      }
      ball(ctx, cap, '#ffcf3d', 0, 0.621, 0, 0.095);
    },
    flowers(ctx) {
      const cap = hat(ctx), leaf = ctx.material('#4d995f');
      ring(ctx, cap, leaf, 0, 0.019, 0, 0.416, 0.047).rotation.x = pi / 2;
      const pink = ctx.material('#ff5474'), white = ctx.material(cream), pollen = ctx.material(gold);
      for (let i = -2; i <= 2; i++) {
        const a = i * 0.716;
        flower(ctx, cap, i % 2 ? pink : white, pollen, 0.42 * Math.sin(a), 0.09, 0.42 * Math.cos(a), 0.17).rotation.y = a;
      }
    },
    bucket(ctx) {
      const cap = hat(ctx), cotton = ctx.material('#ffad2e');
      drum(ctx, cap, cotton, 0, 0.24, 0, 0.34, 0.426, 0.29);
      drum(ctx, cap, '#ef6628', 0, 0.18, 0, 0.41, 0.43, 0.085);
      drum(ctx, cap, cotton, 0, 0.065, 0, 0.421, 0.57, 0.15);
    },
    cowboy(ctx) {
      const cap = hat(ctx), leather = ctx.material('#b86029');
      const brim = new CylinderGeometry(0.62, 0.62, 0.07, 36);
      const p = brim.attributes.position;
      for (let i = 0; i < p.count; i++) p.setY(i, p.getY(i) + 0.19 * (p.getX(i) / 0.62) ** 4);
      brim.computeVertexNormals();
      put(cap, mesh(ctx, brim, leather), 0, 0.017, 0).scale.z = 0.8;
      drum(ctx, cap, leather, 0, 0.21, 0, 0.309, 0.4, 0.4);
      drum(ctx, cap, '#582937', 0, 0.156, 0, 0.368, 0.39, 0.092);
      cut(ctx, cap, gold, 0, 0.155, 0.39, star(0.09), 0.016);
    },
    headphones(ctx) {
      const shell = ctx.material(navy), pads = ctx.material('#ff556b');
      const half = ctx.box.getSize(new Vector3()).x / 2, mid = ctx.box.getCenter(new Vector3());
      const y = ctx.eyeY + 0.05;
      const depth = x => mid.z + (ctx.kind === 'baguette' ? x * 0.18 : 0);
      const path = [[0, ctx.top + 0.079, mid.z]];
      for (const side of sides) {
        const x = side * half, z = depth(x);
        const shoulder = ctx.surface(x * 0.82, depth(x * 0.82), true);
        const h = Math.max(shoulder?.point.y ?? ctx.top, ctx.top - 0.13);
        const curve = [[x * 0.56, h + 0.118, depth(x * 0.56)], [x * 0.94, h + 0.079, z], [x, y + 0.06, z]];
        if (side < 0) path.unshift(...curve.reverse());
        else path.push(...curve);
        ball(ctx, ctx.body, shell, x, y, z, 0.14, 0.231, 0.205);
        ball(ctx, ctx.body, pads, x + side * 0.082, y, z, 0.115, 0.198, 0.184);
      }
      stroke(ctx, ctx.body, shell, 0.054, path);
    },
    halo(ctx) {
      const glow = ctx.material('#ffd63c', { emissive: '#ff9d00', emissiveIntensity: 0.44 });
      ring(ctx, hat(ctx), glow, 0, 0.235, 0, 0.413, 0.049).rotation.x = pi / 2 - 0.14;
    },
    antenna(ctx) {
      const cap = hat(ctx), wire = ctx.material('#433764'), tip = ctx.material('#65e69c');
      for (const s of sides) {
        stroke(ctx, cap, wire, 0.032, [[s * 0.126, -0.076, 0], [s * 0.19, 0.176, 0], [s * 0.335, 0.355, 0]]);
        ball(ctx, cap, tip, s * 0.335, 0.355, 0, 0.107);
      }
    },
    bow(ctx) {
      const cap = hat(ctx), ribbon = group(cap, 0.085, 0.114, 0.135);
      ribbon.scale.setScalar(1.96);
      ribbon.rotation.z = -0.23;
      bow(ctx, ribbon, '#ed315a', '#ff7e8b');
    },
    wizard(ctx) {
      const cap = hat(ctx), velvet = ctx.material('#533598');
      ball(ctx, cap, velvet, 0, 0.021, 0, 0.554, 0.064, 0.525);
      const cone = new CylinderGeometry(0.006, 0.38, 0.673, 24, 10);
      const p = cone.attributes.position;
      for (let i = 0; i < p.count; i++) p.setX(i, p.getX(i) - 0.235 * (p.getY(i) / 0.673 + 0.5) ** 3);
      cone.computeVertexNormals();
      put(cap, mesh(ctx, cone, velvet), 0, 0.361, 0);
      drum(ctx, cap, '#aa68ec', 0, 0.14, 0, 0.303, 0.356, 0.095);
      cut(ctx, cap, gold, -0.025, 0.326, 0.223, star(0.109), 0.022).rotation.x = -0.5;
    },
  },

  eyewear: {
    glasses(ctx) {
      const frame = ctx.material('#332234');
      for (const s of sides) ring(ctx, lens(ctx, s), frame, 0, 0, 0, 0.113, 0.02);
      bridge(ctx, frame);
    },
    sunglasses(ctx) {
      const frame = ctx.material('#221e38', { roughness: 0.27 }), shine = ctx.material('#95dcee');
      for (const s of sides) {
        const eye = lens(ctx, s);
        cut(ctx, eye, frame, 0, 0, -0.014, [[-0.14, 0.083], [0.14, 0.083], [0.119, -0.04],
          [0.08, -0.088], [0, -0.103], [-0.08, -0.088], [-0.119, -0.04]], 0.033);
        block(ctx, eye, shine, -0.052, 0.018, 0.031, 0.026, 0.105, 0.01).rotation.z = -0.61;
      }
      bridge(ctx, frame, 0.13);
    },
    monocle(ctx) {
      const metal = ctx.material(gold, { metalness: 0.24, roughness: 0.32 });
      const eye = lens(ctx, 1);
      ring(ctx, eye, metal, 0, 0, 0, 0.119, 0.024);
      stroke(ctx, eye, metal, 0.012, [[0.116, -0.031, 0], [0.147, -0.19, 0.02], [0.195, -0.274, 0]]);
    },
    'star-glasses'(ctx) {
      const rim = ctx.material('#ff367d'), glass = ctx.material('#542689');
      for (const s of sides) {
        const eye = lens(ctx, s);
        cut(ctx, eye, rim, 0, -0.01, -0.013, star(0.176), 0.026);
        cut(ctx, eye, glass, 0, -0.01, 0.023, star(0.109));
      }
      bridge(ctx, rim, 0.105);
    },
    goggles(ctx) {
      const frame = ctx.material('#156982'), glass = ctx.material('#52e4ff', { transparent: true, opacity: 0.42, depthWrite: false });
      for (const s of sides) {
        const eye = lens(ctx, s);
        ring(ctx, eye, frame, 0, 0, 0, 0.115, 0.036).scale.x = 1.13;
        disk(ctx, eye, glass, 0, 0, 0.013, 0.12, 0.105);
        block(ctx, eye, frame, s * 0.172, 0, -0.015, 0.08, 0.09, 0.07);
      }
      bridge(ctx, frame, 0.135);
    },
    eyepatch(ctx) {
      const leather = ctx.material('#281e30');
      const eye = lens(ctx, -1);
      ball(ctx, eye, leather, 0, -0.009, 0, 0.13, 0.114, 0.039);
      const strap = [-0.46, -ctx.eyeSpread, 0, 0.18, 0.38].map((x, i) => {
        const y = ctx.eyeY + [-0.035, 0, 0.104, 0.176, 0.22][i];
        return [x, y, front(ctx, x, y) + 0.036];
      });
      stroke(ctx, ctx.body, leather, 0.02, strap);
    },
  },

  neck: {
    'bow-tie'(ctx) {
      bow(ctx, group(ctx.body, ...collarPoint(ctx, 0, 0.229, 0.058)), '#3461bd', '#6497ed');
    },
    scarf(ctx) {
      const wool = ctx.material('#e22d43');
      const path = [-1, -0.55, 0, 0.55, 1].map(t => collarPoint(ctx, t * 0.388, 0.215 - t * t * 0.06));
      stroke(ctx, ctx.body, wool, 0.078, path);
      const end = group(ctx.body, ...collarPoint(ctx, 0.214, 0.204, 0.08));
      end.rotation.z = 0.33;
      block(ctx, end, wool, 0, -0.141, 0, 0.142, 0.314, 0.074);
      block(ctx, end, gold, 0, -0.225, 0, 0.145, 0.052, 0.079);
      ball(ctx, end, wool, 0, 0, 0, 0.101);
    },
    bandana(ctx) {
      const cotton = ctx.material('#cf2834');
      const bib = group(ctx.body, ...collarPoint(ctx, 0, 0.175));
      cut(ctx, bib, cotton, 0, 0, 0, [[-0.315, 0.066], [0, 0.012], [0.315, 0.066], [0.024, -0.218]], 0.039);
      cut(ctx, bib, cream, 0.017, -0.083, 0.051, star(0.06));
    },
    tie(ctx) {
      const tie = group(ctx.body, ...collarPoint(ctx, 0, 0.187));
      cut(ctx, tie, '#3747a7', 0, 0, 0, [[-0.038, 0], [0.038, 0], [0.082, -0.247], [0, -0.317], [-0.082, -0.247]], 0.04);
      drum(ctx, tie, '#566edb', 0, 0, 0.026, 0.082, 0.05, 0.108).scale.z = 0.75;
    },
    medal(ctx) {
      const prize = pendant(ctx, '#df2548', 0.229);
      drum(ctx, prize, gold, 0, -0.067, 0.013, 0.112, 0.112, 0.055).rotation.x = pi / 2;
      cut(ctx, prize, '#fff49b', 0, -0.067, 0.043, star(0.072), 0.014);
    },
    pearls(ctx) {
      const pearl = ctx.material('#fff9ef', { roughness: 0.18 });
      for (let i = -4; i <= 4; i++) {
        const t = i / 4;
        ball(ctx, ctx.body, pearl, ...collarPoint(ctx, t * 0.326, 0.24 - t * t * 0.112), 0.052);
      }
    },
    lanyard(ctx) {
      const badge = pendant(ctx, teal, 0.231);
      block(ctx, badge, '#fffcf2', 0, -0.067, 0, 0.255, 0.182, 0.048);
      block(ctx, badge, '#147c92', 0, 0.01, 0.005, 0.258, 0.044, 0.053);
      disk(ctx, badge, cherry, -0.061, -0.075, 0.025, 0.039);
      block(ctx, badge, navy, 0.044, -0.075, 0.026, 0.09, 0.025, 0.007);
    },
  },

  held: {
    coffee(ctx) {
      const cup = grip(ctx);
      drum(ctx, cup, '#fffaf0', 0, 0.1, 0.05, 0.085, 0.068, 0.19);
      drum(ctx, cup, '#b8743d', 0, 0.095, 0.05, 0.088, 0.08, 0.07);
      drum(ctx, cup, '#f3e6d0', 0, 0.205, 0.05, 0.092, 0.092, 0.03);
    },
    balloon(ctx) {
      const hold = grip(ctx, -0.6);
      stroke(ctx, hold, '#f4efe6', 0.006, [[0, 0, 0], [0.03, 0.25, 0], [-0.02, 0.5, 0], [0, 0.7, 0]]);
      ball(ctx, hold, ctx.material(cherry, { roughness: 0.25 }), 0, 0.86, 0, 0.17, 0.2, 0.17);
      drum(ctx, hold, cherry, 0, 0.67, 0, 0.012, 0.03, 0.04);
    },
    flag(ctx) {
      const pole = grip(ctx, -0.6);
      drum(ctx, pole, '#8a5a32', 0, 0.26, 0, 0.014, 0.014, 0.6);
      ball(ctx, pole, gold, 0, 0.57, 0, 0.026);
      cut(ctx, pole, teal, 0.012, 0.42, 0, [[0, 0.13], [0.26, 0.07], [0, 0]], 0.012);
    },
    spoon(ctx) {
      const spoon = grip(ctx, -0.6), wood = ctx.material('#c98a4b');
      drum(ctx, spoon, wood, 0, 0.18, 0, 0.018, 0.022, 0.42);
      ball(ctx, spoon, wood, 0, 0.42, 0, 0.07, 0.1, 0.03);
    },
    flower(ctx) {
      const stem = grip(ctx, -0.6), leaf = ctx.material('#4d995f');
      stroke(ctx, stem, leaf, 0.012, [[0, -0.02, 0], [0.02, 0.18, 0], [0, 0.36, 0]]);
      ball(ctx, stem, leaf, 0.05, 0.17, 0, 0.05, 0.022, 0.02).rotation.z = 0.5;
      flower(ctx, stem, ctx.material('#ff5474'), ctx.material(gold), 0, 0.4, 0, 0.11);
    },
    umbrella(ctx) {
      const brolly = grip(ctx, -0.6), canvas = ctx.material('#3f6fb5', { side: DoubleSide });
      drum(ctx, brolly, navy, 0, 0.32, 0, 0.012, 0.012, 0.7);
      ring(ctx, brolly, navy, 0.045, -0.03, 0, 0.045, 0.012, pi).rotation.z = pi;
      dome(ctx, brolly, canvas, 0.62, 0.36, 0.17);
      ball(ctx, brolly, navy, 0, 0.8, 0, 0.022);
    },
    book(ctx) {
      const book = grip(ctx, -0.3);
      block(ctx, book, '#c2413b', 0, 0.1, 0.02, 0.2, 0.27, 0.06);
      block(ctx, book, '#fffaf0', 0.006, 0.1, 0.02, 0.19, 0.25, 0.066);
      block(ctx, book, gold, 0, 0.17, 0.054, 0.12, 0.022, 0.004);
    },
    wand(ctx) {
      const wand = grip(ctx, -0.6);
      drum(ctx, wand, navy, 0, 0.17, 0, 0.012, 0.016, 0.36);
      cut(ctx, wand, ctx.material(gold, { emissive: '#ff9d00', emissiveIntensity: 0.35 }), 0, 0.4, -0.01, star(0.1), 0.025);
    },
    whisk(ctx) {
      const whisk = grip(ctx, -0.6), steel = ctx.material('#c9ccd1', { metalness: 0.6, roughness: 0.3 });
      drum(ctx, whisk, '#e07a2f', 0, 0.08, 0, 0.026, 0.026, 0.17);
      for (let i = 0; i < 4; i++) {
        const loop = ring(ctx, whisk, steel, 0, 0.29, 0, 0.075, 0.006);
        loop.scale.y = 1.9; loop.rotation.y = i * pi / 4;
      }
    },
  },

  feet: {
    sneakers(ctx) {
      shoes(ctx, shoe => {
        ball(ctx, shoe, '#e94a3f', 0, 0.05, 0.05, 0.075, 0.055, 0.12);
        block(ctx, shoe, '#fffaf0', 0, 0.012, 0.05, 0.15, 0.024, 0.25);
        block(ctx, shoe, '#fffaf0', 0, 0.085, 0.09, 0.06, 0.012, 0.05);
      });
    },
    boots(ctx) {
      shoes(ctx, shoe => {
        drum(ctx, shoe, '#f2c230', 0, 0.12, 0, 0.06, 0.065, 0.2);
        ball(ctx, shoe, '#f2c230', 0, 0.045, 0.05, 0.07, 0.05, 0.11);
        block(ctx, shoe, '#3b2a1e', 0, 0.008, 0.035, 0.14, 0.016, 0.23);
      });
    },
    socks(ctx) {
      shoes(ctx, shoe => {
        for (let i = 0; i < 5; i++) drum(ctx, shoe, i % 2 ? '#fffaf0' : '#e0569a', 0, 0.04 + i * 0.045, 0, 0.042, 0.042, 0.045);
        ball(ctx, shoe, '#e0569a', 0, 0.035, 0.04, 0.05, 0.04, 0.09);
      });
    },
    skates(ctx) {
      shoes(ctx, shoe => {
        ball(ctx, shoe, '#9b7cc4', 0, 0.085, 0.03, 0.07, 0.07, 0.11);
        block(ctx, shoe, '#fffaf0', 0, 0.045, 0.03, 0.12, 0.02, 0.22);
        for (const z of [-0.05, 0.11]) for (const x of [-0.045, 0.045]) {
          drum(ctx, shoe, gold, x, 0.022, z, 0.022, 0.022, 0.025).rotation.z = pi / 2;
        }
      });
    },
    flippers(ctx) {
      shoes(ctx, shoe => {
        cut(ctx, shoe, '#2fb58a', 0, 0.012, 0, [[-0.05, -0.03], [0.05, -0.03], [0.12, 0.27], [0, 0.24], [-0.12, 0.27]], 0.018).rotation.x = pi / 2;
        ball(ctx, shoe, '#2fb58a', 0, 0.04, 0.02, 0.06, 0.04, 0.07);
      });
    },
    slippers(ctx) {
      shoes(ctx, shoe => {
        const fluff = ctx.material('#ffd3e0', { roughness: 0.95 });
        ball(ctx, shoe, fluff, 0, 0.05, 0.05, 0.08, 0.055, 0.12);
        for (const s of sides) ball(ctx, shoe, fluff, s * 0.03, 0.13, 0.11, 0.018, 0.06, 0.015).rotation.z = -s * 0.25;
        ball(ctx, shoe, ctx.ink, 0, 0.08, 0.17, 0.012);
      });
    },
  },

  // Eyes are returned, centred, facing +Z, about 0.12 wide.
  eyes: {
    dots: ctx => mesh(ctx, new CircleGeometry(0.06, 20), ctx.ink),
    shiny(ctx) {
      const eye = new Group();
      disk(ctx, eye, ctx.ink, 0, 0, 0, 0.072, 0.08);
      disk(ctx, eye, '#ffffff', 0.024, 0.03, 0.002, 0.024);
      disk(ctx, eye, '#ffffff', -0.022, -0.026, 0.002, 0.011);
      return eye;
    },
    lashes(ctx) {
      const eye = new Group(), side = ctx.side ?? 1;
      disk(ctx, eye, ctx.ink, 0, 0, 0, 0.06);
      for (const [x, y, a] of [[0.045, 0.05, 0.6], [0.065, 0.025, 1.1]]) block(ctx, eye, ctx.ink, side * x, y, 0, 0.012, 0.045, 0.004).rotation.z = -side * a;
      return eye;
    },
    sleepy(ctx) {
      const eye = new Group();
      put(eye, mesh(ctx, new CircleGeometry(0.065, 20, pi, pi), ctx.ink), 0, 0.01, 0);
      block(ctx, eye, ctx.ink, 0, 0.012, 0, 0.15, 0.016, 0.004);
      return eye;
    },
    stars: ctx => cut(ctx, new Group(), ctx.ink, 0, 0, 0, star(0.1)),
    beads: ctx => mesh(ctx, new CircleGeometry(0.034, 16), ctx.ink),
    happy(ctx) {
      const arch = mesh(ctx, new TorusGeometry(0.052, 0.016, 6, 16, pi), ctx.ink);
      arch.position.y = -0.02;
      const eye = new Group(); eye.add(arch);
      return eye;
    },
  },

  // Mouths are returned, centred, facing +Z.
  mouth: {
    smile(ctx) {
      const smile = mesh(ctx, new TorusGeometry(0.085, 0.016, 6, 24, pi), ctx.ink);
      smile.rotation.z = pi;
      return smile;
    },
    grin(ctx) {
      const mouth = new Group();
      put(mouth, mesh(ctx, new CircleGeometry(0.1, 24, pi, pi), ctx.ink), 0, 0.04, 0);
      disk(ctx, mouth, '#ff7d8a', 0, -0.025, 0.002, 0.045, 0.025);
      return mouth;
    },
    cat(ctx) {
      const mouth = new Group();
      for (const s of sides) ring(ctx, mouth, ctx.ink, s * 0.042, 0.01, 0, 0.042, 0.014, pi).rotation.z = pi;
      return mouth;
    },
    tongue(ctx) {
      const mouth = new Group();
      ring(ctx, mouth, ctx.ink, 0, 0.02, 0, 0.085, 0.016, pi).rotation.z = pi;
      disk(ctx, mouth, '#ff6f86', 0.02, -0.08, 0.002, 0.04, 0.05);
      return mouth;
    },
    small: ctx => { const mouth = new Group(); disk(ctx, mouth, ctx.ink, 0, -0.01, 0, 0.03, 0.038); return mouth; },
    flat: ctx => { const mouth = new Group(); block(ctx, mouth, ctx.ink, 0, -0.02, 0, 0.13, 0.017, 0.004); return mouth; },
  },

  // Cheeks are laid onto the bread where they are put.
  cheeks: {
    blush(ctx) {
      const pink = ctx.material('#ff8f8f', { transparent: true, opacity: 0.5, depthWrite: false });
      cheeks(ctx, cheek => disk(ctx, cheek, pink, 0, 0, 0, 0.07, 0.055));
    },
    freckles(ctx) {
      const spot = ctx.material('#a0603a');
      cheeks(ctx, cheek => { for (const [x, y] of [[-0.03, 0.02], [0.03, 0.025], [0, -0.025]]) disk(ctx, cheek, spot, x, y, 0, 0.012); });
    },
    seeds(ctx) {
      // Cream seeds with a toasted edge, so they show on crumb and crust alike.
      const seed = ctx.material('#fff6dc'), edge = ctx.material('#a8703f');
      cheeks(ctx, cheek => {
        for (const [x, y, a] of [[-0.035, 0.022, 0.4], [0.035, 0.024, -0.5], [0, -0.028, 0.1]]) {
          disk(ctx, cheek, edge, x, y, 0, 0.03, 0.017).rotation.z = a;
          disk(ctx, cheek, seed, x, y, 0.002, 0.024, 0.012).rotation.z = a;
        }
      });
    },
    hearts(ctx) {
      const pink = ctx.material('#ff6f8f');
      const heart = Array.from({ length: 24 }, (_, i) => {
        const t = i / 24 * 2 * pi;
        return [0.0042 * 16 * Math.sin(t) ** 3, 0.0042 * (13 * Math.cos(t) - 5 * Math.cos(2 * t) - 2 * Math.cos(3 * t) - Math.cos(4 * t))];
      });
      cheeks(ctx, cheek => cut(ctx, cheek, pink, 0, 0, 0, heart));
    },
  },

  // Marks are on the bread itself.
  marks: {
    bite(ctx) {
      // A bite out of the top corner that faces you: crumb showing, with a
      // scalloped toasted edge so it reads on crust and crumb alike.
      const crumbs = ctx.material('#f8ead0', { roughness: 0.95 }), edge = ctx.material('#b97a3c');
      const patch = mark(ctx, 0.5, 0.62);
      for (const [x, y, r] of [[-0.06, 0.015, 0.08], [0.06, -0.015, 0.075], [0.0, 0.075, 0.07]]) {
        disk(ctx, patch, edge, x, y, 0, r + 0.018);
      }
      for (const [x, y, r] of [[-0.06, 0.015, 0.08], [0.06, -0.015, 0.075], [0.0, 0.075, 0.07]]) {
        disk(ctx, patch, crumbs, x, y, 0.004, r);
      }
    },
    sprinkles(ctx) {
      // Fairy bread: on top, and over the front above the eyes.
      const colours = ['#ff5a7a', '#ffd23f', '#3fc1ff', '#7ee07a', '#b47cff', '#ffffff'].map(c => ctx.material(c, { roughness: 0.4 }));
      const size = ctx.box.getSize(new Vector3()), mid = ctx.box.getCenter(new Vector3());
      let seed = 11;
      const random = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
      for (let i = 0; i < 44; i++) {
        const onTop = i % 2 === 0;
        const x = mid.x + (random() - 0.5) * size.x * 0.75;
        const hit = onTop ? ctx.surface(x, mid.z + (random() - 0.2) * size.z * 0.5, true)
          : ctx.surface(x, ctx.eyeY + 0.14 + random() * Math.max(0.05, ctx.top - ctx.eyeY - 0.22));
        if (!hit) continue;
        const bit = put(ctx.body, mesh(ctx, new CylinderGeometry(0.016, 0.016, 0.08, 6), colours[i % colours.length]));
        bit.position.copy(hit.point).addScaledVector(hit.normal, 0.016);
        bit.quaternion.setFromUnitVectors(new Vector3(0, 1, 0), hit.normal);
        bit.rotateX(pi / 2); bit.rotateZ(random() * pi);
      }
    },
    sticker(ctx) {
      // On the side that faces you (the bread is turned a little).
      const patch = mark(ctx, 0.6, 0.6);
      disk(ctx, patch, '#ffffff', 0, 0, 0, 0.14);
      cut(ctx, patch, ctx.material(gold), 0, 0, 0.003, star(0.1));
    },
    butter(ctx) {
      const hit = ctx.surface(0.05, ctx.box.getCenter(new Vector3()).z, true);
      const pat = group(ctx.body);
      if (hit) { pat.position.copy(hit.point); pat.quaternion.setFromUnitVectors(new Vector3(0, 1, 0), hit.normal); }
      else pat.position.set(0.05, ctx.top, 0);
      block(ctx, pat, ctx.material('#ffe27a', { roughness: 0.35 }), 0, 0.05, 0, 0.34, 0.1, 0.26).rotation.y = 0.3;
      disk(ctx, pat, ctx.material('#ffe9a0', { roughness: 0.3, transparent: true, opacity: 0.85 }), 0, 0.006, 0, 0.3, 0.24).rotation.x = -pi / 2;
    },
    jam(ctx) {
      const patch = mark(ctx, -0.45, 0.62), jam = ctx.material('#c8243f', { roughness: 0.25, transparent: true, opacity: 0.9 });
      const blob = Array.from({ length: 20 }, (_, i) => {
        const a = i / 20 * 2 * pi, r = 0.11 * (1 + 0.25 * Math.sin(3 * a) + 0.12 * Math.cos(5 * a));
        return [r * Math.cos(a) * 1.4, r * Math.sin(a)];
      });
      cut(ctx, patch, jam, 0, 0, 0, blob, 0.012);
    },
  },
};

// Draws one extra; returns what eyes and mouths make. Unknown ids draw nothing.
export function buildExtra(slot, id, ctx) {
  const builder = BUILDERS[slot]?.[id];
  return builder ? builder(ctx) : undefined;
}
