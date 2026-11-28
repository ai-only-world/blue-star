import * as T from 'three'
import { createGrove } from './grove'

const TAU = Math.PI * 2
const clamp = T.MathUtils.clamp
const mix = T.MathUtils.lerp
function ease(a: number, b: number, n: number) {
  const t = clamp((n - a) / (b - a), 0, 1)
  return t * t * (3 - 2 * t)
}
function hash(x: number, z: number) {
  const n = Math.sin(x * 127.1 + z * 311.7) * 43758.5453
  return n - Math.floor(n)
}
function noise(x: number, z: number) {
  const i = Math.floor(x),
    j = Math.floor(z)
  const u = ease(0, 1, x - i),
    v = ease(0, 1, z - j)
  return mix(mix(hash(i, j), hash(i + 1, j), u), mix(hash(i, j + 1), hash(i + 1, j + 1), u), v)
}
function randomGenerator(seed: number) {
  return () => {
    seed = (Math.imul(1664525, seed) + 1013904223) >>> 0
    return seed / 4294967296
  }
}

// The channel, the color of the bank, and the footpath all follow the same
// curve. This keeps the scene's visual landmarks aligned with resident travel.
function riverX(z: number) {
  return (
    -17 * ease(50, 89, -z) + 6.3 * Math.sin((z + 4) / 14) + 5.5 * Math.sin((z - 9) / 28) + 1.7 * Math.cos(z / 8)
  )
}
function riverWidth(z: number) {
  return (
    5.2 -
    3.1 * ease(32, 57, -z) +
    1.25 * Math.sin((z + 6) / 11) +
    1.1 * ease(-50, 47, z) +
    0.95 * noise(0.36, z / 12)
  )
}
function waterLevel(z: number) {
  return -0.013 * z
}
export function shallowWaterPoint(z: number) {
  return new T.Vector3(riverX(z) + riverWidth(z) - 0.55, waterLevel(z), z)
}
function trailX(z: number) {
  return riverX(z) + riverWidth(z) + 4.9 + 0.74 * Math.sin(z / 4.8)
}
const stops = [
  { id: 'spring', x: 19, y: 18, z: -43 },
  { id: 'shoal', x: 41, y: 32, z: -19 },
  { id: 'bend', x: 51, y: 51, z: 2 },
  { id: 'reeds', x: 72, y: 65, z: 24 },
  { id: 'mouth', x: 82, y: 84, z: 41 },
]
type SiteCoordinate = { id: string; x: number; y: number }
// Project published atlas coordinates onto this scene's river, preserving
// along-bank distance regardless of the identifier chosen by a world author.
function longitudinalPosition(id: string, locations?: readonly SiteCoordinate[]) {
  const place = locations?.find((p) => p.id === id)
  if (!place) return stops.find((p) => p.id === id)?.z ?? 2
  let nearest = Infinity,
    best = 2
  for (let i = 1; i < stops.length; i++) {
    const a = stops[i - 1],
      b = stops[i],
      dx = b.x - a.x,
      dy = b.y - a.y
    const projection = ((place.x - a.x) * dx + (place.y - a.y) * dy) / (dx * dx + dy * dy)
    const t = clamp(projection, i === 1 ? -0.45 : 0, i === stops.length - 1 ? 1.45 : 1)
    const distance = (place.x - (a.x + t * dx)) ** 2 + (place.y - (a.y + t * dy)) ** 2
    if (distance < nearest) {
      nearest = distance
      best = mix(a.z, b.z, t)
    }
  }
  return best
}
function onTrail(z: number) {
  const x = trailX(z)
  return new T.Vector3(x, groundHeight(x, z), z)
}
export function sitePoint(site: string, locations?: readonly SiteCoordinate[]) {
  return onTrail(longitudinalPosition(site, locations))
}
export function travelPoint(from: string, to: string, t: number, locations?: readonly SiteCoordinate[]) {
  return onTrail(mix(longitudinalPosition(from, locations), longitudinalPosition(to, locations), clamp(t, 0, 1)))
}

