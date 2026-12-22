// Walkable floor of a built scene (scenes/<name>/<name>.json `navmesh`):
// triangles lying on the floor surface, cut out around furniture. Pure —
// no three.js — so it tests under bun. No pathfinding: callers only walk
// straight segments that `walkable` approves.

type Vec3 = [number, number, number]
export type Point = { x: number; y: number; z: number }
export type Navmesh = { verts: Vec3[]; tris: Vec3[]; areas: number[] }

const EPS = 1e-6  // shared edges count as inside both triangles

function triple(value: unknown): Vec3 {
  if (!Array.isArray(value) || value.length !== 3 || !value.every(n => typeof n === 'number' && Number.isFinite(n))) {
    throw new Error('expected [n, n, n]')
  }
  return [value[0], value[1], value[2]]
}

export function parseNavmesh(json: unknown): Navmesh {
  const row = json as { verts?: unknown; tris?: unknown } | null
  if (!row || !Array.isArray(row.verts) || !Array.isArray(row.tris)) throw new Error('navmesh needs verts + tris')
  const verts = row.verts.map(triple)
  const tris = row.tris.map(triple)
  for (const t of tris) if (t.some(i => !Number.isInteger(i) || i < 0 || i >= verts.length)) throw new Error('navmesh index out of range')
  const areas = tris.map(([a, b, c]) => {
    const [ax, , az] = verts[a], [bx, , bz] = verts[b], [cx, , cz] = verts[c]
    return Math.abs((bx - ax) * (cz - az) - (cx - ax) * (bz - az)) / 2
  })
  return { verts, tris, areas }
}

// floor height of triangle i at (x, z), or null when (x, z) is outside it in XZ
function heightIn(nav: Navmesh, i: number, x: number, z: number): number | null {
  const [a, b, c] = nav.tris[i]
  const [ax, ay, az] = nav.verts[a], [bx, by, bz] = nav.verts[b], [cx, cy, cz] = nav.verts[c]
  const det = (bz - cz) * (ax - cx) + (cx - bx) * (az - cz)
  if (Math.abs(det) < 1e-12) return null  // degenerate (vertical) triangle
  const u = ((bz - cz) * (x - cx) + (cx - bx) * (z - cz)) / det
  const v = ((cz - az) * (x - cx) + (ax - cx) * (z - cz)) / det
  const w = 1 - u - v
  if (u < -EPS || v < -EPS || w < -EPS) return null
  return u * ay + v * by + w * cy
}

const centroid = (nav: Navmesh, i: number): Point => {
  const [a, b, c] = nav.tris[i].map(k => nav.verts[k])
  return { x: (a[0] + b[0] + c[0]) / 3, y: (a[1] + b[1] + c[1]) / 3, z: (a[2] + b[2] + c[2]) / 3 }
}

/** Floor y under (x, z); with stacked floors, the one closest to yHint. */
export function floorAt(nav: Navmesh, x: number, z: number, yHint: number): number | null {
  // ponytail: linear scan (~800 tris, a few calls per frame); grid-bucket it if meshes grow 10x
  let best: number | null = null
  for (let i = 0; i < nav.tris.length; i++) {
    const y = heightIn(nav, i, x, z)
    if (y !== null && (best === null || Math.abs(y - yHint) < Math.abs(best - yHint))) best = y
  }
  return best
}

/** Area-weighted random point on a triangle near `near` (XZ radius) on the same floor (±yTol). */
export function randomPoint(nav: Navmesh, near: Point, radius: number, yTol: number,
                            rand: () => number = Math.random): Point | null {
  const pool: number[] = []
  let total = 0
  for (let i = 0; i < nav.tris.length; i++) {
    const c = centroid(nav, i)
    if (Math.hypot(c.x - near.x, c.z - near.z) > radius || Math.abs(c.y - near.y) > yTol) continue
    pool.push(i)
    total += nav.areas[i]
  }
  if (!pool.length || total <= 0) return null
  let pick = rand() * total
  const i = pool.find(k => (pick -= nav.areas[k]) <= 0) ?? pool[pool.length - 1]
  // uniform point in a triangle: fold the unit square onto it
  let r1 = rand(), r2 = rand()
  if (r1 + r2 > 1) { r1 = 1 - r1; r2 = 1 - r2 }
  const [a, b, c] = nav.tris[i].map(k => nav.verts[k])
  const at = (d: number) => a[d] + r1 * (b[d] - a[d]) + r2 * (c[d] - a[d])
  return { x: at(0), y: at(1), z: at(2) }
}

/** Every `step` along the straight segment is on the mesh, with no floor jump over yTol. */
export function walkable(nav: Navmesh, from: Point, to: Point, step = 0.2, yTol = 0.5): boolean {
  const n = Math.max(1, Math.ceil(Math.hypot(to.x - from.x, to.z - from.z) / step))
  let y = from.y
  for (let i = 0; i <= n; i++) {
    const f = i / n
    const next = floorAt(nav, from.x + (to.x - from.x) * f, from.z + (to.z - from.z) * f, y)
    if (next === null || Math.abs(next - y) > yTol) return false
    y = next
  }
  return true
}

/** Fallback spawn: centroid of the largest triangle on the lowest floor. */
export function lowestFloorCenter(nav: Navmesh, floorTol = 0.5): Point | null {
  const cs = nav.tris.map((_, i) => centroid(nav, i))
  const minY = Math.min(...cs.map(c => c.y))
  let best = -1
  for (let i = 0; i < cs.length; i++) {
    if (cs[i].y - minY <= floorTol && (best < 0 || nav.areas[i] > nav.areas[best])) best = i
  }
  return best < 0 ? null : cs[best]
}

/** Of 8 compass yaws (+z first), the one with the longest clear straight run
 * from `at` (capped at `reach`): a fallback spawn facing with room for the camera. */
export function openYaw(nav: Navmesh, at: Point, reach: number, step = 0.2): number {
  let best = 0, bestRun = -1
  for (let k = 0; k < 8; k++) {
    const yaw = k * Math.PI / 4
    let run = 0
    while (run < reach && walkable(nav, at, { x: at.x + Math.sin(yaw) * (run + step), y: at.y,
                                              z: at.z + Math.cos(yaw) * (run + step) }, step)) run += step
    if (run > bestRun + 1e-9) { best = yaw; bestRun = run }
  }
  return best
}
