/** Quantities are whole units. Missing keys in a resource map have zero units. */
export type Good = 'berries' | 'meat' | 'wood' | 'fiber' | 'basket'

export interface WorldClock {
  day: number
  hour: number
  tick: number
  day_seconds: number
  /** Real milliseconds since the world clock started at the instant of this sample. */
  elapsed_ms?: number
}

export interface VitalState {
  status: 'critical' | 'deceased'
  notice?: number
  rounds: number
  death?: number
}

export interface Body {
  vital?: VitalState
  resident_id: string
  hunger: number
  thirst: number
  energy: number
}

export interface Pack {
  resident_id: string
  goods: Record<string, number>
}

export interface ResourceSite {
  location_id: string
  water: boolean
  resources: Record<string, number>
}

export interface Camp {
  location_id: string
  progress: number
  required: number
  complete: boolean
  stock: Record<string, number>
}

export interface Agreement {
  id: string
  text: string
  author_id: string
  created_day: number
  withdrawn: boolean
  endorsements: string[]
}

export interface Tribe {
  id: string
  name: string
  location_id: string
  founder_id: string
  members: string[]
  agreements: Agreement[]
}

export interface Survival {
  cursor: number
  clock: WorldClock
  bodies: Body[]
  packs: Pack[]
  sites: ResourceSite[]
  camps: Camp[]
  tribes: Tribe[]
}

export type SurvivalIntent =
  | { type: 'hunt' | 'drink' | 'rest' | 'build' | 'leave_tribe' }
  | { type: 'gather'; target: 'berries' | 'wood' | 'fiber' }
  | { type: 'eat'; target: 'berries' | 'meat' }
  | { type: 'craft'; target: 'basket' }
  | { type: 'deposit' | 'withdraw'; target: Good }
  | { type: 'give'; target: string; text: Good }
  | { type: 'found_tribe' | 'propose_rule'; text: string }
  | { type: 'join_tribe' | 'endorse_rule' | 'withdraw_rule'; target: string }