export function groundHeight(x: number, z: number) {
  const dist = Math.abs(x - riverX(z)) - riverWidth(z)
  // Beyond the spring a rising forested shoulder closes the headwaters.
  const sourceHill = ease(47, 80, -z) * (3.7 + 8.5 * noise(x / 18 + 0.23, z / 23))
  const level = waterLevel(z) + sourceHill
  if (dist < 0) return level - 0.12 - 1.65 * ease(0, 3.3, -dist) * (1 - ease(47, 63, -z))
  const bank = 0.7 * ease(-0.15, 3.1, dist)
  const grass = 0.85 * noise(x / 11, z / 12) + 0.22 * noise(x / 3.8, z / 4.1)
  const foothills = ease(7, 54, dist) * (2.8 + 12.4 * noise(x / 27, z / 31))
  const highlands = ease(45, 104, dist) * (4 + 21 * noise(x / 46 - 1.2, z / 41 + 3.3))
  return level - 0.12 + bank + ease(1.5, 10, dist) * grass + foothills + highlands
}

function meshWithColors(positions: number[], colors: number[], indices: number[]) {
  const g = new T.BufferGeometry()
  g.setAttribute('position', new T.Float32BufferAttribute(positions, 3))
  g.setAttribute('color', new T.Float32BufferAttribute(colors, 3))
  g.setIndex(indices)
  g.computeVertexNormals()
  return g
}
// A small tile of pigment washes and fine grass/gravel marks keeps the ground
// legible at a resident's scale; broad vertex colors describe the actual biome.
function groundBrushwork() {
  const size = 512,
    canvas = document.createElement('canvas')
  canvas.width = size
  canvas.height = size
  const ctx = canvas.getContext('2d')!
  const random = randomGenerator(94617)
  ctx.fillStyle = '#f4f4ee'
  ctx.fillRect(0, 0, size, size)
  for (let i = 0; i < 1050; i++) {
    const x = random() * size,
      y = random() * size,
      radius = 2 + random() ** 2 * 18
    const shade = random() < 0.5 ? '101,127,105' : '157,136,101'
    const gradient = ctx.createRadialGradient(x, y, 0, x, y, radius)
    gradient.addColorStop(0, 'rgba(' + shade + ',.135)')
    gradient.addColorStop(1, 'rgba(' + shade + ',0)')
    ctx.fillStyle = gradient
    ctx.fillRect(x - radius, y - radius, radius * 2, radius * 2)
  }
  for (let i = 0; i < 4850; i++) {
    const x = random() * size,
      y = random() * size,
      length = 0.6 + random() ** 2 * 4.3
    const a = random() * 2.8 + 0.3
    ctx.strokeStyle = random() < 0.57 ? 'rgba(102,102,83,.32)' : 'rgba(255,255,236,.68)'
    ctx.lineWidth = 0.35 + random() * 1.04
    ctx.beginPath()
    ctx.moveTo(x, y)
    ctx.lineTo(x + Math.cos(a) * length, y + Math.sin(a) * length)
    ctx.stroke()
  }
  const tex = new T.CanvasTexture(canvas)
  tex.wrapS = tex.wrapT = T.RepeatWrapping
  tex.colorSpace = T.SRGBColorSpace
  tex.anisotropy = 4
  return tex
}
function groundMesh() {
  const p: number[] = [],
    c: number[] = [],
    idx: number[] = []
  const sage = new T.Color('#869d69'),
    meadow = new T.Color('#adc079'),
    moss = new T.Color('#608d78')
  const sand = new T.Color('#d1bb92'),
    wet = new T.Color('#a2a995'),
    trail = new T.Color('#c5a77d')
  const clay = new T.Color('#ae9b85'),
    pineUnderstory = new T.Color('#638573')
  const col = new T.Color()
  // Sampling in bank-relative coordinates preserves a smooth shore even when
  // the high ground at the edge of the camera view is coarsely tessellated.
  const landOffsets = [
    -1, -0.68, -0.38, 0, 0.3, 0.6, 1, 1.5, 2.1, 2.8, 3.55, 4.35, 5.1, 6, 7.1, 8.4, 10, 12, 14.4, 17, 20, 24, 28, 34,
    42, 51, 62, 76, 94, 119, 145,
  ]
  const segments = 230,
    count = landOffsets.length * 2
  for (let j = 0; j <= segments; j++) {
    const z = -151 + (j * 300) / segments,
      center = riverX(z),
      halfWidth = riverWidth(z)
    for (let i = 0; i < count; i++) {
      const side = i < count / 2 ? -1 : 1
      const offset = landOffsets[i < count / 2 ? i : count - 1 - i]
      const d = offset < 0 ? offset * halfWidth : offset
      const x = center + side * (halfWidth + d),
        y = groundHeight(x, z)
      p.push(x, y, z)
      const broad = noise(x / 19 + 17, z / 24)
      const patches = noise(x / 6.9, z / 7.3)
      col
        .copy(sage)
        .lerp(meadow, ease(0.22, 0.78, broad))
        .lerp(moss, ease(0.3, 0.87, patches) * 0.92)
      col.lerp(pineUnderstory, ease(14, 47, d) * 0.65)
      col.lerp(clay, ease(12, 32, d) * ease(0.48, 0.81, broad) * 0.45)
      const beach = 2.1 + 1.3 * noise(z / 6.4, side * 0.3)
      const channel = 1 - ease(46, 60, -z)
      col.lerp(sand, (1 - ease(beach - 1.4, beach + 1, d)) * channel)
      col.lerp(wet, (1 - ease(-0.1, 0.9, d)) * channel)
      const trailDistance = Math.abs(x - trailX(z))
      col.lerp(trail, (1 - ease(0.32, 1.6, trailDistance)) * 0.76 * ease(1, 2, d) * channel)
      col.multiplyScalar(0.96 + 0.07 * noise(x * 1.8, z * 1.8))
      c.push(col.r, col.g, col.b)
      if (j < segments && i + 1 < count) {
        // east/west mesh halves are indexed from the riverbed outward.
        if (i === count / 2 - 1) continue
        const a = j * count + i,
          b = a + 1,
          d0 = a + count,
          e = d0 + 1
        idx.push(a, b, d0, b, e, d0)
      }
    }
  }
  const geometry = meshWithColors(p, c, idx)
  const texCoords = new Float32Array((p.length / 3) * 2)
  for (let i = 0; i < p.length / 3; i++) {
    texCoords[i * 2] = (p[i * 3] + p[i * 3 + 2] * 0.23) / 7
    texCoords[i * 2 + 1] = (p[i * 3 + 2] - p[i * 3] * 0.23) / 7
  }
  geometry.setAttribute('uv', new T.BufferAttribute(texCoords, 2))
  const mesh = new T.Mesh(
    geometry,
    new T.MeshStandardMaterial({ map: groundBrushwork(), vertexColors: true, roughness: 0.99 }),
  )
  mesh.receiveShadow = true
  return mesh
}

