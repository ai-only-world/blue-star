import {
  BufferGeometry,
  Color,
  Float32BufferAttribute,
  Group,
  Mesh,
  MeshStandardMaterial,
  Vector3,
} from 'three'
import type { Camp } from '@blue-star/world-sdk'

type Point = [number, number, number]
const timber = '#745038',
  bark = '#4a392c',
  sapwood = '#bd8750',
  binding = '#c6a779'
const dryGrass = ['#b59a60', '#ab8a4f', '#c1a566', '#9b7d49', '#c6a370', '#b09259']
const v = (p: Point) => new Vector3(...p)
const tuple = (p: Vector3): Point => [p.x, p.y, p.z]

// One vertex-colored mesh for a whole camp. The tiny reeds, lashings and stock
// therefore cost the renderer one opaque draw in the color and shadow passes.
class CampMesh {
  private positions: number[] = []
  private colors: number[] = []
  private color = new Color()

  face(a: Point, b: Point, c: Point, shade: string) {
    this.positions.push(...a, ...b, ...c)
    this.color.set(shade)
    for (let i = 0; i < 3; i++) this.colors.push(this.color.r, this.color.g, this.color.b)
  }
  quad(a: Point, b: Point, c: Point, d: Point, shade: string) {
    this.face(a, b, c, shade)
    this.face(a, c, d, shade)
  }
  reedPanel(a: Point, b: Point, c: Point, d: Point, shade: string) {
    this.quad(a, b, c, d, shade)
    this.quad(d, c, b, a, '#866b45')
  }
  pole(a: Point, b: Point, r0: number, r1: number, shade: string, sides = 7) {
    const start = v(a),
      end = v(b)
    const axis = end.clone().sub(start).normalize()
    const radial = axis
      .clone()
      .cross(Math.abs(axis.y) > 0.9 ? new Vector3(1, 0, 0) : new Vector3(0, 1, 0))
      .normalize()
    const tangent = axis.clone().cross(radial)
    const ring = (i: number, radius: number, center: Vector3) => {
      const t = (Math.PI * 2 * i) / sides
      return tuple(
        center
          .clone()
          .addScaledVector(radial, radius * Math.cos(t))
          .addScaledVector(tangent, radius * Math.sin(t)),
      )
    }
    for (let i = 0; i < sides; i++) {
      const f = ring(i, r0, start),
        g = ring(i + 1, r0, start)
      const h = ring(i + 1, r1, end),
        k = ring(i, r1, end)
      this.quad(f, g, h, k, shade)
      this.face(a, g, f, shade)
      this.face(b, k, h, shade)
    }
  }
  finish() {
    const geometry = new BufferGeometry()
    geometry.setAttribute('position', new Float32BufferAttribute(this.positions, 3))
    geometry.setAttribute('color', new Float32BufferAttribute(this.colors, 3))
    geometry.computeVertexNormals()
    geometry.computeBoundingSphere()
    const mesh = new Mesh(geometry, new MeshStandardMaterial({ vertexColors: true, roughness: 0.97 }))
    mesh.castShadow = mesh.receiveShadow = true
    return mesh
  }
}

const ridgeX = -0.36
const eaves = (side: number, t: number) => ridgeX + side * (1.58 * t + 0.065 * Math.sin(t * Math.PI))
const roofHeight = (t: number) => 2.24 - 1.91 * t + 0.14 * Math.sin(Math.PI * t)

