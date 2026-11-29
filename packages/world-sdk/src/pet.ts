import type { Action, Observation, Resident, WorldEvent } from './index.ts'

export interface PetTask {
  kind: 'outing' | 'gift' | 'errand' | 'bottle_send' | 'bottle_find' | 'rendezvous'
  home: string
  text?: string
  item?: string
  recipient?: string
  found_at?: string
}
export type Coat = 'river' | 'amber' | 'mist'
export interface PetEntry {
  day: number
  text: string
  kind: string
  event_id?: number
}
export interface DesktopVisit {
  id: string
  phase: 'knocking' | 'visiting'
  guest: Resident & { coat: Coat }
  host: Resident & { coat: Coat }
  here: boolean
  expires_in_ms?: number
  meeting?: string
  shown_item?: string
  shown_name?: string
  shown_by?: string
  greeting?: string
}
export interface PetState {
  visit?: DesktopVisit
  friends?: Resident[]
  highlights?: WorldEvent[]
  keepsakes: Record<string, PetEntry>
  mode: 'stay' | 'roam'
  coat: Coat
  display: string
  task: PetTask | null
  places: Record<string, { exits: string[]; seen: number }>
  contacts: Record<string, Resident & { seen: number }>
  journal: PetEntry[]
  cursor: number
  observation: Observation
  revision: number
  runner: 'here' | 'elsewhere' | 'free'
  wait_ms: number
}
export type PetInstruction =
  | { kind: 'visit_knock' | 'visit_open' | 'visit_end' | 'visit_greet' | 'visit_meet'; target: string }
  | { kind: 'visit_show' | 'visit_give'; target: string; text: string }
  | { kind: 'stay' | 'roam' }
  | { kind:'bottle_send'; target?:string; text?:string }
  | { kind:'bottle_find' }
  | { kind:'bottle_pick'|'bottle_release'|'bottle_withdraw'; target:string }
  | { kind:'bottle_note'|'bottle_swap'|'bottle_revise'; target:string; text:string }
  | { kind: 'outing'; text?: string }
  | { kind: 'gift'; target: string; recipient: string; text?: string }
  | { kind: 'errand'; text: string }
  | { kind: 'display'; target: string }
  | { kind: 'coat'; target: Coat }
  | { kind: 'feed'; target: 'berries' | 'meat' }
export type PetCommand = PetInstruction & { request_id: string; notice?: number }
type WithoutID<T> = T extends unknown ? Omit<T, 'request_id'> : never
export interface PetTurn {
  notice?: number
  revision: number
  cursor: number
  action: WithoutID<Action> | null
  note?: string
  finish?: boolean
}
export interface PetPairing {
  resident_id: string
  code: string
  expires_at: number
}