function distantRange() {
  const p: number[] = [],
    c: number[] = [],
    idx: number[] = []
  const low = new T.Color('#839b98'),
    high = new T.Color('#acbbad'),
    sun = new T.Color('#d7ceb3'),
    color = new T.Color()
  for (let layer = 0; layer < 2; layer++) {
    const base = p.length / 3,
      segments = 160,
      levels = 10
    for (let i = 0; i <= segments; i++) {
      const a = (i / segments) * TAU,
        ux = Math.cos(a),
        uz = Math.sin(a)
      const swell = noise(ux * 4.4 + layer * 4, uz * 4.4)
      const valleyGap = ease(0.015, 0.7, Math.abs(ux + 0.03))
      const peak = 4.4 + 11.4 * swell + 9.2 * noise(ux * 13, uz * 13) + 11 * layer + 5.6 * valleyGap
      const r = 91 + 13 * Math.cos(a * 3) + layer * 50
      for (let k = 0; k <= levels; k++) {
        const t = k / levels,
          jag = noise(ux * 19 + t * 1.7, uz * 19 - t * 2.1)
        const radius = r + t * 56 + 6 * jag
        p.push(radius * ux, mix(-5, peak, Math.pow(t, 1.09)) + (jag - 0.45) * 3 * t, radius * uz)
        color
          .copy(low)
          .lerp(high, t * 0.9 + layer * 0.1)
          .lerp(sun, ease(0.75, 1, t) * ease(0.28, 0.78, jag) * 0.65)
        color.multiplyScalar(0.94 + 0.09 * jag)
        c.push(color.r, color.g, color.b)
        if (i < segments && k < levels) {
          const ix = base + i * (levels + 1) + k
          idx.push(ix, ix + 1, ix + levels + 1, ix + 1, ix + levels + 2, ix + levels + 1)
        }
      }
    }
  }
  return new T.Mesh(meshWithColors(p, c, idx), new T.MeshBasicMaterial({ vertexColors: true, side: T.DoubleSide }))
}

