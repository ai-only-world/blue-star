import * as T from 'three'
import type { Location } from '@blue-star/world-sdk'
import { atlasSite, globeAngles } from './riverAtlas'
import { globeTerrain } from './globeTerrain'
import { globeScenery } from './globeScenery'
import surfaceFragment from './globeSurface.glsl?raw'

export function globeNormal(longitude: number, latitude: number, out = new T.Vector3()) {
  const cos = Math.cos(latitude)
  return out.set(Math.sin(longitude)*cos, Math.sin(latitude), Math.cos(longitude)*cos)
}
export function orbitalSite(place: Location) {
  const { u, v } = atlasSite(place)
  const { longitude, latitude } = globeAngles(u,v)
  return globeNormal(longitude, latitude)
}

// Integer lattice gradients stay continuous through the globe's meridian and
// poles. Fine terrain and moving clouds are evaluated directly by WebGL.
const noiseField = `
  vec4 rand4(uvec4 x) {
    x ^= x >> 16u; x *= 0x7feb352du; x ^= x >> 15u; x *= 0x846ca68bu; x ^= x >> 16u;
    return vec4(x >> 8u)*(1./16777216.);
  }
  float valueNoise(vec3 p) {
    ivec3 cell = ivec3(floor(p));
    vec3 f = fract(p); f = f*f*(3.-2.*f);
    const uint dx=15823u, dy=44017u, dz=75619u;
    uint base=uint(cell.x)*dx+uint(cell.y)*dy+uint(cell.z)*dz;
    uvec4 neighbours=base+uvec4(0u,dx,dy,dx+dy);
    vec4 v=mix(rand4(neighbours),rand4(neighbours+dz),f.z);
    return mix(mix(v.x,v.y,f.x),mix(v.z,v.w,f.x),f.y);
  }`
const weatherField = `
  uniform float drift;
  float cover(vec3 n) {
    float angle=drift*6.2831853;
    n.xz=mat2(cos(angle),-sin(angle),sin(angle),cos(angle))*n.xz;
    vec3 p=n*5.8+vec3(1.4,3.9,8.3);
    float weather=valueNoise(p);
    p=p*2.16+vec3(2.,weather*.9,7.);
    float tufts=valueNoise(p);
    float details=valueNoise(p*2.3+tufts);
    float density=.53*weather+.30*tufts+.17*details;
    return smoothstep(.585,.803,density);
  }`
const surfaceVertex = noiseField+weatherField+`
  attribute vec4 landscape;
  uniform vec3 sun;
  varying vec3 radial;
  varying vec3 groundNormal;
  varying vec4 biome;
  varying float cloudMass;
  void main() {
    radial=position; groundNormal=normal; biome=landscape;
    cloudMass=cover(normalize(normalize(position)+sun*.018));
    gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);
  }`
const shellVertex = `
  varying vec3 radial;
  void main(){
    radial=position;
    gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);
  }`
const cloudsVertex = noiseField+weatherField+`
  varying vec3 radial;
  varying float cloudMass;
  void main(){
    radial=position; cloudMass=cover(normalize(position));
    gl_Position=projectionMatrix*modelViewMatrix*vec4(position,1.);
  }`
const cloudsFragment = noiseField+`
  uniform vec3 sun;
  uniform vec3 observer;
  varying vec3 radial;
  varying float cloudMass;
  void main(){
    if(cloudMass<.008) discard;
    vec3 n=normalize(radial);
    float day=smoothstep(-.30,.52,dot(n,sun));
    float rim=pow(1.-max(0.,dot(n,observer)),3.);
    float fine=valueNoise(n*100.+vec3(.3,9.,.7));
    float alpha=smoothstep(.01,.90,cloudMass+(fine-.5)*.085)*(.39+.24*day)*(1.-rim*.65);
    vec3 tint=mix(vec3(.36,.45,.55),vec3(.92,.94,.88),day);
    gl_FragColor=vec4(tint*(.90+.12*fine),alpha);
  }`

const airFragment = `
  uniform vec3 sun;
  uniform vec3 observer;
  varying vec3 radial;
  void main() {
    vec3 n = normalize(radial);
    // Only the sliver of this back-facing shell outside the solid globe
    // survives the depth test. Fade to space at its outer tangent.
    float depth = max(0., -dot(n,observer));
    float column = smoothstep(.015,.205,depth);
    float light = dot(n,sun);
    float day = smoothstep(-.54,.53,light);
    vec3 air = mix(vec3(.16,.32,.51),vec3(.50,.78,.91),day);
    air = mix(air,vec3(.96,.61,.39),1.-smoothstep(0.,.40,abs(light)));
    gl_FragColor = vec4(air,column*(.42+.43*day));
  }`

