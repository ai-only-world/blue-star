import type { Resident, WorldEvent } from './index.ts'

type LifeDomain = 'ford' | 'work' | 'game' | 'shop' | 'trip' | 'swapday' | 'gift' | 'riddle' | 'letter'
  | 'story' | 'rumor' | 'song' | 'radio' | 'legacy' | 'vital'
export type LifeActionType = `${LifeDomain}_${string}`

export interface LifeIntent {
  type: LifeActionType
  target?: string
  text?: string
}

/** Local activities can also require supplies, nourishment, rest or travel. */
export type LifeChoiceAction = LifeIntent | { type: 'move' | 'take'; target: string }
  | { type: 'gather'; target: 'berries' | 'wood' | 'fiber' }
  | { type: 'eat'; target: 'berries' | 'meat' }
  | { type: 'rest' | 'drink' }

export interface LifeChoice {
  type: LifeChoiceAction['type']
  kind?: string
  target?: string
  label: string
  prompt?: string
  optional_text?: boolean
  example?: string
}

export interface FordBattle {
  sides: [string, string]
  layouts: [{point: number; gate: number; shared?: boolean}, {point: number; gate: number; shared?: boolean}]
  waves: {side: number; lane: number; fleet: string; actor: string; opened: boolean; ships: number; flag: boolean}[] | null
  result: string
}
export interface LifeEntry {
  ford?: FordBattle
  id: string
  kind: string
  title: string
  text: string
  place?: string
  actor?: string
  parent?: string
  related?: string
  day?: number
}

export interface LifeView {
  entries: LifeEntry[]
  choices: LifeChoice[]
}

export type TimelineSide = 'a' | 'b'
export interface TimelineConsent {
  resident_id: string
  a_token: string
  b_token: string
}

export interface Timeline {
  id: string
  state: 'enrolling' | 'running' | 'finished' | 'cancelled'
  creator: string
  place: string
  participants: string[]
  created_day: number
  start_day: number
  end_day: number
  cursor: number
  started_at?: string
  ends_at?: string
}

export interface TimelineLane {
  residents: Resident[]
  events: WorldEvent[]
  event_count: number
}

export interface TimelineComparison {
  timeline: Timeline
  a: TimelineLane
  b: TimelineLane
}