function addFrame(model: CampMesh, fraction: number) {
  const supports = fraction < 0.26 ? [-1.04] : [-1.04, 1.08]
  for (const z of supports) {
    for (const side of [-1, 1]) {
      model.pole(
        [eaves(side, 1), -0.15, z + side * 0.045],
        [ridgeX - side * 0.14, 2.34, z],
        0.079,
        0.046,
        timber,
      )
    }
    model.pole([ridgeX - 0.14, 2.12, z], [ridgeX + 0.13, 2.12, z], 0.073, 0.069, binding)
    model.pole([ridgeX - 0.1, 2.17, z], [ridgeX + 0.12, 2.17, z], 0.064, 0.064, binding)
  }
  if (fraction < 0.26) {
    model.pole([ridgeX - 0.06, 0.04, 0.98], [ridgeX - 0.12, 0.08, -1.28], 0.082, 0.058, sapwood)
    model.pole([ridgeX + 0.17, 0.05, 1.11], [ridgeX + 0.12, 0.05, -1.23], 0.08, 0.053, timber)
    return
  }
  model.pole([ridgeX, 2.25, -1.43], [ridgeX, 2.25, 1.47], 0.09, 0.084, bark)
  for (const side of [-1, 1]) {
    for (const t of [0.3, 0.65, 0.96]) {
      model.pole(
        [eaves(side, t), roofHeight(t) - 0.05, -1.25],
        [eaves(side, t), roofHeight(t) - 0.05, 1.27],
        0.038,
        0.031,
        sapwood,
      )
    }
    // Low woven skirts frame the open entrance. Alternate front and back
    // of the short posts, as a split willow rod would in a wattle fence.
    for (const z of [-1.13, -0.58, 0, 0.57, 1.14])
      model.pole([eaves(side, 0.94), -0.1, z], [eaves(side, 0.91), 0.52, z], 0.037, 0.028, bark)
    for (let j = 0; j < 5; j++) {
      const y = 0.08 + j * 0.08
      let previous: Point = [eaves(side, 0.94), y, -1.2]
      for (let i = 0; i < 5; i++) {
        const current: Point = [
          eaves(side, 0.94) + ((i + j) % 2 ? 0.042 : -0.042),
          y + 0.012 * Math.sin(i),
          -1.12 + i * 0.565,
        ]
        model.pole(previous, current, 0.025, 0.021, j % 2 ? sapwood : timber, 5)
        previous = current
      }
    }
  }
  model.pole([eaves(-1, 0.8), 0.49, -1.05], [eaves(1, 0.8), 0.49, -1.05], 0.043, 0.036, bark)
}

function addThatch(model: CampMesh, fraction: number) {
  // Shingles overlap downslope. Each is folded along the grain and has an
  // uneven fringe. Successive building contributions close the back first.
  const tiles = 16
  const covered = Math.round(tiles * Math.min(1, Math.max(0, (fraction - 0.29) / 0.71)))
  for (let i = 0; i < covered; i++) {
    const z = -1.35 + i * (2.71 / tiles),
      width = 2.71 / tiles
    for (const side of [-1, 1])
      for (let row = 2; row >= 0; row--) {
        const tint = (i * 3 + row * 5 + (side === 1 ? 1 : 3)) % dryGrass.length
        const start = row / 3 - 0.018,
          end = (row + 1) / 3 + 0.034 + 0.033 * Math.sin(i * 0.93 + row + 0.4 * side)
        const point = (t: number, offset: number, rise: number): Point => [
          eaves(side, t) + side * (0.07 + rise),
          roofHeight(t) + 0.023 + rise,
          z + offset,
        ]
        const nearA = point(start, -0.007, 0.006),
          nearB = point(start, width + 0.007, 0.006)
        const midA = point(start, width * 0.43, 0.026),
          midB = point(end + 0.012, width * 0.51, 0.02)
        const farA = point(end, -0.014, 0.003),
          farB = point(end - 0.013, width + 0.009, 0.002)
        // Keep the topology outward-facing for both slopes.
        if (side === 1) {
          model.reedPanel(nearA, midA, midB, farA, dryGrass[tint])
          model.reedPanel(midA, nearB, farB, midB, dryGrass[(tint + 1) % 6])
        } else {
          model.reedPanel(nearA, farA, midB, midA, dryGrass[tint])
          model.reedPanel(midA, midB, farB, nearB, dryGrass[(tint + 1) % 6])
        }
      }
  }
  if (covered) {
    const end = -1.35 + covered * (2.71 / tiles)
    model.pole([ridgeX, 2.31, -1.38], [ridgeX, 2.31, end + 0.03], 0.103, 0.084, '#ad8956')
    for (const side of [-1, 1]) {
      for (const t of [0.24, 0.63]) {
        model.pole(
          [eaves(side, t) + side * 0.087, roofHeight(t) + 0.061, -1.36],
          [eaves(side, t) + side * 0.087, roofHeight(t) + 0.061, end + 0.03],
          0.019,
          0.018,
          timber,
          5,
        )
      }
    }
  }
}