function surfaceGeometry() {
  const mesh = new T.SphereGeometry(1,448,240)
  const positions = mesh.getAttribute('position'), uv = mesh.getAttribute('uv')
  const data = new Float32Array(positions.count*4)
  const radial = new T.Vector3()
  for (let i=0; i<positions.count; i++) {
    const u=T.MathUtils.clamp(uv.getX(i),0,1), v=1-uv.getY(i)
    const { longitude,latitude }=globeAngles(u,v)
    globeNormal(longitude,latitude,radial)
    const land=globeTerrain(u,v,radial.x,radial.y,radial.z)
    radial.multiplyScalar(1+land.height)
    positions.setXYZ(i,radial.x,radial.y,radial.z)
    const j=i*4
    data[j]=land.shore; data[j+1]=land.woods; data[j+2]=land.rock; data[j+3]=land.wet
  }
  mesh.deleteAttribute('uv')
  mesh.setAttribute('landscape',new T.BufferAttribute(data,4))
  mesh.computeVertexNormals()
  return mesh
}

function starField() {
  let seed = 7733
  const random = () => ((seed = Math.imul(1664525, seed) + 1013904223 >>> 0) / 4294967296)
  const coords = new Float32Array(650 * 3)
  for (let i = 0; i < coords.length; i += 3) {
    coords[i] = random() * 2 - 1
    coords[i + 1] = random() * 2 - 1
    coords[i + 2] = random()
  }
  const geometry = new T.BufferGeometry()
  geometry.setAttribute('position', new T.BufferAttribute(coords, 3))
  const material = new T.ShaderMaterial({
    transparent: true, depthWrite: false, depthTest: true,
    uniforms: { ratio: { value: 1 } },
    vertexShader: `uniform float ratio; varying float power;
      void main(){ power = position.z; gl_PointSize = (.70 + power*1.4)*ratio;
        gl_Position = vec4(position.xy,.999,1.); }`,
    fragmentShader: `varying float power; void main(){
      float dust = 1.-smoothstep(.04,.50,length(gl_PointCoord-.5));
      gl_FragColor = vec4(.74,.85,.93,dust*(.16+.51*power)); }`,
  })
  const stars = new T.Points(geometry, material)
  stars.frustumCulled = false
  stars.renderOrder = -2
  return stars
}

export function createPlanet(renderer: T.WebGLRenderer) {
  const uniforms = {
    sun: { value: new T.Vector3() }, observer: { value: new T.Vector3() }, drift: { value: .035 },
  }
  const ground = new T.Mesh(surfaceGeometry(), new T.ShaderMaterial({
    uniforms, vertexShader:surfaceVertex, fragmentShader:noiseField+surfaceFragment,
  }))
  const shell = new T.SphereGeometry(1,144,80)
  const atmosphere = new T.Mesh(shell,new T.ShaderMaterial({
    uniforms, vertexShader:shellVertex, fragmentShader:airFragment, side:T.BackSide,
    transparent:true, depthWrite:false,
  }))
  atmosphere.scale.setScalar(1.027)
  atmosphere.renderOrder=1
  const overcast = new T.Mesh(shell,new T.ShaderMaterial({
    uniforms, vertexShader:cloudsVertex, fragmentShader:cloudsFragment, transparent:true, depthWrite:false,
  }))
  overcast.scale.setScalar(1.038)
  overcast.renderOrder=2
  const scenery=globeScenery(uniforms)
  const stars=starField()
  stars.material.uniforms.ratio.value=renderer.getPixelRatio()
  const root=new T.Group()
  root.add(stars,ground,scenery.root,atmosphere,overcast)
  return {
    root, uniforms,
    setPixelRatio(ratio: number) { stars.material.uniforms.ratio.value=ratio },
    dispose() {
      scenery.dispose()
      ground.geometry.dispose(); shell.dispose(); stars.geometry.dispose()
      for (const mesh of [ground,atmosphere,overcast,stars]) mesh.material.dispose()
    },
  }
}
