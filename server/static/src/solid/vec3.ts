/**
 * The vector vocabulary of the solid pipeline: points, directions, rotations
 * and the arithmetic on them.
 *
 * No DOM, no packages, and nothing here knows what solid it is describing.
 * It lives in `src/solid/` so the pipeline that turns ANY closed convex surface
 * into DOM (`screen-frame.ts`, `reading-pose.ts`, `facet-placement.ts`) has a
 * neutral home for it; `motion/die-geometry.ts` re-exports every symbol, so
 * dice and motion code keep importing it from there. The dependency therefore
 * runs die -> solid and never back: `no-die-imports.test.ts` fails if a
 * production module in this directory imports one named for a die.
 */

/** A point or direction in 3D. Deliberately a plain tuple: no dependencies. */
export type Vec3 = readonly [number, number, number];

/**
 * A rotation as (x, y, z, w). Defined here so every consumer shares one type:
 * the reading pose, the die's presented-face lookup and the rigid-body
 * integrator. Unused inside this module by design.
 */
export type Quat = readonly [number, number, number, number];

/** See `Quat`: the rest orientation. */
export const QUAT_IDENTITY: Quat = Object.freeze([0, 0, 0, 1] as const);

export function vec3(x: number, y: number, z: number): Vec3 {
  return Object.freeze([x, y, z] as const);
}

export function add(a: Vec3, b: Vec3): Vec3 {
  return vec3(a[0] + b[0], a[1] + b[1], a[2] + b[2]);
}

export function subtract(a: Vec3, b: Vec3): Vec3 {
  return vec3(a[0] - b[0], a[1] - b[1], a[2] - b[2]);
}

export function scale(a: Vec3, factor: number): Vec3 {
  return vec3(a[0] * factor, a[1] * factor, a[2] * factor);
}

export function dot(a: Vec3, b: Vec3): number {
  return a[0] * b[0] + a[1] * b[1] + a[2] * b[2];
}

export function cross(a: Vec3, b: Vec3): Vec3 {
  return vec3(
    a[1] * b[2] - a[2] * b[1],
    a[2] * b[0] - a[0] * b[2],
    a[0] * b[1] - a[1] * b[0],
  );
}

export function magnitude(a: Vec3): number {
  return Math.sqrt(dot(a, a));
}

/** Normalize, or throw: a zero-length direction is always a construction bug. */
export function normalize(a: Vec3): Vec3 {
  const length = magnitude(a);
  if (!(length > 0)) throw new Error('cannot normalize a zero-length vector');
  return scale(a, 1 / length);
}
