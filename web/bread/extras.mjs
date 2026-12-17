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
import { CircleGeometry, ConeGeometry, CylinderGeometry, Mesh, SphereGeometry, TorusGeometry, Vector3 } from 'three';

const keep = (ctx, geometry) => { ctx.own.push(geometry); return geometry; };
const mesh = (ctx, geometry, material) => new Mesh(keep(ctx, geometry), material);

export const BUILDERS = {
  eyes: {
    dots: ctx => mesh(ctx, new CircleGeometry(0.06, 20), ctx.ink),
  },
  mouth: {
    smile(ctx) {
      const smile = mesh(ctx, new TorusGeometry(0.085, 0.016, 6, 24, Math.PI), ctx.ink);
      smile.rotation.z = Math.PI;
      return smile;
    },
  },
  cheeks: {
    blush(ctx) {
      const blush = ctx.material('#ff8f8f', { transparent: true, opacity: 0.45, depthWrite: false });
      for (const side of [-1, 1]) {
        const cheek = mesh(ctx, new CircleGeometry(0.07, 20), blush);
        cheek.position.set(side * (ctx.eyeSpread + 0.13), ctx.mouthY + 0.02, 0.006);
        ctx.face.add(cheek);
      }
    },
  },
  hat: {
    beret(ctx) {
      const felt = ctx.material('#c2413b');
      const cap = mesh(ctx, new SphereGeometry(0.5, 32, 16), felt);
      cap.scale.set(1, 0.32, 1); cap.position.set(0.1, ctx.top + 0.06, -0.05); cap.rotation.z = -0.25;
      const stalk = mesh(ctx, new CylinderGeometry(0.025, 0.035, 0.1, 8), felt);
      stalk.position.set(0.06, ctx.top + 0.24, -0.05); stalk.rotation.z = -0.25;
      ctx.body.add(cap, stalk);
    },
    chef(ctx) {
      const cloth = ctx.material('#ffffff');
      const band = mesh(ctx, new CylinderGeometry(0.3, 0.3, 0.22, 28), cloth);
      band.position.set(0, ctx.top + 0.08, -0.05);
      ctx.body.add(band);
      for (const [x, y, z, r] of [[0, 0.36, 0, 0.24], [-0.17, 0.3, 0, 0.18], [0.17, 0.3, 0, 0.18], [0, 0.3, -0.15, 0.18], [0, 0.3, 0.13, 0.17]]) {
        const puff = mesh(ctx, new SphereGeometry(r, 20, 14), cloth);
        puff.position.set(x, ctx.top + y, z - 0.05);
        ctx.body.add(puff);
      }
    },
  },
  eyewear: {
    glasses(ctx) {
      const frame = ctx.material('#2d2a2a');
      const front = ctx.surface(0, ctx.eyeY)?.point.z ?? ctx.box.max.z;
      for (const side of [-1, 1]) {
        const ring = mesh(ctx, new TorusGeometry(0.1, 0.016, 8, 28), frame);
        ring.position.set(side * ctx.eyeSpread, ctx.eyeY, (ctx.surface(side * ctx.eyeSpread, ctx.eyeY)?.point.z ?? front) + 0.05);
        ctx.body.add(ring);
      }
      const bridge = mesh(ctx, new CylinderGeometry(0.012, 0.012, ctx.eyeSpread * 2 - 0.2, 8), frame);
      bridge.rotation.z = Math.PI / 2; bridge.position.set(0, ctx.eyeY + 0.02, front + 0.05);
      ctx.body.add(bridge);
    },
  },
  neck: {
    'bow-tie'(ctx) {
      const ribbon = ctx.material('#3f6fb5');
      const front = ctx.surface(0, ctx.mouthY - 0.2);
      const at = front ? front.point.clone().add(new Vector3(0, 0, 0.06)) : new Vector3(0, ctx.mouthY - 0.2, ctx.box.max.z + 0.06);
      for (const side of [-1, 1]) {
        const wing = mesh(ctx, new ConeGeometry(0.1, 0.18, 16), ribbon);
        wing.rotation.z = side * Math.PI / 2; wing.position.copy(at).add(new Vector3(side * 0.09, 0, 0));
        ctx.body.add(wing);
      }
      const knot = mesh(ctx, new SphereGeometry(0.045, 12, 10), ribbon);
      knot.position.copy(at); ctx.body.add(knot);
    },
  },
};

// Draws one extra; returns what eyes and mouths make. Unknown ids draw nothing.
export function buildExtra(slot, id, ctx) {
  const builder = BUILDERS[slot]?.[id];
  return builder ? builder(ctx) : undefined;
}

