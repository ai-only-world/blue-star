import { watchEffect } from 'vue'
import { t } from '@blue-star/i18n'
import * as THREE from 'three'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import { createTerrain, groundHeight, sitePoint, travelPoint } from './terrain'
import { RiverLife } from './riverLife'
import { carryShape } from './carry'
import { layItemOnGround, loadActorKit } from './actors'
import type { Location, Resident, Snapshot, WorldEvent } from '@blue-star/world-sdk'

type ActorKit = Awaited<ReturnType<typeof loadActorKit>>
type Figure = ReturnType<ActorKit['createResident']>
type GroundItem = Snapshot['items'][number]
export interface SceneState {
  locations: Location[]
  residents: Resident[]
  items: GroundItem[]
  survival?: Snapshot['survival']
  event: WorldEvent | null
  selectedResidentId?: string | null
  selectedLocationId?: string | null
  cameraMode?: 'follow' | 'overview'
  sceneEpoch?: string | number
  transition?: boolean
  paused?: boolean
}
export interface Anchor {
  key: string
  x: number
  y: number
  visible: boolean
}
interface Walker {
  figure: Figure
  site: string
  held: string | null
  leg: { from: string; to: string; time: number; start: THREE.Vector3 } | null
  action: { type: string; start: number } | null
}

const CAMERA_FACING = new THREE.Vector3(-0.53, 0.115, 1.4).normalize()
const OVERVIEW_FACING = new THREE.Vector3(-0.73, 1.1, 0.27).normalize()
const PORTRAIT_OVERVIEW = new THREE.Vector3(-0.23, 1.5, 1.2).normalize()
const walkDuration = 1.35
const up = new THREE.Vector3(0, 1, 0)
const groundOffset = new THREE.Vector3()
const target = new THREE.Vector3()
const previous = new THREE.Vector3()
const facing = new THREE.Vector3()
const projection = new THREE.Vector3()
function hash(id: string) {
  let h = 2166136261
  for (const char of id) h = Math.imul(h ^ char.charCodeAt(0), 16777619)
  return h >>> 0
}
function placeOffset(index: number) {
  if (!index) return groundOffset.set(-0.7, 0, 0.25)
  const angle = index * 2.4 - 1.7
  return groundOffset.set(Math.sin(angle), 0, Math.cos(angle)).multiplyScalar(1.68 * Math.sqrt(index))
}
function smooth(t: number) {
  return t * t * (3 - 2 * t)
}

// All spatial interpolation is presentation-only. Joining, movement, speech
// and item ownership originate in the world snapshot and its event stream.
export class ValleyDirector {
  private renderer: THREE.WebGLRenderer
  private scene = new THREE.Scene()
  private camera = new THREE.PerspectiveCamera(40, 1, 0.18, 520)
  private controls: OrbitControls
  private terrain: ReturnType<typeof createTerrain>
  private life = new RiverLife()
  private ambient = new THREE.HemisphereLight(0xcbe5ff, 0xada57b, 1.7)
  private sunOffset = new THREE.Vector3(-36,50,-25)
  private shownHour: number | null = null
  private sunlight = new THREE.DirectionalLight(0xffe4b5, 2.45)
  private kit: ActorKit | undefined
  private actors = new Map<string, Walker>()
  private props = new Map<string, THREE.Object3D>()
  private itemOwner = new Map<string, string>()
  private displayed: SceneState | undefined
  private timeline = 0
  private priorTime = 0
  private userOrbit = false
  private planted = false
  private ended = false
  private focusKey = ''
  private resetPosition = false
  private currentSpeaker: { id: string; until: number } | null = null
  private itemUpdateAt: number | null = null
  private reduced = window.matchMedia('(prefers-reduced-motion: reduce)')
  private resize: ResizeObserver
  private raycaster = new THREE.Raycaster()
  private pressed: { x: number; y: number } | null = null
  private width = 1
  private height = 1
  private sky: THREE.Mesh<THREE.SphereGeometry, THREE.ShaderMaterial>
  private callbacks: {
    anchors: (points: Anchor[]) => void
    speech: (e: WorldEvent | null) => void
    pick: (id: string) => void
    lost: () => void
    restored: () => void
  }

