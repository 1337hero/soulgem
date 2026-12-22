import * as THREE from 'three'

const CONVERSATION_DISTANCE = 1.4
const PERSONAL_SPACE = 0.8
const VOID_COLOR = 0x1b1d26
const CAPTION = { width: 1024, height: 512, font: 42, lineHeight: 56, padding: 36, metres: 0.7 }
const CAPTION_LINES = Math.floor((CAPTION.height - 2 * CAPTION.padding) / CAPTION.lineHeight)

export type FloorPoint = { x: number, z: number }

export function rigPlacement(head: FloorPoint & { yaw: number }, stand: FloorPoint, lookAt: FloorPoint) {
  const yaw = Math.atan2(stand.x - lookAt.x, stand.z - lookAt.z) - head.yaw
  const cos = Math.cos(yaw), sin = Math.sin(yaw)
  return {
    x: stand.x - (head.x * cos + head.z * sin),
    z: stand.z - (head.z * cos - head.x * sin),
    yaw,
  }
}

export function wrapLines(text: string, fits: (line: string) => boolean) {
  const lines: string[] = []
  for (const paragraph of text.split('\n')) {
    let line = ''
    for (const word of paragraph.split(/\s+/).filter(Boolean)) {
      const longer = line ? `${line} ${word}` : word
      if (line && !fits(longer)) {
        lines.push(line)
        line = word
      } else line = longer
    }
    if (line) lines.push(line)
  }
  return lines
}

function createCaptionPanel() {
  const canvas = document.createElement('canvas')
  canvas.width = CAPTION.width
  canvas.height = CAPTION.height
  const context = canvas.getContext('2d')
  if (!context) throw new Error('caption canvas unavailable')
  const texture = new THREE.CanvasTexture(canvas)
  texture.colorSpace = THREE.SRGBColorSpace
  const mesh = new THREE.Mesh(
    new THREE.PlaneGeometry(CAPTION.metres, CAPTION.metres * CAPTION.height / CAPTION.width),
    new THREE.MeshBasicMaterial({ map: texture, transparent: true, toneMapped: false }))
  mesh.visible = false
  let shown = ''
  return {
    mesh,
    setText(text: string) {
      mesh.visible = text !== ''
      if (text === shown) return
      shown = text
      context.clearRect(0, 0, canvas.width, canvas.height)
      context.fillStyle = 'rgba(16, 17, 23, 0.78)'
      context.beginPath()
      context.roundRect(0, 0, canvas.width, canvas.height, 32)
      context.fill()
      context.font = `${CAPTION.font}px system-ui, sans-serif`
      context.fillStyle = '#e8e4d8'
      context.textBaseline = 'top'
      const maxWidth = canvas.width - 2 * CAPTION.padding
      wrapLines(text, line => context.measureText(line).width <= maxWidth)
        .slice(-CAPTION_LINES)
        .forEach((line, i) => context.fillText(line, CAPTION.padding, CAPTION.padding + i * CAPTION.lineHeight))
      texture.needsUpdate = true
    },
  }
}

type Options = {
  renderer: THREE.WebGLRenderer
  scene: THREE.Scene
  camera: THREE.PerspectiveCamera
  onStart: () => void
  onEnd: () => void
  onTalkStart: () => void
  onTalkStop: () => void
}

export function createVR({ renderer, scene, camera, onStart, onEnd, onTalkStart, onTalkStop }: Options) {
  const { xr } = renderer
  xr.enabled = true
  const rig = new THREE.Group()
  rig.add(camera)
  scene.add(rig)

  const props = new THREE.Group()
  const caption = createCaptionPanel()
  const grid = new THREE.GridHelper(10, 20, 0x4a4e60, 0x2c2f3b)
  props.add(caption.mesh, grid)
  props.visible = false
  scene.add(props)

  for (const index of [0, 1]) {
    const controller = xr.getController(index)
    controller.addEventListener('selectstart', onTalkStart)
    controller.addEventListener('selectend', onTalkStop)
    const grip = xr.getControllerGrip(index)
    grip.add(new THREE.Mesh(new THREE.CapsuleGeometry(0.015, 0.08), new THREE.MeshStandardMaterial({ color: 0x7a4a52 })))
    rig.add(controller, grip)
  }

  let entering = false
  let placed = false
  let desktopFov = camera.fov
  let desktopBackground = scene.background
  const viewer = new THREE.Vector3()
  const closest = new THREE.Vector3()
  const headTurn = new THREE.Euler(0, 0, 0, 'YXZ')
  const headRotation = new THREE.Quaternion()

  xr.addEventListener('sessionstart', () => {
    placed = false
    desktopFov = camera.fov
    desktopBackground = scene.background
    scene.background ??= new THREE.Color(VOID_COLOR)
    props.visible = true
    onStart()
  })
  xr.addEventListener('sessionend', () => {
    onTalkStop()
    props.visible = false
    scene.background = desktopBackground
    rig.position.set(0, 0, 0)
    rig.rotation.set(0, 0, 0)
    camera.fov = desktopFov
    camera.updateProjectionMatrix()
    onEnd()
  })

  function placeViewer(body: THREE.Object3D) {
    const space = xr.getReferenceSpace()
    const pose = space && xr.getFrame()?.getViewerPose(space)
    if (!pose) return
    const { position, orientation } = pose.transform
    headTurn.setFromQuaternion(headRotation.set(orientation.x, orientation.y, orientation.z, orientation.w))
    const facing = body.rotation.y
    const stand = {
      x: body.position.x + Math.sin(facing) * CONVERSATION_DISTANCE,
      z: body.position.z + Math.cos(facing) * CONVERSATION_DISTANCE,
    }
    const target = rigPlacement({ x: position.x, z: position.z, yaw: headTurn.y }, stand, body.position)
    rig.position.set(target.x, body.position.y, target.z)
    rig.rotation.y = target.yaw
    placed = true
  }

  return {
    get presenting() { return xr.isPresenting },
    supported: async () => await navigator.xr?.isSessionSupported('immersive-vr') ?? false,
    async toggle() {
      const active = xr.getSession()
      if (active) return active.end()
      if (entering) return
      entering = true
      try {
        const session = await navigator.xr?.requestSession('immersive-vr', { requiredFeatures: ['local-floor'] })
        if (session) await xr.setSession(session)
      } finally {
        entering = false
      }
    },
    recenter() { placed = false },
    viewerPosition: () => camera.getWorldPosition(viewer),
    blocksPath(from: THREE.Vector3, to: THREE.Vector3) {
      if (!xr.isPresenting) return false
      camera.getWorldPosition(viewer).setY(from.y)
      new THREE.Line3(from, to).closestPointToPoint(viewer, true, closest)
      return closest.setY(from.y).distanceTo(viewer) < PERSONAL_SPACE
    },
    update(body: THREE.Object3D, text: string, inRoom: boolean) {
      if (!placed) placeViewer(body)
      camera.getWorldPosition(viewer)
      const towardViewer = Math.atan2(viewer.x - body.position.x, viewer.z - body.position.z)
      caption.setText(text)
      caption.mesh.position.set(
        body.position.x + Math.cos(towardViewer) * 0.65,
        body.position.y + 1.35,
        body.position.z - Math.sin(towardViewer) * 0.65)
      caption.mesh.lookAt(viewer)
      grid.visible = !inRoom
      grid.position.copy(body.position).setX(0).setZ(0)
    },
  }
}