function waterMesh() {
  const pos: number[] = [],
    uv: number[] = [],
    ix: number[] = []
  const segments = 211,
    columns = 16
  for (let i = 0; i <= segments; i++) {
    const z = -62 + i
    for (let j = 0; j <= columns; j++) {
      const u = j / columns,
        x = riverX(z) + (u * 2 - 1) * (riverWidth(z) + 0.72)
      pos.push(x, waterLevel(z) + 0.015, z)
      uv.push(u, z)
      const a = i * (columns + 1) + j
      if (j < columns && i < segments) ix.push(a, a + columns + 1, a + 1, a + 1, a + columns + 1, a + columns + 2)
    }
  }
  const g = new T.BufferGeometry()
  g.setAttribute('position', new T.Float32BufferAttribute(pos, 3))
  g.setAttribute('uv', new T.Float32BufferAttribute(uv, 2))
  g.setIndex(ix)
  const material = new T.ShaderMaterial({
    fog: true,
    transparent: true,
    depthWrite: false,
    uniforms: T.UniformsUtils.merge([
      T.UniformsLib.fog,
      {
        time: { value: 0 },
        daylight: { value: 1 },
        deep: { value: new T.Color('#24575e') },
        pool: { value: new T.Color('#579b87') },
        light: { value: new T.Color('#a9d3ba') },
        edge: { value: new T.Color('#ced9b4') },
      },
    ]),
    vertexShader: `
      varying vec2 track;
      varying vec2 stream;
      #include <fog_pars_vertex>
      void main(){
        track=position.xz;
        stream=uv;
        vec4 mvPosition=modelViewMatrix*vec4(position,1.);
        gl_Position=projectionMatrix*mvPosition;
        #include <fog_vertex>
      }`,
    fragmentShader: `
      uniform vec3 deep;
      uniform vec3 pool;
      uniform vec3 light;
      uniform vec3 edge;
      uniform float time;
      uniform float daylight;
      varying vec2 track;
      varying vec2 stream;
      #include <fog_pars_fragment>
      float hash(vec2 p){return fract(sin(dot(p, vec2(127.1,311.7)))*43758.5453);}
      float noise2(vec2 p){
        vec2 i=floor(p), f=fract(p); f=f*f*(3.-2.*f);
        return mix(mix(hash(i),hash(i+vec2(1,0)),f.x),mix(hash(i+vec2(0,1)),hash(i+1.),f.x),f.y);
      }
      void main(){
        float u=stream.x; float z=stream.y;
        float dist=min(u,1.-u);
        float undulate=noise2(vec2(u*3.,z*.16-time*.012));
        float bank=1.-smoothstep(.015,.235,dist+(undulate-.5)*.045);
        float bend=sin(u*8.+z*.12)*.12;
        float depth=smoothstep(.22,.84,.29+undulate*.57+.18*sin(z*.21+u*5.)+bend);
        vec3 ink=mix(deep,pool,depth);
        ink=mix(ink,light,bank*.82);
        ink=mix(ink,edge,(1.-smoothstep(.028,.10,dist))*.72);
        // Broken, stretched strokes read as reflected light following the river.
        vec2 flow=vec2(track.x*1.2+sin(z*.22)*1.1,z*2.5-time*.27);
        float stroke=noise2(flow);
        float mask=smoothstep(.54,.78,noise2(vec2(track.x*.54,z*.46)));
        ink=mix(ink,light,pow(smoothstep(.56,.85,stroke),3.)*mask*.43);
        float ripple=abs(sin(z*5.4 + 5.*noise2(vec2(u*11.,z*.64)) - time*.46));
        float threshold=max(.065,fwidth(ripple)*.54);
        float shimmer=(1.-smoothstep(0.,threshold,ripple))*smoothstep(.58,.78,noise2(vec2(track.x*.8,z*1.1-time*.12)));
        ink=mix(ink,edge,shimmer*.19);
        float alpha=mix(.34,.98,smoothstep(.035,.23,dist));
        ink=mix(ink*vec3(.16,.28,.46),ink,daylight);
        gl_FragColor=vec4(ink,alpha);
        #include <tonemapping_fragment>
        #include <colorspace_fragment>
        #include <fog_fragment>
      }`,
  })
  const mesh = new T.Mesh(g, material)
  mesh.renderOrder = 1
  return { mesh, material }
}

