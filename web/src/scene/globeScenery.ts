import * as T from 'three'
import { terrainAt } from './globeTerrain'
import { riverChannel } from './riverAtlas'

type Specimen = { matrix: T.Matrix4; color: T.Color }
type Lighting = { sun: T.IUniform<T.Vector3>; observer: T.IUniform<T.Vector3> }

function pineGeometry() {
  const points: number[] = [], colors: number[] = []
  const face = (a: number[], b: number[], c: number[], shade: number) => {
    points.push(...a,...b,...c)
    for (const p of [a,b,c]) {
      const light = shade*(.86+.19*p[1])
      colors.push(light*.96,light,light*.94)
    }
  }
  for (let tier=0; tier<3; tier++) {
    const bottom = .07+tier*.23, radius = .37-tier*.083, y = bottom+.51-tier*.025
    const ring = Array.from({length:10},(_,i) => {
      const angle = i*Math.PI/5+tier*1.7
      const r = radius*(i%2 ? .72 : 1)
      return [Math.cos(angle)*r,bottom+(i%2 ? .063 : 0),Math.sin(angle)*r]
    })
    for (let i=0; i<ring.length; i++) {
      const p = ring[i], q = ring[(i+1)%ring.length]
      face([.01,y,-.008],q,p,.94+(i%3)*.032)
      face([0,bottom+.09,0],p,q,.67)
    }
  }
  const g = new T.BufferGeometry()
  g.setAttribute('position',new T.Float32BufferAttribute(points,3))
  g.setAttribute('color',new T.Float32BufferAttribute(colors,3))
  g.computeVertexNormals()
  return g
}

function roundedGeometry(stone: boolean) {
  const g = new T.IcosahedronGeometry(1,stone ? 0 : 1)
  const p = g.getAttribute('position'), c: number[] = []
  for (let i=0; i<p.count; i++) {
    const x=p.getX(i), y=p.getY(i), z=p.getZ(i)
    const lobe = 1+.095*Math.sin(6*x+2*y)*Math.cos(5*z-2*y)
    if (stone) p.setXYZ(i,x*.67*lobe+y*.10, .23+Math.min(.8,y)*.40, z*.51*lobe)
    else p.setXYZ(i,x*.49*lobe+y*.055, .52+y*.44*lobe,z*.455*lobe)
    const shade = (stone ? .92 : .81) + (y+1)*(stone ? .075 : .13)
    c.push(shade*(1+.024*y),shade,shade*(1-.035*y))
  }
  g.setAttribute('color',new T.Float32BufferAttribute(c,3))
  g.computeVertexNormals()
  return g
}

const sceneryVertex = `
  uniform vec3 sun;
  uniform vec3 observer;
  varying vec3 tint;
  void main() {
    vec3 n = normalize(instanceMatrix[3].xyz);
    mat3 basis = mat3(instanceMatrix);
    vec3 facet = normalize(basis*normal);
    float solar = dot(n,sun);
    float day = smoothstep(-.27,.43,solar);
    float light = .70+.23*max(0.,dot(facet,sun))+.17*max(0.,dot(facet,normalize(vec3(-.57,.77,.29))));
    vec3 hue = instanceColor*color;
    tint = mix(hue*vec3(.35,.46,.56)+vec3(.006,.016,.030),hue*light,day);
    float rim = pow(1.-max(0.,dot(n,observer)),3.);
    tint = mix(tint,mix(vec3(.10,.17,.25),vec3(.46,.65,.71),day),rim*.61);
    gl_Position = projectionMatrix*modelViewMatrix*instanceMatrix*vec4(position,1.);
  }`

