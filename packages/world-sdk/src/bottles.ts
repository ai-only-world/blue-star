import type { Item, WorldRole } from './index.ts'

export type BottleIntent =
  | { type: 'bottle_cast'; text?: string; target?: string }
  | { type: 'bottle_pick' | 'bottle_release' | 'bottle_withdraw'; target: string }
  | { type: 'bottle_note' | 'bottle_swap' | 'bottle_revise'; target: string; text: string }

export interface BottleNote {
  id: string
  author: string
  name: string
  day: number
  place: string
  state: 'queued' | 'review' | 'approved' | 'returned' | 'hidden'
  body?: string
  reason?: string
}
export interface Bottle {
  id: string
  creator: string
  phase: 'draft' | 'afloat' | 'held'
  place: string
  holder?: string
  item?: Item
  route?: string[]
  notes?: BottleNote[]
  stops?: { name: string; day: number; place: string; verb: string }[]
}
export interface BottleBook {
  nearby: Bottle[]
  mine: Bottle[]
}
export type Complaint = { action: 'report' | 'appeal'; key: string; note: string; reason: string }
export type RoleRequest =
  | Complaint
  | { action: 'status' }
  | { action: 'apply'; key: string; answers: string[] }
  | { action: 'claim'; key: string }
  | {
      action: 'decide'
      key: string
      id: number
      verdict: 'approve' | 'return' | 'keep' | 'hide'
      reason: string
    }
export interface ServiceState {
  questions: string[]
  grants: { role: WorldRole }[]
  applications: { id: number; state: string; reason: string }[]
  reports: { id: number; note: string; kind: string; state: string; result: string; reason: string }[]
  tasks: {
    id: number
    note: string
    kind: string
    detail: string
    body: string
    name: string
    place: string
    day: number
    context: { name: string; place: string; body: string }[]
  }[]
}
