import * as THREE from 'three'

type Profile = (z: number) => number
type Placement = { transform: THREE.Matrix4; tint: THREE.Color }
type Stamp = (
  shape: string,
  color: string,
  x: number,
  y: number,
  z: number,
  sx: number,
  sy: number,
  sz: number,
  yaw?: number,
  tilt?: number,
) => void

const TAU = Math.PI * 2
const bark = ['#78654f', '#675646', '#8b785f']
const crowns = [
  ['#607d4d', '#7f985a', '#a2af6a'],
  ['#526f55', '#749066', '#91a876'],
  ['#788652', '#a1a861', '#b4b370'],
]
const needles = ['#3c6051', '#52745e', '#65846a']

// Vertex tint gives even the shaded side a gradation from undergrowth to light.
function canopyGeometry(detail: number) {
  const geometry = new THREE.IcosahedronGeometry(1, detail)
  const points = geometry.getAttribute('position')
  const colors = []
  for (let i = 0; i < points.count; i++) {
    let x = points.getX(i),
      y = points.getY(i),
      z = points.getZ(i)
    const seed = 0.13 * Math.sin(x * 7 + z * 9) * Math.cos(y * 4) + 0.07 * Math.cos(y * 3.2 - z * 5.4)
    x *= 1 + seed
    z *= 1 + seed
    y += seed * 0.5
    points.setXYZ(i, x, y, z)
    const light = 0.82 + y * 0.12 + x * 0.028
    colors.push(light * 1.035, light, light * 0.95)
  }
  geometry.setAttribute('color', new THREE.Float32BufferAttribute(colors, 3))
  geometry.computeVertexNormals()
  return geometry
}

// Overlapping fans have uneven, downturned boughs and gaps between their tips.
function pineFan() {
  const coords: number[] = [],
    colors: number[] = []
  const rays = 8
  const rim: THREE.Vector3[] = []
  for (let i = 0; i < rays * 2; i++) {
    const a = (TAU * i) / (rays * 2)
    const tip = i % 2 === 0
    const r = (tip ? 1 : 0.66) + 0.09 * Math.sin(i * 1.64)
    rim.push(new THREE.Vector3(r * Math.cos(a), (tip ? 0 : 0.15) + 0.1 * Math.sin(3 * a), r * Math.sin(a)))
  }
  for (let i = 0; i < rim.length; i++) {
    const p = rim[i],
      q = rim[(i + 1) % rim.length]
    const middle = new THREE.Vector3(p.x * 0.48, 0.52 + 0.09 * Math.sin(i), p.z * 0.48)
    const next = new THREE.Vector3(q.x * 0.48, 0.52 + 0.09 * Math.sin((i + 1) % rim.length), q.z * 0.48)
    const apex = new THREE.Vector3(0.04, 1, -0.03)
    const bottom = new THREE.Vector3(0, -0.1, 0)
    for (const [a, b, c, k] of [
      [apex, next, middle, 1],
      [middle, next, q, 0.92],
      [middle, q, p, 0.92],
      [bottom, p, q, 0.74],
    ] as const) {
      for (const v of [a, b, c]) {
        coords.push(v.x, v.y, v.z)
        const tint = k * (0.93 + 0.07 * v.y)
        colors.push(tint, tint, tint)
      }
    }
  }
  const geo = new THREE.BufferGeometry()
  geo.setAttribute('position', new THREE.Float32BufferAttribute(coords, 3))
  geo.setAttribute('color', new THREE.Float32BufferAttribute(colors, 3))
  geo.computeVertexNormals()
  return geo
}

function bladeTuft() {
  const points: number[] = []
  for (let blade = 0; blade < 5; blade++) {
    const a = blade * 2.4,
      ca = Math.cos(a),
      sa = Math.sin(a)
    const width = 0.065 + 0.024 * Math.sin(4 * blade),
      height = 0.78 + 0.29 * Math.sin(7 * blade + 1)
    const root = new THREE.Vector3(0.08 * ca, 0, 0.08 * sa)
    const mid = root.clone().add(new THREE.Vector3(ca * 0.14, height * 0.65, sa * 0.14))
    const tip = root.clone().add(new THREE.Vector3(ca * 0.58 + 0.08, height, sa * 0.58))
    const across = new THREE.Vector3(-sa * width, 0, ca * width)
    const a0 = root.clone().sub(across),
      b0 = root.clone().add(across)
    const a1 = mid.clone().addScaledVector(across, -0.68),
      b1 = mid.clone().addScaledVector(across, 0.68)
    for (const v of [a0, b0, a1, b0, b1, a1, a1, b1, tip]) points.push(v.x, v.y, v.z)
  }
  const geometry = new THREE.BufferGeometry()
  geometry.setAttribute('position', new THREE.Float32BufferAttribute(points, 3))
  geometry.computeVertexNormals()
  return geometry
}

