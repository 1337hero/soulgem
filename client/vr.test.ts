import { expect, test } from 'bun:test'
import * as THREE from 'three'
import { rigPlacement, wrapLines } from './vr.ts'

test('the rig puts the viewer on the spot, facing her, wherever they stand in the play area', () => {
  const head = { x: 0.7, z: -1.2, yaw: 2.1 }
  const stand = { x: 3, z: 4 }
  const her = { x: 2, z: 3 }
  const placement = rigPlacement(head, stand, her)

  const rig = new THREE.Object3D()
  rig.position.set(placement.x, 0, placement.z)
  rig.rotation.y = placement.yaw
  const camera = new THREE.Object3D()
  camera.position.set(head.x, 1.7, head.z)
  camera.rotation.y = head.yaw
  rig.add(camera)
  rig.updateMatrixWorld(true)

  const position = camera.getWorldPosition(new THREE.Vector3())
  expect(position.x).toBeCloseTo(stand.x)
  expect(position.z).toBeCloseTo(stand.z)
  const forward = new THREE.Vector3(0, 0, -1).applyQuaternion(camera.getWorldQuaternion(new THREE.Quaternion()))
  const toHer = new THREE.Vector3(her.x - stand.x, 0, her.z - stand.z).normalize()
  expect(forward.dot(toHer)).toBeCloseTo(1)
})

test('captions wrap at the width limit and keep paragraph breaks', () => {
  expect(wrapLines('"hello there"\nI am sworn to you', line => line.length <= 9))
    .toEqual(['"hello', 'there"', 'I am', 'sworn to', 'you'])
})