export function globeScenery(lighting: Lighting) {
  const root = new T.Group()
  const pines: Specimen[] = [], crowns: Specimen[] = [], rocks: Specimen[] = []
  let seed = 923479
  const random = () => ((seed=(Math.imul(seed,1664525)+1013904223)>>>0)/4294967296)
  const up = new T.Vector3(0,1,0), radial = new T.Vector3(), object = new T.Object3D()
  const palette = (colors: string[]) => colors.map(c=>new T.Color(c).convertLinearToSRGB())
  const spruce = palette(['#285a44','#386d4e','#467650','#3e6950'])
  const leaf = palette(['#58824e','#6e8a47','#749454','#5e8959','#89974f'])
  const bloom = palette(['#a77e75','#a48964','#b2a562'])
  const shale = palette(['#807e6b','#969582','#aaa58f','#777e75'])
  function place(list: Specimen[], land: ReturnType<typeof terrainAt>, height: number, tones: T.Color[]) {
    radial.set(land.x,land.y,land.z)
    object.position.copy(radial).multiplyScalar(1+land.height-.00028)
    object.quaternion.setFromUnitVectors(up,radial)
    object.rotateY(random()*Math.PI*2)
    object.scale.setScalar(height)
    object.updateMatrix()
    const color = tones[Math.floor(random()*tones.length)].clone().multiplyScalar(.90+.19*random())
    list.push({matrix:object.matrix.clone(), color})
  }
  // A jittered survey grid avoids rows. Habitat, not camera distance,
  // decides where groves end, where meadows open and where rock is exposed.
  const columns = 283, rows = 165
  for (let row=0; row<rows; row++) {
    for (let column=0; column<columns; column++) {
      const u=(column+random())/columns, v=(row+random())/rows
      const land=terrainAt(u,v)
      if (land.shore < .002 || Math.abs(land.y) > .87) continue
      const draw=random()
      if (draw < .90*land.woods**1.60 + .010 && land.rock < .81) {
        const size=(.0052+.0085*random())*(.82+.33*land.wet)
        if (random() < .80-.55*land.wet) place(pines,land,size*1.30,spruce)
        else place(crowns,land,size,land.wet>.73 && draw<.14 ? bloom : leaf)
      } else if (draw > .96-.12*land.rock && land.shore>.007) {
        place(rocks,land,.0018+.0063*random()**2,shale)
      }
    }
  }
  // Gravel fans follow the same banks as the water and the five locations.
  for (let i=0; i<570; i++) {
    const v=.131+random()*.500, channel=riverChannel(v)
    const u=channel.center+(random()<.5 ? -1 : 1)*(channel.width+.0006+random()**2*.010)
    const land=terrainAt(u,v)
    if (land.shore>.0002) place(rocks,land,.0013+random()**2*.0046,shale)
  }
  const material = new T.ShaderMaterial({
    uniforms: lighting, vertexColors:true, vertexShader:sceneryVertex,
    fragmentShader:'varying vec3 tint; void main(){ gl_FragColor=vec4(tint,1.); }',
  })
  function batch(geometry: T.BufferGeometry, list: Specimen[]) {
    const mesh = new T.InstancedMesh(geometry,material,list.length)
    list.forEach(({matrix,color},i) => { mesh.setMatrixAt(i,matrix); mesh.setColorAt(i,color) })
    root.add(mesh)
    return mesh
  }
  const trees = [batch(pineGeometry(),pines),batch(roundedGeometry(false),crowns)]
  const stone = batch(roundedGeometry(true),rocks)
  const shadeGeometry = new T.PlaneGeometry(2,2)
  const shadeMaterial = new T.ShaderMaterial({
    uniforms: lighting, transparent:true, depthWrite:false,
    vertexShader:`
      uniform vec3 sun;
      varying vec2 disk;
      varying float strength;
      void main() {
        vec3 base=instanceMatrix[3].xyz, n=normalize(base);
        float size=length(instanceMatrix[1].xyz);
        float elevation=dot(n,sun);
        vec3 projected=n*elevation-sun;
        float reach=length(projected);
        vec3 along=reach>.001 ? projected/reach : normalize(instanceMatrix[0].xyz);
        vec3 across=normalize(cross(n,along));
        vec3 shadow=base+n*.00048+size*(along*((position.y+1.)*.42*reach + position.y*.29)+across*position.x*.38);
        disk=position.xy;
        strength=.13+.20*smoothstep(-.15,.40,elevation);
        gl_Position=projectionMatrix*modelViewMatrix*vec4(shadow,1.);
      }`,
    fragmentShader:`varying vec2 disk; varying float strength;
      void main(){ gl_FragColor=vec4(.051,.092,.073,strength*(1.-smoothstep(.24,1.,dot(disk,disk)))); }`,
    side:T.DoubleSide,
  })
  const shadows = new T.InstancedMesh(shadeGeometry,shadeMaterial,pines.length+crowns.length)
  let index=0
  for (const list of [pines,crowns]) for (const item of list) shadows.setMatrixAt(index++,item.matrix)
  root.add(shadows)
  return { root, dispose() {
    for (const mesh of [...trees,stone,shadows]) { mesh.dispose(); mesh.geometry.dispose() }
    material.dispose(); shadeMaterial.dispose()
  } }
}
