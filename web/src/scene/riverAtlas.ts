import type { Location } from '@blue-star/world-sdk'

// Each survey point ties the public valley map (x,y) to the walking scene (z)
// and to the inhabited bank on the globe (u,v from top left).
const banks = [
  { x: 19, y: 18, z: -43, u: .252, v: .195, id: 'spring' },
  { x: 41, y: 32, z: -19, u: .311, v: .345, id: 'shoal' },
  { x: 51, y: 51, z:   2, u: .373, v: .472, id: 'bend' },
  { x: 72, y: 65, z:  24, u: .437, v: .546, id: 'reeds' },
  { x: 82, y: 84, z:  41, u: .535, v: .608, id: 'mouth' },
]

const course = [
  { u: .210, v: .105 }, ...banks, { u: .628, v: .660 }, { u: .718, v: .714 },
]

// Interpolate the surveyed bank, then offset the channel to its west. Every
// survey point stays on dry ground as the river widens toward the estuary.
export function riverChannel(v: number) {
  let i = 0
  while (i < course.length - 2 && v > course[i + 1].v) i++
  const a = course[i], b = course[i + 1]
  const before = course[Math.max(0, i - 1)], after = course[Math.min(course.length - 1, i + 2)]
  const span = b.v - a.v
  const t = Math.max(0, Math.min(1, (v - a.v) / span))
  const bend = t * (1 - t)
  const bank = a.u + (b.u - a.u) * t + bend * (
    (1-t) * (span * (b.u-before.u)/(b.v-before.v) - (b.u-a.u)) +
    t * ((b.u-a.u) - span * (after.u-a.u)/(after.v-a.v))) +
    .015 * Math.sin(Math.PI*t)**2 * Math.sin(2*Math.PI*t + i*1.1)
  const downstream = Math.max(0, Math.min(1, (v-.105)/.609))
  const width = (.0025 + .008*downstream + .021*downstream**5) * (1+.15*Math.sin(v*79))
  return { center: bank - width - .006, width }
}

type Coordinate = Pick<Location, 'id' | 'x' | 'y'>
function bankAt(place: Coordinate) {
  let nearest = Infinity
  let along = 0
  let segment = 0
  for (let i = 0; i < banks.length - 1; i++) {
    const a = banks[i], b = banks[i + 1]
    const dx = b.x - a.x, dy = b.y - a.y
    const projection = ((place.x - a.x) * dx + (place.y - a.y) * dy) / (dx * dx + dy * dy)
    const t = Math.max(i === 0 ? -.45 : 0, Math.min(i === banks.length - 2 ? 1.45 : 1, projection))
    const distance = (place.x - (a.x + t * dx)) ** 2 + (place.y - (a.y + t * dy)) ** 2
    if (distance < nearest) {
      nearest = distance
      along = t
      segment = i
    }
  }
  return { from: banks[segment], to: banks[segment + 1], t: along }
}

export function longitudinalPosition(id: string, locations?: readonly Coordinate[]) {
  const place = locations?.find(p => p.id === id)
  if (!place) return banks.find(p => p.id === id)?.z ?? 2
  const { from, to, t } = bankAt(place)
  return from.z + (to.z - from.z)*t
}

// Keep one cartographic scale throughout the inhabited basin, then stretch
// the outer ocean and polar margins smoothly to meet the far-side meridian.
function globeAxis(fraction: number) {
  const axis = 2*fraction-1
  const margin = Math.max(0,(Math.abs(axis)-.54)/.46)
  return .43*axis + Math.sign(axis)*.57*margin*margin
}
export function globeAngles(u: number, v: number) {
  return { longitude: Math.PI*globeAxis(u), latitude: -Math.PI/2*globeAxis(v) }
}
export function atlasSite(place: Coordinate) {
  const { from, to, t } = bankAt(place)
  return { u: from.u + (to.u - from.u)*t, v: from.v + (to.v - from.v)*t }
}
