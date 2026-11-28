import type { Action, Observation, Resident } from './index.ts'

export interface PetTask {
  kind: 'outing' | 'gift' | 'errand' | 'bottle_send' | 'bottle_find'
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
export interface PetState {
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
export type PetCommand = PetInstruction & { request_id: string }
type WithoutID<T> = T extends unknown ? Omit<T, 'request_id'> : never
export interface PetTurn {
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