// A whole blossom is one stamp, with a cupped silhouette visible in grazing light.
function blossom() {
  const positions: number[] = [],
    colors: number[] = []
  for (let i = 0; i < 5; i++) {
    const a = (i * TAU) / 5,
      ca = Math.cos(a),
      sa = Math.sin(a)
    const petals = [
      [0, 0.35, 0, 0.73],
      [ca * 0.58 - sa * 0.34, 0.65, sa * 0.58 + ca * 0.34, 1],
      [ca * 1.1, 1.2, sa * 1.1, 1.0],
      [0, 0.35, 0, 0.73],
      [ca * 1.1, 1.2, sa * 1.1, 1.0],
      [ca * 0.58 + sa * 0.34, 0.65, sa * 0.58 - ca * 0.34, 0.96],
    ]
    for (const [x, y, z, t] of petals) {
      positions.push(x, y, z)
      colors.push(t, t * (0.88 + 0.12 * t), t * t)
    }
  }
  const g = new THREE.BufferGeometry()
  g.setAttribute('position', new THREE.Float32BufferAttribute(positions, 3))
  g.setAttribute('color', new THREE.Float32BufferAttribute(colors, 3))
  g.computeVertexNormals()
  return g
}

export function createGrove(
  groundHeight: (x: number, z: number) => number,
  riverX: Profile,
  riverWidth: Profile,
  trailX: Profile,
): THREE.Group {
  const group = new THREE.Group()
  group.name = 'valley-vegetation'
  let state = 17219
  const random = () => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0
    return state / 4294967296
  }
  const between = (a: number, b: number) => a + (b - a) * random()
  const pick = <T>(values: T[]) => values[Math.floor(random() * values.length)]
  const batches = new Map<string, Placement[]>()
  const dummy = new THREE.Object3D()
  const place: Stamp = (shape, color, x, y, z, sx, sy, sz, yaw = 0, tilt = 0) => {
    dummy.position.set(x, y, z)
    dummy.rotation.set(0, yaw, tilt, 'YXZ')
    dummy.scale.set(sx, sy, sz)
    dummy.updateMatrix()
    // Riverbank trees keep their fine silhouette; far trees and small
    // undergrowth use a lighter crown mesh.
    const lowDetailCrown = shape === 'canopy' && (sx < 0.85 || Math.abs(x) > 40 || Math.abs(z) > 60)
    append(lowDetailCrown ? 'brush' : shape, color, dummy.matrix)
  }
  function append(shape: string, color: string, transform: THREE.Matrix4) {
    let batch = batches.get(shape)
    if (!batch) {
      batch = []
      batches.set(shape, batch)
    }
    batch.push({ transform: transform.clone(), tint: new THREE.Color(color) })
  }
  const up = new THREE.Vector3(0, 1, 0)
  function limb(a: THREE.Vector3, b: THREE.Vector3, radius: number, color: string) {
    const dir = b.clone().sub(a)
    dummy.position.copy(a).lerp(b, 0.5)
    dummy.quaternion.setFromUnitVectors(up, dir.clone().normalize())
    dummy.scale.set(radius, dir.length(), radius)
    dummy.updateMatrix()
    append('wood', color, dummy.matrix)
  }
  function broadleaf(x: number, z: number, h: number, willow = false) {
    const y = groundHeight(x, z),
      foot = new THREE.Vector3(x, y - 0.08, z)
    const wood = pick(bark),
      palette = willow ? ['#739158', '#93a65f', '#aabb73'] : pick(crowns)
    const lean = Math.sin(x * 1.93 + z * 0.26) * (willow ? 0.17 : 0.13) * h
    const low = new THREE.Vector3(x + lean * 0.5, y + h * 0.18, z + 0.035 * h)
    const fork = new THREE.Vector3(x + lean, y + h * (willow ? 0.32 : 0.37), z - lean * 0.42)
    limb(foot, low, h * (willow ? 0.057 : 0.045), wood)
    limb(low, fork, h * (willow ? 0.048 : 0.038), wood)
    const arms = willow ? 7 : 5,
      initial = random() * TAU
    for (let r = 0; r < 4; r++) {
      const a = initial + (r * TAU) / 4 + 0.32 * Math.sin(r)
      const xroot = x + h * 0.14 * Math.cos(a),
        zroot = z + h * 0.14 * Math.sin(a)
      const toe = new THREE.Vector3(xroot, groundHeight(xroot, zroot) - 0.07, zroot)
      const ankle = new THREE.Vector3(x + 0.027 * h * Math.cos(a), y + h * 0.045, z + 0.027 * h * Math.sin(a))
      limb(toe, ankle, h * 0.022, wood)
    }
    for (let i = 0; i < arms; i++) {
      const a = initial + (i * TAU) / arms + between(-0.25, 0.25)
      const reach = between(0.18, 0.38) * h * (willow ? 1.14 : 1)
      const end = new THREE.Vector3(
        fork.x + Math.cos(a) * reach,
        y + between(0.53, 0.84) * h,
        fork.z + Math.sin(a) * reach,
      )
      const joint = fork.clone().lerp(end, 0.56)
      joint.x += Math.sin(a) * 0.055 * h
      joint.y -= h * 0.045
      const start = i === 0 ? low : fork
      limb(start, joint, h * (i === 0 ? 0.033 : 0.023), wood)
      limb(joint, end, h * 0.017, wood)
      const width = between(0.16, 0.245) * h
      place('canopy', palette[i % 2], end.x, end.y, end.z, width * 1.24, h * 0.1, width * 0.9, a)
      place(
        'canopy',
        palette[(i + 1) % 3],
        end.x + 0.27 * width,
        end.y + 0.08 * h,
        end.z - 0.21 * width,
        width * 0.8,
        h * 0.12,
        width * 0.72,
        a + 0.8,
      )
      if (!willow) {
        const rim = end
          .clone()
          .add(new THREE.Vector3(Math.cos(a) * 0.1 * h, 0.055 * h, Math.sin(a) * 0.1 * h))
        const sprig = new THREE.Vector3(
          end.x + Math.sin(a) * width,
          end.y - 0.015 * h,
          end.z + Math.cos(a) * width,
        )
        limb(joint, sprig, h * 0.011, wood)
        place(
          'canopy',
          palette[(i + 2) % 3],
          sprig.x,
          sprig.y + 0.035 * h,
          sprig.z,
          width * 0.59,
          h * 0.095,
          width * 0.42,
          a + 0.59,
        )
        place(
          'canopy',
          palette[(i + 1) % 3],
          rim.x,
          rim.y + 0.025 * h,
          rim.z,
          width * 0.52,
          h * 0.085,
          width * 0.58,
          a - 0.45,
        )
      }
      if (willow) {
        for (let j = 0; j < 4; j++) {
          const t = a + between(-0.8, 0.8)
          const rx = end.x + Math.cos(t) * width * 0.78,
            rz = end.z + Math.sin(t) * width * 0.78
          place(
            'canopy',
            palette[j % 3],
            rx,
            end.y - h * between(0.085, 0.18),
            rz,
            h * between(0.035, 0.066),
            h * between(0.2, 0.32),
            h * 0.058,
            t,
            between(-0.15, 0.15),
          )
        }
      }
    }
    place(
      'canopy',
      palette[2],
      fork.x + lean * 0.4,
      y + h * 0.85,
      fork.z,
      h * 0.2,
      h * 0.12,
      h * 0.18,
      initial,
    )
  }
  function fir(x: number, z: number, h: number) {
    const y = groundHeight(x, z),
      phase = random() * TAU,
      width = between(0.17, 0.245) * h
    const lean = Math.sin(x * 1.73 + z) * 0.06 * h
    const foot = new THREE.Vector3(x, y - 0.045, z)
    const top = new THREE.Vector3(x + lean, y + h * 0.96, z)
    const wood = pick(bark)
    limb(foot, top, 0.023 * h, wood)
    // Two overlapping inner sprays connect the lateral fans around the leader.
    // Their jagged edges stay inside the reach of the longer outer boughs.
    place('fir', needles[0], x + lean * 0.27, y + h * 0.18, z, width * 0.78, h * 0.5, width * 0.76, phase)
    place(
      'fir',
      needles[1],
      x + lean * 0.56,
      y + h * 0.41,
      z,
      width * 0.54,
      h * 0.42,
      width * 0.51,
      phase + 1.23,
    )
    const near = Math.abs(x) < 40 && Math.abs(z) < 62
    // Irregular fans sprout around a rising leader; their asymmetric reach lets
    // gaps and exposed wood break up the skyline.
    const count = near ? 12 : 7
    for (let i = 0; i < count; i++) {
      const level = i / (count - 1),
        angle = phase + i * 2.39
      const w = width * (1 - level * 0.87)
      const lift = h * (0.25 + level * 0.65 + 0.035 * Math.sin(i * 5 + phase))
      const reach = w * (0.62 + 0.16 * Math.sin(i * 1.8))
      const anchor = new THREE.Vector3(x + (lean * lift) / h, y + lift, z)
      const end = anchor
        .clone()
        .add(new THREE.Vector3(Math.cos(angle) * reach, -w * 0.15, Math.sin(angle) * reach))
      if (near && level < 0.7) limb(anchor, end, h * (0.013 - level * 0.009), wood)
      place(
        'fir',
        needles[Math.min(2, Math.floor(level * 2.7))],
        end.x,
        end.y,
        end.z,
        w * 0.77,
        h * (0.14 - level * 0.055),
        w * 0.72,
        angle + i * 1.9,
      )
    }
    place('fir', needles[2], top.x, top.y - h * 0.08, top.z, width * 0.21, h * 0.13, width * 0.21, phase)
  }
  const clearTrail = (x: number, z: number, r: number) => Math.abs(x - trailX(z)) > r
  function treeAllowed(x: number, z: number) {
    const shore = Math.abs(x - riverX(z)) - riverWidth(z)
    if (shore < 2.3 || !clearTrail(x, z, 5)) return false
    // The near side remains open meadow where the camera looks across the water.
    if (x < riverX(z) && z > -43 && z < 60 && x > -48) return false
    return true
  }
  const trunks: { x: number; z: number }[] = []
  function freshTrunk(x: number, z: number, space: number) {
    if (trunks.some((p) => (p.x - x) ** 2 + (p.z - z) ** 2 < space ** 2)) return false
    trunks.push({ x, z })
    return true
  }
  const willowX = trailX(2) + 5.8
  broadleaf(willowX, 0, 6.1, true)
  trunks.push({ x: willowX, z: 0 })
  // A wind-bent pair of riverside trees landmarks the pebble crossing.
  for (const [offset, z, height] of [
    [7.8, -22.5, 5.1],
    [9.7, -21, 3.4],
  ]) {
    const x = trailX(z) + offset
    broadleaf(x, z, height)
    trunks.push({ x, z })
  }
  // Trees follow groves and clearings. Their distributions differ by elevation and river reach.
  for (let grove = 0; grove < 72; grove++) {
    const z = between(-93, 86),
      side = random() < 0.62 ? 1 : -1
    const x = riverX(z) + side * (riverWidth(z) + between(4, 64))
    const conifers = z < -30 || random() < 0.44
    for (let j = 0; j < 7; j++) {
      const tx = x + between(-6, 6),
        tz = z + between(-8, 8)
      if (Math.abs(tx) > 76 || Math.abs(tz) > 94 || !treeAllowed(tx, tz) || !freshTrunk(tx, tz, 2.95))
        continue
      const h = between(3.4, 7.9) * (Math.abs(tx) > 44 ? 1.12 : 1)
      if (conifers ? random() < 0.89 : random() < 0.14) fir(tx, tz, h)
      else broadleaf(tx, tz, h)
    }
  }

  // Low brush fills the transition from tall forest to open shore. Close
  // to the path it stays below eye height so the moving residents read clearly.
  for (let c = 0; c < 200; c++) {
    const z = between(-69, 67),
      side = random() < 0.55 ? 1 : -1
    const x = riverX(z) + side * (riverWidth(z) + between(1.8, 31))
    if (!clearTrail(x, z, 2.9)) continue
    const h = between(0.34, 1.05),
      spread = h * between(1.4, 2.4)
    const palette = pick(crowns)
    for (let j = 0; j < 5; j++) {
      const px = x + between(-spread, spread),
        pz = z + between(-0.6 * spread, 0.6 * spread)
      if (Math.abs(px - riverX(pz)) - riverWidth(pz) < 1.15 || !clearTrail(px, pz, 2.25)) continue
      const base = groundHeight(px, pz),
        size = between(0.4, 0.76) * h
      place(
        'canopy',
        palette[j % 2],
        px,
        base + size * 0.56,
        pz,
        size,
        0.79 * size,
        size * 0.88,
        random() * TAU,
      )
    }
  }

  // Grass occurs in broken patches, with straw-gold sedges towards the wetlands.
  for (let c = 0; c < 860; c++) {
    const z = between(-76, 72),
      side = random() < 0.5 ? -1 : 1
    const x = riverX(z) + side * (riverWidth(z) + between(0.2, 27))
    const reedPatch = z > 18 && Math.abs(x - riverX(z)) - riverWidth(z) < 3.7
    const color = reedPatch
      ? pick(['#a8a065', '#a0955e', '#919952'])
      : pick(['#9ea65c', '#899753', '#a8ac6e', '#a0a859', '#859154'])
    for (let j = 0; j < (reedPatch ? 9 : 5); j++) {
      const px = x + between(-0.78, 0.78),
        pz = z + between(-0.72, 0.72)
      if (Math.abs(px - riverX(pz)) < riverWidth(pz) - 0.1 || !clearTrail(px, pz, 0.82)) continue
      const y = groundHeight(px, pz),
        h = reedPatch ? between(0.55, 1.18) : between(0.16, 0.43)
      place('grass', color, px, y - 0.015, pz, h * 1.17, h, h * 1.17, random() * TAU)
      if (reedPatch && j % 3 === 0) {
        place('wood', '#87905b', px, y + h * 0.67, pz, 0.018, h * 1.34, 0.018)
        place('bud', '#795b3f', px, y + h * 1.36, pz, 0.042, 0.115, 0.042)
      }
    }
  }
  // Small groups of bright flowers punctuate otherwise quiet river clearings.
  for (let c = 0; c < 120; c++) {
    const z = between(-54, 57),
      x = riverX(z) + (random() < 0.85 ? 1 : -1) * (riverWidth(z) + between(1.3, 8))
    const tint = pick(['#f6e3a6', '#f2dc88', '#d4bdcf', '#f0e9ce'])
    for (let i = 0; i < 9; i++) {
      const px = x + between(-0.85, 0.85),
        pz = z + between(-0.85, 0.85)
      if (!clearTrail(px, pz, 0.75) || Math.abs(px - riverX(pz)) < riverWidth(pz) + 0.5) continue
      const h = between(0.13, 0.31),
        y = groundHeight(px, pz)
      place('wood', '#819254', px, y + h / 2, pz, 0.014, h, 0.014)
      place('flower', tint, px, y + h, pz, 0.072, 0.039, 0.068, random() * TAU)
      place('grass', '#789156', px, y, pz, h * 0.8, h * 0.62, h * 0.8, px * 0.66 + pz)
    }
  }
  // Evening primrose spikes grow in irregular patches at the shoal.
  for (const [side, z0] of [
    [-1, -21.8],
    [1, -16.5],
    [1, -24.7],
    [1, -12.4],
    [-1, -14.2],
  ]) {
    for (let i = 0; i < 26; i++) {
      const z = z0 + between(-1.0, 1.0),
        x = trailX(z) + side * between(2.2, 3.8)
      const y = groundHeight(x, z),
        h = between(0.31, 0.7),
        a = random() * TAU
      place('wood', '#738450', x, y + h / 2, z, 0.016, h, 0.016)
      place('grass', '#819648', x, y, z, h * 1.04, h * 0.8, h * 1.04, a)
      for (let k = 0; k < 3; k++) {
        const phase = a + k * 2.4
        place(
          'flower',
          k === 2 ? '#ffcc65' : '#eaa849',
          x + Math.cos(phase) * 0.045,
          y + h * (0.6 + k * 0.2),
          z + Math.sin(phase) * 0.045,
          0.082,
          0.05,
          0.083,
          phase,
        )
      }
    }
  }
  const shapes: Record<string, THREE.BufferGeometry> = {
    wood: new THREE.CylinderGeometry(0.67, 1, 1, 6, 1, true),
    canopy: canopyGeometry(1),
    brush: canopyGeometry(0),
    fir: pineFan(),
    grass: bladeTuft(),
    bud: new THREE.OctahedronGeometry(1),
    flower: blossom(),
  }
  const plain = new THREE.MeshStandardMaterial({ roughness: 0.96, flatShading: true })
  const leaves = new THREE.MeshStandardMaterial({ roughness: 0.94, flatShading: true, vertexColors: true })
  const grass = new THREE.MeshStandardMaterial({ roughness: 1, side: THREE.DoubleSide })
  const petals = new THREE.MeshStandardMaterial({ roughness: 1, side: THREE.DoubleSide, vertexColors: true })
  for (const [key, instances] of batches) {
    const foliage = key === 'canopy' || key === 'brush' || key === 'fir'
    const mesh = new THREE.InstancedMesh(
      shapes[key],
      key === 'flower' ? petals : key === 'grass' ? grass : foliage ? leaves : plain,
      instances.length,
    )
    mesh.name = 'grove-' + key
    mesh.receiveShadow = true
    mesh.castShadow = key === 'wood' || foliage
    for (let i = 0; i < instances.length; i++) {
      mesh.setMatrixAt(i, instances[i].transform)
      mesh.setColorAt(i, instances[i].tint)
    }
    mesh.computeBoundingSphere()
    group.add(mesh)
  }
  return group
}
