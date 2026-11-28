import { Group, MathUtils, Mesh, Object3D, Vector3, type BufferGeometry, type Material } from 'three'
import { GLTFLoader } from 'three/addons/loaders/GLTFLoader.js'
import { createLoad } from './carry'
import modelURL from './assets/riverfolk.glb?url'

export interface ResidentFigure {
  root: Group
  hand: Object3D
  setHeld(item: Object3D | null): void
  setLoad(shape: string): void
  /** Normalised gait weight, pick/drop reach and speech gesture. Time in seconds. */
  pose(time: number, walking?: number, reach?: number, speaking?: number, activity?: string, strength?: number): void
}

export interface ActorKit {
  createResident(id: string): ResidentFigure
  createItem(itemId: string): Object3D
  dispose(): void
}

const itemModels: Record<string, string> = {
  'spring-stone': 'Stone',
  'shoal-pebble': 'Pebble',
  'shoal-branch': 'DryBranch',
  'bend-twig': 'Willow',
  'reeds-stalk': 'Reed',
  'mouth-shell': 'Shell',
}

const up = new Vector3(0, 1, 0)
const groundNormal = new Vector3()

export function layItemOnGround(
  item: Object3D,
  x: number,
  z: number,
  variation: number,
  heightAt: (x: number, z: number) => number,
) {
  const sample = .38
  groundNormal.set(
    heightAt(x - sample, z) - heightAt(x + sample, z), 2 * sample,
    heightAt(x, z - sample) - heightAt(x, z + sample),
  ).normalize()
  item.position.set(x, heightAt(x, z) + .024, z)
  item.quaternion.setFromUnitVectors(up, groundNormal)
  item.rotateY(.24 * Math.sin(variation))
}

function characterIndex(id: string) {
  const match = /^r-(\d+)$/.exec(id)
  if (match) return Number(match[1]) - 1
  return Array.from(id).reduce((n, ch) => (Math.imul(n, 31) + ch.charCodeAt(0)) >>> 0, 0)
}

function figure(template: Object3D, index: number, getLoad: (shape:string)=>Object3D): ResidentFigure {
  const root = new Group()
  const model = template.clone(true)
  root.add(model)
  const joint = (name: string) => {
    const part = model.getObjectByName(template.name + name)
    if (!part) throw new Error('Missing GLB articulation: ' + name)
    return part
  }
  const pelvis = joint('Pelvis'), torso = joint('Torso'), head = joint('Head')
  const hand = joint('Hand')
  const limbs = ['L', 'R'].map(side => ({
    arm: joint(side + 'Arm'), fore: joint(side + 'Fore'),
    thigh: joint(side + 'Leg'), shin: joint(side + 'Shin'),
  }))
  let held: Object3D | null = null
  let load: Object3D | null = null
  let loadShape = ''
  const phase = (index % 13) * 1.87
  const result: ResidentFigure = {
    root, hand,
    setLoad(shape) {
      if(shape===loadShape) return
      loadShape=shape
      load?.removeFromParent()
      load=shape ? getLoad(shape) : null
      if(load) torso.add(load)
    },
    setHeld(item) {
      if (held === item) return
      if (held?.parent === hand) {
        hand.remove(held)
        held.rotation.set(0, 0, 0)
      }
      held = item
      if (item) {
        hand.add(item)
        item.position.set(0, 0, 0)
        item.rotation.set(0, -1.5, .33, 'YXZ')
      }
    },
    pose(time, gait = 0, reach = 0, speaking = 0, activity = '', strength = 0) {
      const stride = time * 8.2 + phase
      const step = Math.sin(stride)
      const breath = Math.sin(time * 1.7 + phase)
      pelvis.position.y = .77 + .021 * Math.abs(Math.cos(stride)) * gait - .22 * reach
      pelvis.rotation.y = step * .065 * gait
      torso.rotation.set(.055 * gait + .72 * reach + breath * .007, -pelvis.rotation.y, .022 * step * gait)
      head.rotation.set(-.27 * reach + Math.sin(time*4) * .033 * speaking, Math.sin(time * .53 + phase) * .036, 0)
      const consuming = activity === 'eat' || activity === 'drink' ? strength : 0
      const resting = activity === 'rest' ? strength : 0
      const transfer = ['give','deposit','withdraw'].includes(activity) ? strength : 0
      const weaving = activity === 'craft' ? strength : 0
      const search = activity === 'hunt' ? strength : 0
      pelvis.position.y -= resting*.30 + search*.1
      torso.rotation.x += resting*.27 + consuming*.13 + search*.19
      head.rotation.y += search*.46*Math.sin(time*2 + phase)
      for (let i = 0; i < limbs.length; i++) {
        const { thigh, shin, arm, fore } = limbs[i]
        const side = i === 0 ? 1 : -1
        const swing = step * side * gait
        thigh.rotation.x = -.49 * swing - .88 * reach
        shin.rotation.x = .60 * Math.max(0, -swing) + 1.72 * reach + resting*1.65 + search*.27
        thigh.rotation.x -= resting*1.16 + search*.25
        const carrying = i === 1 && !!held
        arm.rotation.set((carrying ? -.21 : -.05) + .36*swing - .42*reach, 0, side*.085)
        fore.rotation.set((carrying ? -.75 : -.14) - .2*Math.max(0,-swing) + .10*reach, 0, 0)
        arm.rotation.x -= transfer*.88 + weaving*(.51 + .11*Math.sin(time*12+phase+i))
        fore.rotation.x -= weaving*.69
        if (i === 0) {
          arm.rotation.x -= consuming*.57
          fore.rotation.x -= consuming*1.78
          arm.rotation.z += .25 * speaking
          fore.rotation.x -= (.6 + .15 * Math.sin(time*5 + phase)) * speaking
        }
      }
    },
  }
  result.pose(0)
  return result
}

export async function loadActorKit(): Promise<ActorKit> {
  const { scene: assets } = await new GLTFLoader().loadAsync(modelURL)
  const geometry = new Set<BufferGeometry>(), materials = new Set<Material>()
  assets.traverse(part => {
    if (!(part instanceof Mesh)) return
    part.castShadow = true
    part.receiveShadow = true
    geometry.add(part.geometry)
    for (const mat of Array.isArray(part.material) ? part.material : [part.material]) materials.add(mat)
  })
  const template = (name: string) => {
    const object = assets.getObjectByName(name)
    if (!object) throw new Error('Missing riverfolk GLB model: ' + name)
    return object
  }
  const loads = new Map<string, ReturnType<typeof createLoad>>()
  function getLoad(shape:string) {
    let model = loads.get(shape)
    if(!model) {
      model=createLoad(shape)
      loads.set(shape,model)
      geometry.add(model.geometry)
      materials.add(model.material)
    }
    return model.clone()
  }
  return {
    createResident(id) {
      const index = characterIndex(id)
      const person = figure(template(index % 2 === 0 ? 'Ochre' : 'Reedfolk'), index, getLoad)
      // Preserve each resident's proportions whenever a snapshot is restored or replayed.
      const variation = MathUtils.clamp((index % 7) * .012, 0, .065)
      person.root.scale.setScalar(1 - variation)
      return person
    },
    createItem(id) {
      // New rules can introduce unillustrated items. Keep them inspectable as a neutral token.
      return template(itemModels[id] ?? 'Pebble').clone(true)
    },
    dispose() {
      for (const mesh of geometry) mesh.dispose()
      for (const mat of materials) mat.dispose()
    },
  }
}