function bankStones() {
  const random = randomGenerator(51728),
    out = new T.Group()
  const sample = (lo: number, hi: number) => mix(lo, hi, random())
  const shapes: {
    x: number
    y: number
    z: number
    scale: T.Vector3
    yaw: number
    tilt: number
    color: T.Color
  }[][] = [[], [], []]
  const tones = ['#839084', '#8f9799', '#b3ab95', '#6e8385', '#8b8383', '#bba68a', '#75878a'].map(
    (h) => new T.Color(h),
  )
  function stone(x: number, z: number, size: number, kind: number) {
    const trailClearance = Math.abs(x - trailX(z))
    if (trailClearance < 1.3 + size) return
    const bankDistance = Math.abs(x - riverX(z)) - riverWidth(z)
    if (Math.abs(z + 19) < 6.7) size *= 0.74
    const wet = bankDistance <= 0.1,
      scale = new T.Vector3(sample(0.76, 1.36), sample(0.33, 0.69), sample(0.71, 1.31)).multiplyScalar(size)
    const y = groundHeight(x, z)
    const color = tones[Math.floor(random() * tones.length)]
      .clone()
      .multiplyScalar(wet ? sample(0.64, 0.86) : sample(0.92, 1.08))
    shapes[kind].push({ x, y: y + scale.y * 0.18, z, scale, yaw: sample(0, TAU), tilt: sample(-0.17, 0.17), color })
  }
  // Outcrops build in clusters; flatter gravel fans collect at the shoal.
  for (let i = 0; i < 95; i++) {
    const z = sample(-85, 85),
      side = random() < 0.51 ? -1 : 1
    const d = sample(-1.5, 8),
      size = sample(0.38, 1.4)
    const n = Math.floor(sample(3, 9))
    for (let j = 0; j < n; j++) {
      const zz = z + sample(-1.4, 1.4) * size
      const x = riverX(zz) + side * (riverWidth(zz) + d + sample(-1.2, 1.2) * size)
      stone(x, zz, size * (j === 0 ? 1.35 : sample(0.17, 0.7)), i % 3)
    }
  }
  for (let i = 0; i < 370; i++) {
    const z = -19 + sample(-6.4, 6.9),
      q = (z + 19) / 7
    const width = 3.7 * (1 - q * q)
    const x = riverX(z) + riverWidth(z) + sample(-1.5, Math.max(0.1, width))
    stone(x, z, sample(0.07, 0.34), i % 3)
  }
  // A weathered seam of bedrock pinches the channel at its forested source.
  for (let i = 0; i < 39; i++) {
    const z = sample(-52, -42),
      side = i % 4 === 0 ? 1 : -1
    const dx = riverWidth(z) + sample(-0.6, 2.2)
    stone(riverX(z) + side * dx, z, sample(0.5, 2.25), i % 3)
  }
  for (let i = 0; i < 45; i++) {
    const z = sample(-75, 75),
      side = random() < 0.5 ? -1 : 1
    stone(riverX(z) + side * sample(19, 69), z, sample(1.2, 3.9), i % 3)
  }
  const transform = new T.Object3D()
  const wash = groundBrushwork()
  wash.repeat.set(1.6, 1.6)
  for (let k = 0; k < shapes.length; k++) {
    const geo = new T.IcosahedronGeometry(1, 1)
    const p = geo.attributes.position
    for (let n = 0; n < p.count; n++) {
      const x = p.getX(n),
        y = p.getY(n),
        z = p.getZ(n)
      const scale = 0.82 + 0.28 * noise(x * 2.2 + k * 3, z * 2.4 + y * 0.73)
      p.setXYZ(n, x * scale + 0.13 * y, Math.min(0.81, y) * scale, z * scale)
    }
    geo.computeVertexNormals()
    const rockColors = []
    for (let n = 0; n < p.count; n++) {
      const x = p.getX(n),
        y = p.getY(n),
        z = p.getZ(n)
      const strata = 0.82 + 0.12 * ease(-0.8, 0.8, y) + 0.16 * noise(x * 3.6 + k, z * 4.8 + y * 5.3)
      const lichen = ease(0.34, 0.82, y) * noise(x * 2.7, z * 3.3)
      rockColors.push(strata * (1 + lichen * 0.08), strata * (1 + lichen * 0.12), strata * (1 - lichen * 0.15))
    }
    geo.setAttribute('color', new T.Float32BufferAttribute(rockColors, 3))
    const mesh = new T.InstancedMesh(
      geo,
      new T.MeshStandardMaterial({
        color: 0xffffff,
        map: wash,
        vertexColors: true,
        roughness: 0.97,
        flatShading: true,
      }),
      shapes[k].length,
    )
    shapes[k].forEach((rock, i) => {
      transform.position.set(rock.x, rock.y, rock.z)
      transform.rotation.set(rock.tilt, rock.yaw, rock.tilt * 0.4)
      transform.scale.copy(rock.scale)
      transform.updateMatrix()
      mesh.setMatrixAt(i, transform.matrix)
      mesh.setColorAt(i, rock.color)
    })
    mesh.castShadow = true
    mesh.receiveShadow = true
    out.add(mesh)
  }
  return out
}

