import { watchEffect } from 'vue'
import { t } from '@blue-star/i18n'
import * as T from 'three'
import { OrbitControls } from 'three/addons/controls/OrbitControls.js'
import type { Camp, Location } from '@blue-star/world-sdk'
import { createCampScenery, disposeCampScenery } from './campScenery'
import { createPlanet, globeNormal, orbitalSite } from './planet'
import { terrainAt } from './globeTerrain'
import { atlasSite, globeAngles } from './riverAtlas'

type Anchor = { id: string; x: number; y: number; visible: boolean }
type Callbacks = { project: (anchors: Anchor[]) => void; available: (value: boolean) => void }
type Flight = { from: T.Spherical; to: T.Spherical; zoom: number; targetZoom: number; started: number; duration: number; done: () => void }
const home = globeAngles(.407,.455)
const basin = globeNormal(home.longitude, home.latitude)
const up = new T.Vector3(0,1,0)

export class OrbitalCamera {
  private renderer: T.WebGLRenderer
  private scene = new T.Scene()
  private camera = new T.OrthographicCamera(-1,1,1,-1,.01,20)
  private controls: OrbitControls
  private planet: ReturnType<typeof createPlanet>
  private sunlight = new T.DirectionalLight(0xffe2ac, 2.1)
  private positions = new Map<string,T.Vector3>()
  private camps = new Map<string,{ signature: string; model: T.Group }>()
  private resize: ResizeObserver
  private reduced = matchMedia('(prefers-reduced-motion: reduce)')
  private width = 1
  private height = 1
  private radius = 1
  private sizeKnown = false
  private active = true
  private loaded = false
  private lost = false
  private ended = false
  private anchorsDirty = true
  private flight?: Flight
  private lightDirty = true
  private previous = 0
  private focus = basin.clone()
  private scratch = new T.Vector3()

  private stopLabelWatch: () => void