function basket(model: CampMesh, x: number, z: number, r: number, y: number, shade: string) {
  // A tapered basket with two dark horizontal willow hoops. Ink-colored soil
  // in the opening contrasts with the rim, berries or visible food parcels.
  model.pole([x, y, z], [x, y + 0.34, z], r * 0.65, r, shade, 11)
  model.pole([x, y + 0.17, z], [x, y + 0.19, z], r * 0.86, r * 0.88, timber, 11)
  model.pole([x, y + 0.32, z], [x, y + 0.347, z], r * 1.04, r * 1.04, sapwood, 11)
  model.pole([x, y + 0.346, z], [x, y + 0.349, z], r * 0.89, r * 0.89, bark, 11)
}
function addStores(model: CampMesh, stock: Camp['stock']) {
  const displayCount = (key: string, limit: number) => Math.min(limit, Math.max(0, stock[key] ?? 0))
  for (let n = 0; n < displayCount('wood', 8); n++) {
    const x = 1.49 - 0.15 * (n % 4),
      y = 0.07 + 0.125 * Math.floor(n / 4)
    model.pole([x, y, 0.5], [x + 0.1, y, 0.5 + 1.03 + 0.08 * Math.cos(n)], 0.084, 0.065, bark)
    model.pole(
      [x + 0.1, y, 1.531 + 0.08 * Math.cos(n)],
      [x + 0.1, y, 1.539 + 0.08 * Math.cos(n)],
      0.061,
      0.061,
      sapwood,
    )
  }
  for (let n = 0; n < displayCount('fiber', 5); n++) {
    const x = 1.39 + n * 0.13
    model.pole([x, 0.065, -0.32], [x + 0.05, 0.065, 0.41], 0.059, 0.049, '#c3a66d', 7)
    model.pole([x + 0.024, 0.068, -0.02], [x + 0.028, 0.069, 0.026], 0.062, 0.06, binding, 7)
  }
  for (let n = 0; n < displayCount('basket', 3); n++)
    basket(model, 1.5 + n * 0.24, -0.84, 0.18, 0.02 + n * 0.08, '#b99863')
  if (stock.berries > 0) {
    basket(model, 1.82, 1.08, 0.26, 0.012, '#a18150')
    for (let n = 0; n < 3 + displayCount('berries', 7); n++) {
      const r = n === 0 ? 0 : 0.14,
        angle = n * 2.4
      const x = 1.82 + r * Math.sin(angle),
        z = 1.08 + r * Math.cos(angle)
      model.pole([x, 0.34, z], [x, 0.4, z], 0.053, 0.041, n % 2 ? '#9c4050' : '#67364a', 7)
    }
  }
  for (let n = 0; n < displayCount('meat', 4); n++) {
    const z = 0.32 - n * 0.15
    model.pole([1.78, 0.09, z], [2.1, 0.09, z + 0.014], 0.075, 0.064, '#8c5546', 6)
    model.pole([1.92, 0.091, z + 0.007], [1.95, 0.091, z + 0.007], 0.077, 0.077, binding, 6)
  }
}

export function createCampScenery(camp: Camp): Group {
  const group = new Group()
  group.name = '营地 · ' + camp.location_id
  if (camp.progress <= 0 && !camp.complete) return group
  const fraction = camp.complete ? 1 : camp.progress / camp.required
  const model = new CampMesh()
  addFrame(model, fraction)
  addThatch(model, fraction)
  if (camp.complete) addStores(model, camp.stock)
  group.add(model.finish())
  return group
}

export function disposeCampScenery(group: Group) {
  for (const child of group.children)
    if (child instanceof Mesh) {
      child.geometry.dispose()
      child.material.dispose()
    }
  group.removeFromParent()
  group.clear()
}