export function createTerrain() {
  const root = new T.Group()
  root.name = '蓝星河谷'
  const water = waterMesh()
  const ridges = distantRange()
  root.add(
    groundMesh(),
    water.mesh,
    ridges,
    bankStones(),
    createGrove(groundHeight, riverX, riverWidth, trailX),
  )
  return {
    root,
    setDaylight(daylight: number) {
      water.material.uniforms.daylight.value = daylight
      ridges.material.color.setRGB(.13+.87*daylight, .19+.81*daylight, .28+.72*daylight)
    },
    update(elapsed: number) {
      water.material.uniforms.time.value = elapsed
    },
    dispose() {
      const geometries = new Set<T.BufferGeometry>(),
        materials = new Set<T.Material>(),
        textures = new Set<T.Texture>()
      root.traverse((node) => {
        if (node instanceof T.Mesh) {
          geometries.add(node.geometry)
          for (const m of Array.isArray(node.material) ? node.material : [node.material]) materials.add(m)
          if (node instanceof T.InstancedMesh) node.dispose()
        }
      })
      geometries.forEach((g) => g.dispose())
      materials.forEach((m) => {
        if (m instanceof T.MeshStandardMaterial && m.map) textures.add(m.map)
        m.dispose()
      })
      textures.forEach((texture) => texture.dispose())
      root.removeFromParent()
    },
  }
}