  private stopLabelWatch: () => void

  constructor(
    private host: HTMLElement,
    callbacks: ValleyDirector['callbacks'],
  ) {
    this.callbacks = callbacks
    this.renderer = new THREE.WebGLRenderer({
      antialias: true,
      alpha: false,
      powerPreference: 'high-performance',
    })
    this.renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 1.65))
    this.renderer.outputColorSpace = THREE.SRGBColorSpace
    this.renderer.toneMapping = THREE.ACESFilmicToneMapping
    this.renderer.toneMappingExposure = 1.03
    this.renderer.shadowMap.enabled = true
    this.renderer.shadowMap.type = THREE.PCFShadowMap
    const canvas = this.renderer.domElement
    this.stopLabelWatch = watchEffect(() => {
      canvas.setAttribute('aria-label', t('可旋转和缩放的三维河谷'))
    })
    this.host.append(canvas)
    this.scene.background = new THREE.Color(0xcad4c7)
    this.scene.fog = new THREE.Fog(0xb5cecc, 45, 154)
    this.sky = createSky()
    this.scene.add(this.sky, this.ambient, this.life.root)
    this.sunlight.castShadow = true
    this.sunlight.shadow.mapSize.set(1536, 1536)
    Object.assign(this.sunlight.shadow.camera, {
      left: -33,
      right: 33,
      top: 33,
      bottom: -33,
      near: 0.5,
      far: 150,
    })
    this.sunlight.shadow.camera.updateProjectionMatrix()
    this.sunlight.shadow.normalBias = 0.045
    this.sunlight.shadow.bias = -0.00015
    this.scene.add(this.sunlight, this.sunlight.target)
    this.controls = new OrbitControls(this.camera, canvas)
    this.controls.enableDamping = true
    this.controls.dampingFactor = 0.095
    this.controls.minDistance = 5.8
    this.controls.maxDistance = 150
    this.controls.minPolarAngle = 0.22
    this.controls.maxPolarAngle = Math.PI * 0.465
    this.controls.enablePan = false
    this.controls.rotateSpeed = 0.52
    this.controls.zoomSpeed = 0.74
    this.controls.addEventListener('start', this.onOrbit)
    this.terrain = createTerrain()
    this.scene.add(this.terrain.root)
    canvas.addEventListener('webglcontextlost', this.lost)
    canvas.addEventListener('webglcontextrestored', this.restored)
    canvas.addEventListener('pointerdown', this.press)
    canvas.addEventListener('pointerup', this.release)
    this.resize = new ResizeObserver(this.measure)
    this.resize.observe(host)
    this.measure()
    document.addEventListener('visibilitychange', this.visibility)
    this.frameScene()
    this.visibility()
  }
  async load() {
    const kit = await loadActorKit()
    if (this.ended) {
      kit.dispose()
      return
    }
    this.kit = kit
    if (this.displayed) this.syncActors(this.displayed, false)
    this.frameScene()
  }
  private onOrbit = () => {
    this.userOrbit = true
    this.resetPosition = false
  }
  private visibility = () => {
    this.priorTime = 0
    this.renderer.setAnimationLoop(document.hidden || this.ended ? null : this.frame)
  }
  private lost = (event: Event) => {
    event.preventDefault()
    this.renderer.setAnimationLoop(null)
    this.callbacks.lost()
  }
  private restored = () => {
    this.visibility()
    this.callbacks.restored()
  }
  private measure = () => {
    const box = this.host.getBoundingClientRect()
    this.width = Math.max(1, box.width)
    this.height = Math.max(1, box.height)
    this.renderer.setSize(this.width, this.height, false)
    this.camera.aspect = this.width / this.height
    this.camera.updateProjectionMatrix()
    if (!this.userOrbit) this.resetPosition = true
  }
  private press = (e: PointerEvent) => {
    this.pressed = { x: e.clientX, y: e.clientY }
  }
  private release = (e: PointerEvent) => {
    const p = this.pressed
    this.pressed = null
    if (!p || Math.hypot(p.x - e.clientX, p.y - e.clientY) > 6 || e.button !== 0) return
    const box = this.host.getBoundingClientRect()
    const mouse = new THREE.Vector2(
      (2 * (e.clientX - box.left)) / box.width - 1,
      1 - (2 * (e.clientY - box.top)) / box.height,
    )
    this.raycaster.setFromCamera(mouse, this.camera)
    const roots = [...this.actors.values()].map((a) => a.figure.root)
    const hit = this.raycaster.intersectObjects(roots, true)[0]
    let obj: THREE.Object3D | null = hit?.object ?? null
    while (obj) {
      if (obj.userData.residentId) {
        this.callbacks.pick(obj.userData.residentId)
        return
      }
      obj = obj.parent
    }
  }
  sync(next: SceneState) {
    const old = this.displayed
    const epochChanged = old?.sceneEpoch !== next.sceneEpoch
    const discontinuity =
      !!old && (epochChanged || (next.transition === false && old.event?.id !== next.event?.id))
    const canAnimate = !!old && !discontinuity && !this.reduced.matches
    this.displayed = next
    if (next.survival !== old?.survival || next.locations !== old?.locations) {
      this.life.sync(next.survival, next.locations)
      this.setHour(next.survival?.clock.hour ?? null)
    }
    if (discontinuity) {
      for (const walker of this.actors.values()) walker.action = null
      this.callbacks.speech(null)
      this.currentSpeaker = null
      this.itemUpdateAt = null
    }
    if (this.kit) this.syncActors(next, canAnimate)
    const e = next.event
    if (
      e &&
      (old?.event?.id !== e.id || epochChanged) &&
      (next.transition || String(next.sceneEpoch).includes('replay'))
    ) {
      const walker = this.actors.get(e.actor_id)
      if (walker) walker.action = { type: e.type, start: this.timeline }
      this.callbacks.speech(e.type === 'say' ? e : null)
      this.currentSpeaker =
        e.type === 'say'
          ? { id: e.actor_id, until: this.timeline + Math.min(12, 4 + e.text.length * 0.09) }
          : null
    }
    const key = [next.selectedResidentId, next.selectedLocationId, next.cameraMode, next.sceneEpoch].join('|')
    if (key !== this.focusKey || discontinuity) {
      this.focusKey = key
      this.userOrbit = false
      this.resetPosition = true
    }
    // Never interpolate a first view from the camera's origin.
    if (!this.planted || !old || (!old.locations.length && next.locations.length)) this.frameScene()
  }
  private setHour(hour: number | null) {
    if(hour === this.shownHour) return
    this.shownHour = hour
    const angle = ((hour ?? 10) - 6) / 24 * Math.PI * 2
    const height = Math.sin(angle)
    const day = hour === null ? 1 : THREE.MathUtils.smoothstep(height,-.18,.26)
    const dusk = hour === null ? 0 : 1-THREE.MathUtils.smoothstep(Math.abs(height),.04,.45)
    this.ambient.intensity = .84+day*.86
    this.ambient.color.set(0x95b9ee).lerp(new THREE.Color(0xcbe5ff),day)
    this.ambient.groundColor.set(0x586576).lerp(new THREE.Color(0xada57b),day)
    this.sunlight.intensity = .85+day*1.6
    this.sunlight.color.set(0xa6c1ed).lerp(new THREE.Color(0xffe4b5),day).lerp(new THREE.Color(0xf3ad75),dusk*.72)
    if (hour === null) this.sunOffset.set(-36,50,-25)
    else this.sunOffset.set(-45*Math.cos(angle)*(day>.5?1:-1),18+Math.abs(height)*40,-22)
    const fog = this.scene.fog as THREE.Fog
    fog.color.set(0x41516d).lerp(new THREE.Color(0xb5cecc),day).lerp(new THREE.Color(0xd7b29e),dusk*.58)
    this.terrain.setDaylight(day)
    const shader = this.sky.material.uniforms
    shader.daylight.value = day
    shader.dusk.value = dusk
    if(hour===null) shader.sunDirection.value.set(.045,.165,-1).normalize()
    else shader.sunDirection.value.set(-.88*Math.cos(angle),Math.max(.06,Math.abs(height)), -.65).normalize()
  }
  private syncActors(data: SceneState, animate: boolean) {
    const kit = this.kit!
    const ids = new Set(data.residents.map((r) => r.id))
    const packs = new Map(data.survival?.packs.map(p=>[p.resident_id,p.goods]))
    for (const [id, a] of this.actors)
      if (!ids.has(id)) {
        a.figure.setHeld(null)
        a.figure.root.removeFromParent()
        this.actors.delete(id)
      }
    for (const resident of data.residents) {
      let a = this.actors.get(resident.id)
      if (!a) {
        const figure = kit.createResident(resident.id)
        figure.root.userData.residentId = resident.id
        figure.root.rotation.y = hash(resident.id) % 2 ? -1.62 : -1.03
        a = { figure, site: resident.location_id, held: null, leg: null, action: null }
        this.scene.add(figure.root)
        this.actors.set(resident.id, a)
      } else if (a.site !== resident.location_id) {
        a.leg = animate
          ? {
              from: a.site,
              to: resident.location_id,
              time: this.timeline,
              start: a.figure.root.position.clone(),
            }
          : null
        a.site = resident.location_id
      }
      const goods=packs.get(resident.id)
      a.figure.setLoad(goods ? carryShape(goods) : '')
      if (!animate) a.leg = null
      if (!a.leg) this.footing(resident.id, a.site, a.figure.root.position)
    }
    if (
      animate &&
      data.event &&
      ['take', 'drop'].includes(data.event.type) &&
      this.itemOwner.get(data.event.target ?? '') !== (data.event.type === 'take' ? data.event.actor_id : '')
    ) {
      this.itemUpdateAt = this.timeline + 0.3
    } else if (!this.itemUpdateAt || !animate) {
      this.itemUpdateAt = null
      this.syncItems(data)
    }
  }
  private footing(id: string, site: string, out: THREE.Vector3) {
    const peers = this.displayed!.residents.filter((r) => r.location_id === site)
    const index = Math.max(
      0,
      peers.findIndex((r) => r.id === id),
    )
    out.copy(sitePoint(site, this.displayed?.locations)).add(placeOffset(index))
    out.y = groundHeight(out.x, out.z)
    return out
  }
  private syncItems(data: SceneState) {
    if (!this.kit) return
    const displayed = new Set(data.items.map((item) => item.id))
    for (const [id, obj] of this.props)
      if (!displayed.has(id)) {
        obj.removeFromParent()
        this.props.delete(id)
        this.itemOwner.delete(id)
      }
    for (const [id, a] of this.actors) {
      const inventory = data.items.filter((item) => item.owner_id === id)
      const held =
        inventory.find((i) => data.event?.type === 'take' && i.id === data.event.target) ??
        inventory.find((i) => i.id === a.held) ??
        inventory[0]
      if (a.held && a.held !== held?.id) {
        a.figure.setHeld(null)
        a.held = null
      }
      if (held && a.held !== held.id) {
        a.figure.setHeld(this.item(held))
        a.held = held.id
      }
    }
    for (const item of data.items) {
      this.itemOwner.set(item.id, item.owner_id || '')
      const obj = this.item(item)
      if (!item.location_id) {
        obj.visible = !!item.owner_id && this.actors.get(item.owner_id)?.held === item.id
        continue
      }
      obj.visible = true
      if (obj.parent !== this.scene) this.scene.add(obj)
      const p = sitePoint(item.location_id, this.displayed?.locations)
      const angle = (hash(item.id) % 628) * 0.01
      p.x += Math.sin(angle) * 1.38
      p.z += Math.cos(angle) * 1.65
      layItemOnGround(obj, p.x, p.z, angle, groundHeight)
    }
  }
  private item(item: GroundItem) {
    let obj = this.props.get(item.id)
    if (!obj) {
      obj = this.kit!.createItem(item.id)
      this.props.set(item.id, obj)
    }
    return obj
  }
  recenter() {
    this.userOrbit = false
    this.resetPosition = true
  }
  zoomBy(factor: number) {
    if (!Number.isFinite(factor) || factor <= 0) return
    const v = this.camera.position.clone().sub(this.controls.target)
    const distance = THREE.MathUtils.clamp(
      v.length() / factor,
      this.controls.minDistance,
      this.controls.maxDistance,
    )
    this.camera.position.copy(this.controls.target).add(v.setLength(distance))
    this.controls.update()
    this.onOrbit()
  }
  private cameraGoal() {
    const data = this.displayed
    if (data?.cameraMode === 'overview')
      return {
        center: sitePoint('bend', this.displayed?.locations),
        distance: this.camera.aspect < 0.9 ? 117 : 85,
        direction: this.camera.aspect < 0.9 ? PORTRAIT_OVERVIEW : OVERVIEW_FACING,
      }
    const inReplay = String(data?.sceneEpoch).startsWith('replay')
    const id =
      data?.selectedResidentId ||
      (!data?.selectedLocationId && (inReplay || data?.transition) && data?.event?.actor_id)
    const resident = id ? this.actors.get(id) : undefined
    const site =
      data?.selectedLocationId ||
      (inReplay && data?.event?.location_id) ||
      data?.residents[0]?.location_id ||
      'bend'
    const center = resident?.figure.root.position.clone() ?? sitePoint(site, this.displayed?.locations)
    center.y += 1.44
    const close = !!data?.selectedResidentId || (!!data?.transition && !!data.event)
    const distance = close ? 10.3 : this.displayed?.residents.length ? 20.8 : 32
    return {
      center,
      distance: this.camera.aspect < 0.85 ? distance * 1.23 : distance,
      direction: CAMERA_FACING,
    }
  }
  private frameScene() {
    const { center, distance, direction } = this.cameraGoal()
    this.controls.target.copy(center)
    this.camera.position.copy(center).addScaledVector(direction, distance)
    this.controls.update()
    this.planted = true
    this.resetPosition = false
  }
  private frame = (now: number) => {
    const dt = this.priorTime ? Math.min((now - this.priorTime) / 1000, 0.8) : 0
    this.priorTime = now
    if (!this.displayed?.paused) this.timeline += dt
    const motion = this.reduced.matches ? 0 : this.timeline
    this.terrain.update(motion)
    if (this.itemUpdateAt !== null && this.timeline >= this.itemUpdateAt && this.displayed) {
      this.itemUpdateAt = null
      this.syncItems(this.displayed)
    }
    if (this.currentSpeaker && this.timeline > this.currentSpeaker.until) {
      this.currentSpeaker = null
      this.callbacks.speech(null)
    }
    const speaker = this.currentSpeaker ? this.actors.get(this.currentSpeaker.id) : undefined
    for (const [id, a] of this.actors) {
      const root = a.figure.root
      let speed = 0,
        reach = 0
      if (a.leg) {
        const t = Math.min(1, (this.timeline - a.leg.time) / walkDuration)
        previous.copy(root.position)
        const p = travelPoint(a.leg.from, a.leg.to, smooth(t), this.displayed?.locations)
        const end = this.footing(id, a.site, target)
        const startOffset = a.leg.start.clone().sub(sitePoint(a.leg.from, this.displayed?.locations))
        p.addScaledVector(startOffset, 1 - t).addScaledVector(
          end.sub(sitePoint(a.site, this.displayed?.locations)),
          t,
        )
        p.y = groundHeight(p.x, p.z)
        root.position.copy(p)
        facing.copy(p).sub(previous)
        if (facing.lengthSq() > 0.000001) root.rotation.y = Math.atan2(facing.x, facing.z)
        speed = Math.min(1, t * 9, (1 - t) * 9)
        if (t === 1) a.leg = null
      }
      const activity = a.action?.type || ''
      const elapsed = a.action ? this.timeline - a.action.start : 10
      const span = activity === 'rest' ? 1.8 : 1.05
      const strength = this.reduced.matches ? 0 : Math.sin(Math.min(1, elapsed / span)*Math.PI)
      if (activity === 'take' || activity === 'drop' || activity === 'gather' || activity === 'build') {
        reach = strength
      }
      if (speaker && !a.leg && speaker.site === a.site) {
        const peer =
          a === speaker
            ? [...this.actors.values()].find((other) => other !== a && other.site === a.site)
            : speaker
        if (peer) {
          facing.copy(peer.figure.root.position).sub(root.position)
          if (facing.lengthSq() > 0.01) root.rotation.y = Math.atan2(facing.x, facing.z)
        }
      }
      a.figure.pose(
        motion,
        speed,
        this.reduced.matches ? 0 : reach,
        this.currentSpeaker?.id === id && !this.reduced.matches ? 1 : 0,
        activity,
        strength,
      )
    }
    if (!this.userOrbit || this.displayed?.selectedResidentId) {
      const { center, distance, direction } = this.cameraGoal()
      const smoothing = this.reduced.matches ? 1 : 1 - Math.exp(-dt * 4.4)
      target.copy(center).sub(this.controls.target).multiplyScalar(smoothing)
      this.controls.target.add(target)
      this.camera.position.add(target)
      if (this.resetPosition) {
        target.copy(this.controls.target).addScaledVector(direction, distance)
        this.camera.position.lerp(target, smoothing)
        if (this.camera.position.distanceToSquared(target) < 0.018) this.resetPosition = false
      }
    }
    this.controls.update()
    const clearance = groundHeight(this.camera.position.x, this.camera.position.z) + 0.68
    if (this.camera.position.y < clearance) {
      this.camera.position.y = clearance
      this.camera.lookAt(this.controls.target)
    }
    const center = this.controls.target
    this.sunlight.target.position.copy(center)
    this.sunlight.position.copy(center).add(this.sunOffset)
    // Keep the distant hills hazy at eye level and the whole valley legible
    // when the observer lifts the camera above it.
    const fog = this.scene.fog as THREE.Fog
    const overhead = Math.max(0, this.camera.position.y - center.y - 10)
    fog.near = 45 + overhead * 0.9
    fog.far = 154 + overhead
    this.sky.position.copy(this.camera.position)
    this.camera.updateMatrixWorld()
    this.updateAnchors()
    this.renderer.render(this.scene, this.camera)
  }
  private updateAnchors() {
    if (!this.displayed) return
    const points: Anchor[] = []
    const add = (key: string, pos: THREE.Vector3, lift: number, max: number) => {
      projection.copy(pos).addScaledVector(up, lift)
      const near = projection.distanceTo(this.camera.position) < max
      projection.project(this.camera)
      points.push({
        key,
        x: ((projection.x + 1) * this.width) / 2,
        y: ((1 - projection.y) * this.height) / 2,
        visible:
          near &&
          projection.z > 0 &&
          projection.z < 1 &&
          Math.abs(projection.x) < 0.96 &&
          Math.abs(projection.y) < 0.91,
      })
    }
    const labelDistance = this.displayed.cameraMode === 'overview' ? 0 : 125
    for (const [id, a] of this.actors) add('r:' + id, a.figure.root.position, 2.31, labelDistance)
    for (const loc of this.displayed.locations) {
      const p = sitePoint(loc.id, this.displayed?.locations)
      p.x += 2.2
      p.z -= 1.9
      // Distant location pins belong to the overview. At walking distance
      // they would misleadingly label the foreground trees or ridges.
      const inspectable =
        this.displayed.cameraMode === 'overview' ||
        (this.displayed.selectedLocationId === loc.id &&
          !this.displayed.residents.some((r) => r.location_id === loc.id))
      add('l:' + loc.id, p, 1.1, inspectable ? 180 : 0)
    }
    this.callbacks.anchors(points)
  }
  dispose() {
    this.stopLabelWatch()
    this.ended = true
    this.renderer.setAnimationLoop(null)
    this.resize.disconnect()
    document.removeEventListener('visibilitychange', this.visibility)
    const canvas = this.renderer.domElement
    canvas.removeEventListener('pointerdown', this.press)
    canvas.removeEventListener('pointerup', this.release)
    canvas.removeEventListener('webglcontextlost', this.lost)
    canvas.removeEventListener('webglcontextrestored', this.restored)
    this.controls.removeEventListener('start', this.onOrbit)
    this.controls.dispose()
    for (const a of this.actors.values()) a.figure.setHeld(null)
    this.kit?.dispose()
    this.terrain.dispose?.()
    this.life.dispose()
    this.sunlight.shadow.dispose()
    this.sky.geometry.dispose()
    this.sky.material.dispose()
    this.renderer.dispose()
    this.renderer.forceContextLoss()
    canvas.remove()
  }
}
function createSky() {
  const material = new THREE.ShaderMaterial({
    side: THREE.BackSide,
    depthWrite: false,
    uniforms: {
      daylight:{value:1}, dusk:{value:0},
      sunDirection:{value:new THREE.Vector3(.045,.165,-1).normalize()},
    },
    vertexShader: `varying vec3 ray; void main(){ray=position;gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);}`,
    fragmentShader: `
      varying vec3 ray;
      uniform float daylight;
      uniform float dusk;
      uniform vec3 sunDirection;
      float cloudHash(vec2 p){return fract(sin(dot(p,vec2(127.1,311.7)))*43758.545);}
      float cloudNoise(vec2 p) {
        vec2 i=floor(p), w=fract(p); w=w*w*(3.-2.*w);
        return mix(mix(cloudHash(i),cloudHash(i+vec2(1,0)),w.x),mix(cloudHash(i+vec2(0,1)),cloudHash(i+vec2(1)),w.x),w.y);
      }
      void main(){
        vec3 d=normalize(ray);
        float h=smoothstep(-.055,.24,d.y);
        vec3 col=mix(vec3(.81,.84,.7),vec3(.22,.51,.67),h);
        vec3 sun=sunDirection;
        float light=dot(d,sun);
        col+=vec3(.64,.32,.055)*pow(max(0.,light),35.);
        // Fields of broad, thin cirrus share the same morning light as the bank.
        vec2 cloud=d.xz/max(.065,d.y+.02);
        cloud=cloud*vec2(2.8,6.2)+vec2(8.,5.);
        float n=.58*cloudNoise(cloud)+.28*cloudNoise(cloud*2.1)+.14*cloudNoise(cloud*4.4);
        float veil=smoothstep(.51,.77,n)*smoothstep(.025,.18,d.y)*.40;
        col=mix(col,vec3(.93,.91,.77),veil);
        col=mix(col,vec3(1.,.95,.76),smoothstep(.99965,.99983,light)*.9);
        vec3 nocturne=mix(vec3(.077,.11,.17),vec3(.012,.028,.072),h);
        vec2 across=vec2(atan(d.z,d.x), asin(d.y));
        vec2 stars=across*185.;
        float pin=1.-smoothstep(.03,.15,length(fract(stars)-.5));
        nocturne+=vec3(.59,.7,.89)*pin*step(.967,cloudHash(floor(stars)))*smoothstep(.05,.3,d.y);
        nocturne+=vec3(.61,.70,.79)*smoothstep(.9995,.99982,light);
        col=mix(nocturne,col,daylight);
        col+=vec3(.26,.11,.043)*dusk*(1.-h);
        gl_FragColor=vec4(col,1.);
        #include <colorspace_fragment>
      }`,
  })
  const sky = new THREE.Mesh(new THREE.SphereGeometry(350, 28, 14), material)
  sky.renderOrder = -1
  return sky
}
