import * as T from 'three'
import { mergeGeometries } from 'three/addons/utils/BufferGeometryUtils.js'

// A single, vertex-coloured draw for each resident's load. Only the resource
// silhouette and the presence of a woven basket are represented, not counts.
export function carryShape(stock: Record<string, number>) {
  return ['basket', 'wood', 'fiber', 'berries', 'meat'].filter((k) => stock[k] > 0).join('|')
}

export function createLoad(shape: string) {
  const goods = new Set(shape.split('|'))
  const pieces: T.BufferGeometry[] = []
  const part = (
    geometry: T.BufferGeometry,
    tint: number,
    x: number,
    y: number,
    z: number,
    sx = 1,
    sy = 1,
    sz = 1,
    ry = 0,
    rz = 0,
    rx = 0,
  ) => {
    const g = geometry.index ? geometry.toNonIndexed() : geometry
    if (g !== geometry) geometry.dispose()
    g.scale(sx, sy, sz).rotateX(rx).rotateZ(rz).rotateY(ry).translate(x, y, z)
    g.deleteAttribute('uv')
    const color = new T.Color(tint),
      values: number[] = []
    for (let i = 0; i < g.attributes.position.count; i++) values.push(color.r, color.g, color.b)
    g.setAttribute('color', new T.Float32BufferAttribute(values, 3))
    pieces.push(g)
  }
  const band = (height: number, r: number, tint: number) =>
    part(new T.TorusGeometry(r, 0.014, 4, 10), tint, 0, height, -0.22, 1, 0.81, 1, 0, 0, Math.PI * 0.5)
  if (goods.has('basket')) {
    part(new T.CylinderGeometry(0.225, 0.15, 0.4, 10), 0x947448, 0, 0.21, -0.22, 1, 1, 0.79)
    for (let i = 0; i < 4; i++) band(0.04 + i * 0.12, 0.155 + i * 0.023, 0xbd995f)
  }
  if (goods.has('wood') || goods.has('fiber')) {
    const fiber = goods.has('fiber') && !goods.has('wood')
    for (let i = 0; i < 5; i++)
      part(
        new T.CylinderGeometry(0.022, 0.031, 0.6 + (i % 2) * 0.13, 5),
        fiber ? 0xc6ac60 : 0x8d6340,
        -0.14 + i * 0.066,
        0.33,
        -0.23 - Math.sin(i) * 0.03,
        1,
        1,
        1,
        0,
        (i - 2) * 0.12,
      )
  }
  if (goods.has('berries') || goods.has('meat')) {
    for (let i = 0; i < 4; i++)
      part(
        new T.IcosahedronGeometry(0.082, 0),
        goods.has('berries') ? 0xa44854 : 0x9c6341,
        -0.09 + i * 0.06,
        goods.has('basket') ? 0.408 : 0.18,
        -0.24 + Math.sin(i) * 0.05,
      )
  }
  const geometry = mergeGeometries(pieces)!
  pieces.forEach((g) => g.dispose())
  const mesh = new T.Mesh(
    geometry,
    new T.MeshStandardMaterial({ vertexColors: true, flatShading: true, roughness: 1 }),
  )
  mesh.castShadow = true
  mesh.receiveShadow = true
  return mesh
}
