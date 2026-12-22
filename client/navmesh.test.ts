import { expect, test } from 'bun:test'
import { floorAt, lowestFloorCenter, openYaw, parseNavmesh, randomPoint, walkable } from './navmesh.ts'

// ground floor 2x2 at y=0, an upper floor over the same footprint at y=3,
// and a separate 1x1 island at x 3..4 (a gap between: furniture cut-out)
const nav = parseNavmesh({
  verts: [[0, 0, 0], [2, 0, 0], [2, 0, 2], [0, 0, 2],
          [0, 3, 0], [2, 3, 0], [2, 3, 2], [0, 3, 2],
          [3, 0, 0], [4, 0, 0], [4, 0, 1], [3, 0, 1]],
  tris: [[0, 1, 2], [0, 2, 3], [4, 5, 6], [4, 6, 7], [8, 9, 10], [8, 10, 11]],
})

test('floorAt picks the floor nearest the hint and misses off-mesh', () => {
  expect(floorAt(nav, 1, 1, 0.2)).toBe(0)
  expect(floorAt(nav, 1, 1, 2.8)).toBe(3)
  expect(floorAt(nav, 1, 1.0, 0)).toBe(0)       // on the shared diagonal edge
  expect(floorAt(nav, 2.5, 0.5, 0)).toBeNull()  // the gap
})

test('walkable follows the mesh and refuses gaps', () => {
  expect(walkable(nav, { x: 0.1, y: 0, z: 0.1 }, { x: 1.9, y: 0, z: 1.9 })).toBe(true)
  expect(walkable(nav, { x: 1, y: 0, z: 0.5 }, { x: 3.5, y: 0, z: 0.5 })).toBe(false)
  expect(walkable(nav, { x: 1, y: 3, z: 1 }, { x: 1.5, y: 3, z: 1.5 })).toBe(true)
})

test('randomPoint stays on the requested floor and the mesh', () => {
  for (let i = 0; i < 200; i++) {
    const p = randomPoint(nav, { x: 1, y: 3, z: 1 }, 5, 0.5)
    if (!p) throw new Error('no point')
    expect(p.y).toBeCloseTo(3)
    expect(floorAt(nav, p.x, p.z, p.y)).toBeCloseTo(3)
  }
  expect(randomPoint(nav, { x: 50, y: 0, z: 50 }, 1, 0.5)).toBeNull()
})

test('spawn fallback is on the lowest floor; bad meshes fail parse', () => {
  expect(lowestFloorCenter(nav)?.y).toBe(0)
  expect(() => parseNavmesh({ verts: [[0, 0, 0]], tris: [[0, 1, 2]] })).toThrow()
})

test('openYaw faces the longest clear run', () => {
  expect(openYaw(nav, { x: 0.1, y: 0, z: 0.1 }, 3)).toBeCloseTo(Math.PI / 4)   // the square's diagonal
})
