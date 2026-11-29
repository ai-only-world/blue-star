import { globeAngles, riverChannel } from './riverAtlas'

const clamp = (n: number) => Math.min(1, Math.max(0, n))
function smooth(a: number, b: number, x: number) {
  const t = clamp((x-a)/(b-a))
  return t*t*(3-2*t)
}

// A seeded lattice is only used to evaluate the geography. No screen pixels,
// texture coordinates, or camera state enter the terrain/placement functions.
const lattice = new Float32Array(32**3)
let seed = 41677
for (let i = 0; i < lattice.length; i++) {
  seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0
  lattice[i] = seed / 4294967296
}
function corner(x: number, y: number, z: number) {
  return lattice[(x & 31) | ((y & 31) << 5) | ((z & 31) << 10)]
}
function noise(x: number, y: number, z: number) {
  const i = Math.floor(x), j = Math.floor(y), k = Math.floor(z)
  let a = x-i, b = y-j, c = z-k
  a = a*a*(3-2*a); b = b*b*(3-2*b); c = c*c*(3-2*c)
  const p = corner(i,j,k)*(1-a) + corner(i+1,j,k)*a
  const q = corner(i,j+1,k)*(1-a) + corner(i+1,j+1,k)*a
  const r = corner(i,j,k+1)*(1-a) + corner(i+1,j,k+1)*a
  const s = corner(i,j+1,k+1)*(1-a) + corner(i+1,j+1,k+1)*a
  return (p*(1-b)+q*b)*(1-c) + (r*(1-b)+s*b)*c
}

function oval(x: number, y: number, cx: number, cy: number, rx: number, ry: number) {
  return rx * (1 - Math.sqrt(((x-cx)/rx)**2 + ((y-cy)/ry)**2))
}

export function globeTerrain(u: number, v: number, x: number, y: number, z: number) {
  const continent = noise(x*2.8+6, y*2.8+15, z*2.8+11)
  const broad = noise(x*8+2, y*8+5, z*8+2)
  const hills = noise(x*27+7, y*27+9, z*27+2)
  const folds = noise(x*68+10, y*68+1, z*68+7)
  const grain = noise(x*145+2, y*145+8, z*145+11)
  const irregular = (broad-.5)*.083 + (hills-.5)*.032 + (folds-.5)*.012 + (grain-.5)*.003
  const worldCoast = (continent-.49)*.47 + irregular
  const region = smooth(.025,.16,u)*smooth(.015,.13,1-u)*smooth(.025,.13,v)*smooth(.022,.16,1-v)
  let shore = worldCoast
  let bank = 1
  if (region > 0) {
    const c = riverChannel(v)
    const headland = .514 + .113*Math.cos((v-.15)*8.6) + .137*Math.exp(-((v-.478)**2)/.0043)
      + .138*smooth(.54,.76,v) + .035*Math.sin(v*32+.5)
    const mainland = Math.min(headland - u, (v-.057)*.81, (.935-v)*.86, u-.064)
    const east = oval(u + .036*Math.sin(v*18),v,.854,.25,.096,.336)
    const islands = Math.max(oval(u,v,.676,.305,.039,.09), oval(u,v,.683,.533,.031,.045),
      oval(u,v,.738,.612,.046,.082), oval(u,v,.829,.771,.089,.102))
    // A broad floodplain tapers into the estuary. Its outline is independent
    // of the river's two banks so bends can cut into it naturally.
    const floodplain = oval(u-(v-.51)*.50,v,.444,.552,.133,.125)
    const localCoast = Math.max(mainland,east,islands,floodplain) + irregular
    shore += (localCoast - worldCoast)*region
    const channel = Math.abs(u-c.center) - c.width
    const riverEnd = Math.max((.114-v)*.82, (v-.702)*.94)
    bank = Math.max(channel,riverEnd)
    shore = Math.min(shore, bank + (1-region)*.65)
  }

  // Folded ranges have branching crests, broad foothills and exposed faces.
  const spine = 1 - Math.abs(2*noise(x*11+broad*1.8, y*11+5, z*11+9)-1)
  const range = smooth(.43,.82,broad*.75+continent*.25)
  const tributary = 1-Math.abs(2*noise(x*38+spine*.8,y*38+2,z*38+1)-1)
  const ridge = range*(.15+.55*spine**4+.22*tributary**3+.08*(1-Math.abs(hills*2-1))**3)
  const inland = smooth(0,.030,shore)
  const bed = .0011 + .0039*hills + .0024*folds + .031*ridge
  const height = shore > 0 ? inland*bed + .007*smooth(.025,.14,shore)*broad : 0
  const wet = noise(x*9+13,y*9+9,z*9+20)*.68 + hills*.32
  const rock = smooth(.25,.65,ridge+.18*folds) * inland
  const woods = smooth(.35,.64,wet+.065*folds-.14*rock) *
    smooth(.001,.012,shore) * (1-.82*rock) * (1-smooth(.82,.96,Math.abs(y)))
  return { shore, height, woods, rock, wet, bank }
}

export function terrainAt(u: number,v: number) {
  const { longitude, latitude } = globeAngles(u,v)
  const cos = Math.cos(latitude)
  const x = Math.sin(longitude)*cos, y = Math.sin(latitude), z = Math.cos(longitude)*cos
  return { x, y, z, ...globeTerrain(u,v,x,y,z) }
}