  constructor(private host: HTMLElement, private callbacks: Callbacks) {
    this.renderer = new T.WebGLRenderer({ antialias: true, alpha: true, powerPreference: 'low-power' })
    this.renderer.setClearColor(0x03090d,0)
    const canvas = this.renderer.domElement
    this.stopLabelWatch = watchEffect(() => {
      canvas.setAttribute('aria-label',t('可旋转和缩放的三维星球'))
      canvas.title = t('拖动或用方向键旋转，滚轮或双指缩放')
    })
    canvas.tabIndex = 0
    canvas.addEventListener('keydown',this.keydown)
    host.prepend(canvas)
    this.planet = createPlanet(this.renderer)
    this.scene.add(this.planet.root, this.sunlight, new T.HemisphereLight(0xffefc9,0x95adad,1.6))
    this.camera.position.set(0,0,4)
    this.controls = new OrbitControls(this.camera,canvas)
    this.controls.enablePan = false
    this.controls.enableDamping = !this.reduced.matches
    this.controls.dampingFactor = .13
    this.controls.rotateSpeed = .62
    this.controls.zoomSpeed = .85
    this.controls.minZoom = .30
    this.controls.maxZoom = 3.3
    this.controls.addEventListener('change',this.moved)
    this.controls.addEventListener('start',this.stopFlight)
    this.resize = new ResizeObserver(this.measure)
    this.resize.observe(host)
    this.measure()
    this.setTime(.47)
    document.addEventListener('visibilitychange',this.schedule)
    canvas.addEventListener('webglcontextlost',this.contextLost)
    canvas.addEventListener('webglcontextrestored',this.contextRestored)
  }
  async load() {
    await this.renderer.compileAsync(this.scene,this.camera)
    if (this.ended) return
    this.loaded = true
    this.render(performance.now())
    this.schedule()
    this.callbacks.available(!this.lost)
  }
  private measure = () => {
    const { clientWidth: w, clientHeight: h } = this.host
    if (!w || !h) return
    this.width = w; this.height = h
    const portrait = w < h
    this.radius = portrait ? Math.max(w*.72,h*.465) : Math.min(w*.528,h*.99)
    const cx = w * (portrait ? .51 : .506)
    const cy = this.radius + h * (portrait ? .14 : .045)
    Object.assign(this.camera, {
      left: -cx/this.radius, right: (w-cx)/this.radius,
      top: cy/this.radius, bottom: (cy-h)/this.radius,
    })
    this.camera.updateProjectionMatrix()
    // Native Retina pixels at ordinary viewport sizes, including a 5K
    // ultrawide. Bound the actual framebuffer area on larger displays.
    const ratio = Math.min(devicePixelRatio, Math.sqrt(12_000_000 / (w*h)),
      this.renderer.capabilities.maxTextureSize / Math.max(w,h))
    this.renderer.setDrawingBufferSize(w,h,ratio)
    this.planet.setPixelRatio(ratio)
    if (!this.sizeKnown) {
      this.camera.position.setFromSpherical(this.orientation(this.focus))
      this.controls.update()
      this.sizeKnown = true
    }
    this.anchorsDirty = true
    if (this.loaded && this.active) this.render(performance.now())
  }
  private orientation(point: T.Vector3) {
    // Aim the chosen bank into the unobstructed middle of the viewport while
    // leaving the optical center below it so the horizon stays in frame.
    const landscape = this.width >= this.height
    const x = (this.camera.right + this.camera.left)/2 + this.width * (landscape ? -.12 : -.085)/this.radius
    const y = (this.camera.top + this.camera.bottom)/2 + this.height * (landscape ? .082 : .045)/this.radius
    const latitude = Math.asin(point.y)
    const delta = Math.asin(T.MathUtils.clamp(x/Math.max(.01,Math.cos(latitude)),-.95,.95))
    const z = Math.cos(latitude)*Math.cos(delta)
    const tilt = Math.atan2(point.y,z) - Math.asin(T.MathUtils.clamp(y/Math.hypot(point.y,z),-.94,.94))
    return new T.Spherical(4, Math.PI/2-tilt, Math.atan2(point.x,point.z)-delta)
  }
  private keydown = (event: KeyboardEvent) => {
    if (!this.active) return
    const step = .14 / this.camera.zoom
    switch (event.key) {
      case 'ArrowLeft': this.controls.rotateLeft(step); break
      case 'ArrowRight': this.controls.rotateLeft(-step); break
      case 'ArrowUp': this.controls.rotateUp(step); break
      case 'ArrowDown': this.controls.rotateUp(-step); break
      default: return
    }
    event.preventDefault()
    this.stopFlight()
  }
  private moved = () => { this.anchorsDirty = true }
  private stopFlight = () => {
    const pending = this.flight
    this.flight = undefined
    pending?.done()
  }
  private contextLost = (event: Event) => {
    event.preventDefault()
    this.lost = true
    this.stopFlight()
    this.schedule()
    this.callbacks.available(false)
  }
  private contextRestored = () => {
    this.lost = false
    this.anchorsDirty = true
    this.schedule()
    if (this.loaded) this.callbacks.available(true)
  }
  private schedule = () => {
    this.previous = 0
    this.renderer.setAnimationLoop(this.loaded && this.active && !document.hidden && !this.ended && !this.lost ? this.render : null)
  }
  setActive(active: boolean) {
    this.active = active
    this.controls.enabled = active
    if (!active) this.stopFlight()
    this.schedule()
  }
  setTime(dayFraction: number) {
    const angle = home.longitude + (.5-dayFraction)*Math.PI*2
    globeNormal(angle,.34,this.planet.uniforms.sun.value)
    this.lightDirty = true
    this.sunlight.position.copy(this.planet.uniforms.sun.value).multiplyScalar(4)
  }
  synchronize(locations: Location[], camps: Camp[]) {
    this.positions.clear()
    for (const place of locations) {
      const { u,v } = atlasSite(place)
      const land = terrainAt(u,v)
      this.positions.set(place.id,new T.Vector3(land.x,land.y,land.z).multiplyScalar(1+land.height))
    }
    const current = new Set<string>()
    for (const camp of camps) {
      const point = this.positions.get(camp.location_id)
      if (!point) continue
      current.add(camp.location_id)
      const signature = JSON.stringify([camp.progress,camp.complete,camp.required,camp.stock,point.toArray()])
      const previous = this.camps.get(camp.location_id)
      if (previous?.signature === signature) continue
      if (previous) disposeCampScenery(previous.model)
      const model = createCampScenery(camp)
      model.position.copy(point).multiplyScalar(1.0003)
      model.quaternion.setFromUnitVectors(up,point.clone().normalize())
      model.scale.setScalar(.007)
      this.scene.add(model)
      this.camps.set(camp.location_id,{ signature, model })
    }
    for (const [id,camp] of this.camps) {
      if (current.has(id)) continue
      disposeCampScenery(camp.model)
      this.camps.delete(id)
    }
    this.anchorsDirty = true
  }
  zoomBy(factor: number) {
    this.stopFlight()
    this.camera.zoom = T.MathUtils.clamp(this.camera.zoom * factor,this.controls.minZoom,this.controls.maxZoom)
    this.camera.updateProjectionMatrix()
    this.anchorsDirty = true
  }
  focusOn(place?: Location, landing = false, instant = false) {
    this.stopFlight()
    this.focus = place ? orbitalSite(place) : basin.clone()
    const from = new T.Spherical().setFromVector3(this.camera.position)
    const to = this.orientation(this.focus)
    to.theta = from.theta + T.MathUtils.euclideanModulo(to.theta-from.theta+Math.PI,2*Math.PI)-Math.PI
    const targetZoom = landing ? 2.65 : 1
    if (instant || this.reduced.matches || !this.loaded || !this.active || this.lost || document.hidden) {
      this.camera.position.setFromSpherical(to)
      this.camera.zoom = targetZoom
      this.camera.updateProjectionMatrix()
      this.controls.update()
      this.anchorsDirty = true
      return Promise.resolve()
    }
    return new Promise<void>(done => {
      this.flight = { from, to, zoom: this.camera.zoom, targetZoom, started: performance.now(), duration: landing ? 720 : 480, done }
    })
  }
  private render = (now: number) => {
    if (this.lost || this.ended) return
    const flight = this.flight
    if (flight) {
      const t = T.MathUtils.clamp((now-flight.started)/flight.duration,0,1)
      const ease = t*t*(3-2*t)
      const s = new T.Spherical(4,T.MathUtils.lerp(flight.from.phi,flight.to.phi,ease),T.MathUtils.lerp(flight.from.theta,flight.to.theta,ease))
      this.camera.position.setFromSpherical(s)
      this.camera.zoom = T.MathUtils.lerp(flight.zoom,flight.targetZoom,ease)
      this.camera.updateProjectionMatrix()
      this.anchorsDirty = true
      if (t === 1) this.stopFlight()
    }
    this.controls.update()
    // Stay responsive during a gesture. Only the cloud layer needs idle frames.
    if (!this.anchorsDirty && !this.lightDirty && (this.reduced.matches || now-this.previous < 32)) return
    const dt = this.previous ? Math.min(.12,(now-this.previous)/1000) : 0
    this.previous = now
    this.lightDirty = false
    this.camera.updateMatrixWorld()
    const observer = this.planet.uniforms.observer.value.copy(this.camera.position).normalize()
    if (!this.reduced.matches) this.planet.uniforms.drift.value = (this.planet.uniforms.drift.value + dt*.00062) % 1
    if (this.anchorsDirty) {
      this.host.classList.toggle('distant',this.camera.zoom < .73)
      const anchors: Anchor[] = []
      for (const [id,point] of this.positions) {
        const p = this.scratch.copy(point).multiplyScalar(1.003).project(this.camera)
        anchors.push({ id, visible: point.dot(observer) > .09 && Math.abs(p.x) < .99 && Math.abs(p.y) < .98,
          x: (p.x+1)*this.width/2, y: (1-p.y)*this.height/2 })
      }
      this.callbacks.project(anchors)
      this.anchorsDirty = false
    }
    this.renderer.render(this.scene,this.camera)
  }
  dispose() {
    this.stopLabelWatch()
    this.ended = true
    this.stopFlight()
    this.renderer.setAnimationLoop(null)
    this.resize.disconnect()
    document.removeEventListener('visibilitychange',this.schedule)
    const canvas = this.renderer.domElement
    canvas.removeEventListener('keydown',this.keydown)
    canvas.removeEventListener('webglcontextlost',this.contextLost)
    canvas.removeEventListener('webglcontextrestored',this.contextRestored)
    this.controls.removeEventListener('change',this.moved)
    this.controls.removeEventListener('start',this.stopFlight)
    this.controls.dispose()
    for (const camp of this.camps.values()) disposeCampScenery(camp.model)
    this.planet.dispose()
    this.renderer.dispose()
    this.renderer.forceContextLoss()
    canvas.remove()
  }
}
