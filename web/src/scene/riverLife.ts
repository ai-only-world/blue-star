import * as T from 'three'
import type { Location, Survival } from '@blue-star/world-sdk'
import { groundHeight, shallowWaterPoint, sitePoint } from './terrain'
import { createCampScenery, disposeCampScenery } from './campScenery'

type Camp = Survival['camps'][number]
type Patch = Survival['sites'][number]
type Part = { matrix: T.Matrix4; color: T.Color }

// Each site is one draw per geometry. A single bush, wood pile or pair of ears
// stays readable from the walking camera even when the site holds many units.
function resourcePatch(patch: Patch, center: T.Vector3) {
  const round: Part[] = [],
    rods: Part[] = []
  const transform = new T.Object3D()
  const stamp = (
    parts: Part[],
    color: number,
    x: number,
    y: number,
    z: number,
    sx: number,
    sy: number,
    sz: number,
    tilt = 0,
    yaw = 0,
  ) => {
    transform.position.set(x, groundHeight(center.x + x, center.z + z) + y, z)
    transform.scale.set(sx, sy, sz)
    transform.rotation.set(tilt, yaw, 0, 'YXZ')
    transform.updateMatrix()
    parts.push({ matrix: transform.matrix.clone(), color: new T.Color(color) })
  }
  const { berries, fiber, prey, wood } = patch.resources
  // Rounded stones mark the shallow access to drinking water at this site.
  if (patch.water) {
    for (let i = 0; i < 5; i++) {
      const p = shallowWaterPoint(center.z + (i - 2) * 0.56)
      p.x += 0.42 * Math.sin(i * 1.7)
      const elevation = p.y - groundHeight(p.x, p.z)
      stamp(
        round,
        i % 2 ? 0x80978a : 0xa9afa4,
        p.x - center.x,
        elevation + 0.025,
        p.z - center.z,
        0.26 + (i % 2) * 0.1,
        0.095,
        0.24,
        0,
        i,
      )
    }
  }
  for (let i = 0; i < 5; i++) {
    const a = i * 2.4,
      x = -2.3 + Math.sin(a) * 0.64,
      z = -2.1 + Math.cos(a) * 0.58
    stamp(round, i % 2 ? 0x516739 : 0x72854a, x, 0.38, z, 0.52, 0.38, 0.5)
    for (let n = 0; n < Math.ceil(Math.max(0, berries * 3 - i) / 5); n++) {
      const az = n * 1.91 + i
      stamp(
        round,
        n % 2 ? 0xc85b59 : 0x984157,
        x + 0.35 * Math.sin(az),
        0.57 + (n % 2) * 0.07,
        z + 0.36 * Math.cos(az),
        0.076,
        0.069,
        0.076,
      )
    }
  }
  for (let i = 0; i < Math.min(wood, 16); i++) {
    stamp(
      rods,
      i % 2 ? 0x8a6746 : 0x634b37,
      1.8 + (i % 5) * 0.13,
      0.065 + Math.floor(i / 5) * 0.075,
      2.75 + Math.sin(i) * 0.28,
      0.073,
      0.94 + (i % 3) * 0.16,
      0.072,
      Math.PI * 0.47,
      -0.58 + Math.sin(i) * 0.4,
    )
  }
  for (let i = 0; i < Math.min(fiber, 20) * 2; i++) {
    const a = i * 2.4,
      x = -2.76 + Math.sin(a) * 0.54,
      z = 2.34 + Math.cos(a) * 0.6
    const h = 0.73 + Math.sin(i) * 0.19
    stamp(rods, i % 2 ? 0x8f904b : 0x959549, x, h / 2, z, 0.028, h, 0.028, 0.065 * Math.sin(i))
    stamp(round, 0x725331, x, 0.88 * h, z + 0.025, 0.052, 0.102, 0.05)
  }
  for (let i = 0; i < Math.min(prey, 8); i++) {
    const angle = i * 2.4 - 0.93
    const radius = 0.65 + Math.sqrt(i) * 1.71
    const x = 4.25 + Math.sin(angle) * radius,
      z = 4.26 + Math.cos(angle) * radius
    const yaw = 1.1 + i * 2.17,
      cosine = Math.cos(yaw),
      sine = Math.sin(yaw)
    const scale = 0.74 + (i % 3) * 0.09
    const rabbitPart = (
      color: number,
      lx: number,
      y: number,
      lz: number,
      width: number,
      height: number,
      depth: number,
      tilt = 0,
    ) => {
      stamp(
        round,
        color,
        x + scale * (cosine * lx + sine * lz),
        y * scale,
        z + scale * (-sine * lx + cosine * lz),
        width * scale,
        height * scale,
        depth * scale,
        tilt,
        yaw,
      )
    }
    const fur = i % 2 ? 0x937c60 : 0xb19a74
    rabbitPart(fur, 0, 0.21, 0, 0.23, 0.2, 0.37)
    rabbitPart(fur, 0, 0.36, 0.25, 0.15, 0.15, 0.17)
    rabbitPart(0xd4c4a7, 0, 0.26, -0.32, 0.1, 0.1, 0.1)
    for (const sign of [-1, 1]) {
      rabbitPart(fur, sign * 0.15, 0.15, -0.1, 0.11, 0.15, 0.17)
      rabbitPart(fur, sign * 0.069, 0.55, 0.2, 0.047, 0.16, 0.052, -0.28 - 0.12 * (i % 2))
      rabbitPart(0x392b25, sign * 0.12, 0.39, 0.33, 0.027, 0.029, 0.025)
      rabbitPart(0xcbbba2, sign * 0.1, 0.046, 0.17, 0.07, 0.044, 0.15)
    }
  }
  const root = new T.Group()
  root.position.set(center.x, 0, center.z)
  for (const [index, parts] of [round, rods].entries()) {
    if (!parts.length) continue
    const shape = index === 0 ? new T.IcosahedronGeometry(1, 1) : new T.CylinderGeometry(0.75, 1, 1, 6)
    const material = new T.MeshStandardMaterial({ roughness: 1, flatShading: true })
    const mesh = new T.InstancedMesh(shape, material, parts.length)
    parts.forEach((part, i) => {
      mesh.setMatrixAt(i, part.matrix)
      mesh.setColorAt(i, part.color)
    })
    mesh.castShadow = true
    mesh.receiveShadow = true
    root.add(mesh)
  }
  return root
}

function disposePatch(root: T.Group) {
  root.removeFromParent()
  root.traverse((node) => {
    if (node instanceof T.InstancedMesh) {
      node.geometry.dispose()
      node.material.dispose()
      node.dispose()
    }
  })
}

type Placed = { key: string; root: T.Group; release: (root: T.Group) => void }
export class RiverLife {
  readonly root = new T.Group()
  private placed = new Map<string, Placed>()

  sync(survival: Survival | undefined, locations: Location[]) {
    const retained = new Set<string>()
    const update = (id: string, key: string, build: () => T.Group, release: Placed['release']) => {
      retained.add(id)
      const existing = this.placed.get(id)
      if (existing?.key === key) return
      if (existing) existing.release(existing.root)
      const model = build()
      model.name = id
      this.root.add(model)
      this.placed.set(id, { key, root: model, release })
    }
    for (const site of survival?.sites ?? []) {
      const center = sitePoint(site.location_id, locations)
      const key = [
        center.x,
        center.z,
        site.water,
        site.resources.berries,
        site.resources.fiber,
        site.resources.wood,
        site.resources.prey,
      ].join(':')
      update('resources:' + site.location_id, key, () => resourcePatch(site, center), disposePatch)
    }
    for (const camp of survival?.camps ?? []) {
      const center = sitePoint(camp.location_id, locations)
      const key = [
        center.x,
        center.z,
        camp.progress,
        camp.complete,
        ...Object.entries(camp.stock).sort(),
      ].join(':')
      update('camp:' + camp.location_id, key, () => this.camp(camp, center), disposeCampScenery)
    }
    for (const [id, placed] of this.placed)
      if (!retained.has(id)) {
        placed.release(placed.root)
        this.placed.delete(id)
      }
  }
  private camp(camp: Camp, center: T.Vector3) {
    const model = createCampScenery(camp)
    const x = center.x + 1.8,
      z = center.z - 3.55
    model.position.set(x, groundHeight(x, z), z)
    model.rotation.y = -0.55
    return model
  }
  dispose() {
    for (const placed of this.placed.values()) placed.release(placed.root)
    this.placed.clear()
    this.root.removeFromParent()
  }
}
