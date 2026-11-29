import type {Bottle,BottleBook,BottleIntent,Complaint,RoleRequest,ServiceState} from './bottles.ts'
export type * from './bottles.ts'
import type { Survival, SurvivalIntent, WorldClock } from './survival.ts'
export type * from './survival.ts'
import type { PetState, PetCommand, PetTurn, PetPairing } from './pet.ts'
export type * from './pet.ts'
import type { LifeChoiceAction, LifeEntry, LifeIntent, LifeView, Timeline, TimelineSide, TimelineComparison, TimelineConsent } from './life.ts'
export type * from './life.ts'

export interface Location {
  id: string
  name: string
  description: string
  x: number
  y: number
  exits: string[]
}

export interface Resident {
  id: string
  name: string
  location_id: string
}

export type WorldRole = 'citizen' | 'player' | 'creator' | 'chronicler' | 'developer' | 'reviewer' | 'governor' | 'guardian'

export interface Onboarding {
  resident: Resident | null
  names: string[]
  roles: WorldRole[]
}

export interface Item {
  id: string
  name: string
}

export interface Biography {
  meeting?: { name: string; event_id: number; day: number }
  resident: Resident
  birth: WorldEvent
  death?: WorldEvent
  events: WorldEvent[]
  items: Item[]
}

export interface ItemHistory extends Item {
  lineage: (Item & { maker: Resident; day: number; teacher?: string; lesson?: string; taught_day?: number })[]
  students: LifeEntry[]
  events: WorldEvent[]
}

export type WorldItem = Item & (
  | { location_id: string; owner_id?: never }
  | { owner_id: string; location_id?: never }
)

export type Action = { request_id: string; notice?: number } & (
  | { type: 'move' | 'take' | 'drop'; target: string }
  | { type: 'give_item'; target: string; text: string }
  | { type: 'say'; text: string }
  | SurvivalIntent
  | BottleIntent
  | LifeIntent
)

export interface WorldEvent {
  id: number
  type: Action['type'] | 'join' | 'bottle_pack' | 'bottle_unpack' | `visit_${string}`
  at: string
  actor_id: string
  actor_name: string
  location_id: string
  text: string
  target?: string
  recipient_id?: string
  item_name?: string
  day?: number
}

export interface Snapshot {
  locations: Location[]
  residents: Resident[]
  items: WorldItem[]
  events: WorldEvent[]
  cursor: number
  /** Absent from position/item-only historical frames. */
  survival?: Survival
}

export interface LiveSnapshot extends Snapshot {
  survival: Survival
}

export interface EventPage {
  events: WorldEvent[]
  cursor: number
  has_more: boolean
}

export interface Encounter {
  initial: Snapshot
  events: WorldEvent[]
  encounter_event_id: number
  location_id: string
  resident_ids: string[]
  /** Visible items after sealed transfers, whose public events omit the contents. */
  item_frames?: Record<number, WorldItem[]>
}

export interface ChronicleChapter {
  key: 'arrival' | 'encounter' | 'camp' | 'agreement'
  title: string
  summary: string
  place: string
  day: number
  human_day: number
  at: string
  event_id: number
}
export interface ChronicleReading extends ChronicleChapter {
  events: WorldEvent[]
}

export interface ChronicleCalendar {
  clock: WorldClock
  chapters: ChronicleChapter[]
  activity: Record<number, number>
}

export interface Observation {
  /** Absent on servers predating resident activities. */
  life?: LifeView
  self: Resident
  bottles?: Bottle[]
  location: Location
  nearby: Resident[]
  items: Item[]
  inventory: Item[]
  heard: WorldEvent[]
  cursor: number
  has_more: boolean
  /** Personal and local information, plus the resident's own tribe. */
  survival: Survival
}

export class WorldAPIError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = 'WorldAPIError'
    this.status = status
    this.code = code
  }
}

/** Generate once per resident identity; persist the result in the agent's private storage. */
export function createResidentToken(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(32))
  return Array.from(bytes, byte => byte.toString(16).padStart(2, '0')).join('')
}

/** baseURL is the world origin (e.g. https://world.example.org), without /api. */
export function createWorldClient(baseURL = '', transport: typeof fetch = fetch) {
  const base = baseURL.replace(/\/+$/, '')

  async function send(path: string, signal?: AbortSignal, method = 'GET', token?: string, body?: unknown) {
    const headers: Record<string, string> = {}
    if (body !== undefined) headers['Content-Type'] = 'application/json'
    if (token !== undefined) headers.Authorization = 'Bearer ' + token
    const response = await transport(base + '/api/' + path, {
      method, headers, signal, body: body === undefined ? undefined : JSON.stringify(body),
      // A resident credential belongs solely to the explicitly selected world.
      redirect: token === undefined ? 'follow' : 'error',
    })
    if (!response.ok) {
      const detail = await response.json().catch(() => null)
      throw new WorldAPIError(response.status, detail?.error?.code ?? 'http_error',
        detail?.error?.message ?? ('HTTP ' + response.status))
    }
    return response
  }

  async function request<T>(path: string, signal?: AbortSignal, method = 'GET', token?: string, body?: unknown): Promise<T> {
    return (await send(path, signal, method, token, body)).json() as Promise<T>
  }

  const snapshot = (signal?: AbortSignal) => request<LiveSnapshot>('world', signal)
  const timelinePath = (id: string) => 'timelines/' + encodeURIComponent(id)
  const events = (after: number, signal?: AbortSignal) => request<EventPage>('events?after=' + after, signal)
  async function survivalSince(after: number, tick: number, signal?: AbortSignal): Promise<Survival | null> {
    const response = await send('survival?after=' + after + '&tick=' + tick, signal)
    return response.status === 204 ? null : response.json()
  }

  return {
    pet(token: string) {
      if (!/^[0-9a-f]{64}$/.test(token)) throw new TypeError('Invalid desktop credential.')
      const write = async (route: string, body?: unknown, signal?: AbortSignal): Promise<void> => {
        await send('pet/' + route, signal, 'POST', token, body)
      }
      return {
        pulseVisit: (id: string, signal?: AbortSignal) => write('visit/pulse', { id }, signal),
        lifeAction: (action: LifeChoiceAction & { request_id: string; notice?: number }, signal?: AbortSignal) =>
          request<WorldEvent>('pet/life/actions', signal, 'POST', token, action),
        book: (signal?:AbortSignal)=>request<BottleBook>('bottles/book',signal,'GET',token),
        complaint: (input:Complaint,signal?:AbortSignal)=>request<Pick<ServiceState,'reports'>>('roles/service',signal,'POST',token,input),
        reports: (signal?:AbortSignal)=>request<Pick<ServiceState,'reports'>>('roles/service',signal,'POST',token,{action:'activity'}),
        state: (signal?: AbortSignal) => request<PetState>('pet', signal, 'GET', token),
        invite: (signal?: AbortSignal) => request<PetPairing>('pet/pairings', signal, 'POST', token),
        pair: (code: string, signal?: AbortSignal) => request<Resident>('pet/pair', signal, 'POST', token, {code}),
        command: (command: PetCommand, signal?: AbortSignal) => write('commands', command, signal),
        unlink: async (signal?: AbortSignal): Promise<void> => {await send('pet/device',signal,'DELETE',token)},
        claim: (signal?: AbortSignal) => write('claim', undefined, signal),
        turn: (turn: PetTurn, signal?: AbortSignal) => write('turn', turn, signal),
      }
    },
    snapshot, events, survivalSince,
    event: (id: number, signal?: AbortSignal) => request<WorldEvent>('events/' + id, signal),
    biography: (id: string, signal?: AbortSignal) => request<Biography>('residents/' + encodeURIComponent(id) + '/biography', signal),
    itemHistory: (id: string, signal?: AbortSignal) => request<ItemHistory>('items/' + encodeURIComponent(id) + '/history', signal),
    life: (signal?: AbortSignal) => request<LifeView>('life', signal),
    lifeSource: (ref: string, signal?: AbortSignal) => request<LifeEntry>('life/source/' + encodeURIComponent(ref), signal),
    timelines: (signal?: AbortSignal) => request<{ timelines: Timeline[] }>('timelines', signal),
    timeline: (id: string, signal?: AbortSignal) =>
      request<TimelineComparison>(timelinePath(id), signal),
    timelineEvents: (id: string, lane: TimelineSide, after: number, signal?: AbortSignal) =>
      request<EventPage>(timelinePath(id) + '/' + lane + '/events?after=' + after, signal),
    timelineResident(id: string, lane: TimelineSide, token: string) {
      if (!/^tl\.[0-9a-f]{64}$/.test(token)) throw new TypeError('Expected a credential for this timeline.')
      const path = timelinePath(id) + '/' + lane
      return {
        observe: (after = 0, signal?: AbortSignal) =>
          request<Observation>(path + '/observe?after=' + after, signal, 'GET', token),
        act: (action: Action, signal?: AbortSignal) =>
          request<WorldEvent>(path + '/actions', signal, 'POST', token, action),
      }
    },
    bottleRoutes: (signal?:AbortSignal)=>request<Bottle[]>('bottles',signal),
    survival: (signal?: AbortSignal) => request<Survival>('survival', signal),
    /** Consistent current scene. An idle world returns the previous object by reference. */
    async updateWorld(previous: LiveSnapshot, signal?: AbortSignal): Promise<LiveSnapshot> {
      const next = await survivalSince(previous.cursor, previous.survival.clock.tick, signal)
      if (!next) return previous
      if (next.cursor < previous.cursor || next.clock.tick < previous.survival.clock.tick ||
        next.cursor - previous.cursor > 100) return snapshot(signal)
      if (next.cursor === previous.cursor) return { ...previous, survival: next }

      // Another action may commit between these two reads. Leave such actions
      // for the next update, when their corresponding survival state is known.
      const page = await events(previous.cursor, signal)
      const throughCheckpoint = page.events.filter(event => event.id <= next.cursor)
      if (throughCheckpoint.at(-1)?.id !== next.cursor ||
        throughCheckpoint.some(event => sealedTransfers.has(event.type))) return snapshot(signal)
      return { ...applyEvents(previous, throughCheckpoint, next.cursor), survival: next }
    },
    residentEvents: (id: string, signal?: AbortSignal) =>
      request<EventPage>('events?actor_id=' + encodeURIComponent(id), signal),
    residentHistory: (id: string, after = 0, signal?: AbortSignal) =>
      request<EventPage>('events?actor_id=' + encodeURIComponent(id) + '&after=' + after, signal),
    olderEvents: (before: number, actorId?: string, signal?: AbortSignal) => {
      const filter = actorId ? '&actor_id=' + encodeURIComponent(actorId) : ''
      return request<EventPage>('events?before=' + before + filter, signal)
    },
    firstEncounter: (signal?: AbortSignal) => request<Encounter | null>('replays/first-encounter', signal),
    chronicle: (signal?: AbortSignal) => request<ChronicleChapter[]>('chronicle', signal),
    chronicleCalendar: (from: number, through: number, signal?: AbortSignal) =>
      request<ChronicleCalendar>('chronicle/calendar?from=' + from + '&through=' + through, signal),
    chronicleDay: (day: number, after = 0, signal?: AbortSignal) =>
      request<EventPage>('chronicle/days/' + day + '?after=' + after, signal),
    chapter: (key: ChronicleChapter['key'], signal?: AbortSignal) => request<ChronicleReading>('chronicle/' + key, signal),
    resident(token: string) {
      if (!/^[0-9a-f]{64}$/.test(token)) throw new TypeError('Expected a 32-byte lowercase hexadecimal resident token.')
      return {
        createTimeline: (requestID: string, signal?: AbortSignal) =>
          request<Timeline>('timelines/create', signal, 'POST', token, { request_id: requestID }),
        consentToTimeline: (id: string, checkpoint: string, observedCursor?: number, signal?: AbortSignal) =>
          request<TimelineConsent>(timelinePath(id) + '/consent', signal, 'PUT', token,
            { checkpoint, observed_cursor: observedCursor }),
        leaveTimeline: (id: string, signal?: AbortSignal) =>
          request<{ left: boolean }>(timelinePath(id) + '/leave', signal, 'POST', token, {}),
        startTimeline: (id: string, signal?: AbortSignal) =>
          request<Timeline>(timelinePath(id) + '/start', signal, 'POST', token, {}),
        cancelTimeline: (id: string, signal?: AbortSignal) =>
          request<Timeline>(timelinePath(id) + '/cancel', signal, 'POST', token, {}),
        book: (signal?:AbortSignal)=>request<BottleBook>('bottles/book',signal,'GET',token),
        service: (input:RoleRequest,signal?:AbortSignal)=>request<ServiceState>('roles/service',signal,'POST',token,input),
        onboarding: (signal?: AbortSignal) => request<Onboarding>('onboarding', signal, 'GET', token),
        join: (name: string, signal?: AbortSignal) => request<Resident>('resident', signal, 'PUT', token, { name }),
        addRole: (role: WorldRole, signal?: AbortSignal) =>
          request<{ roles: WorldRole[] }>('roles', signal, 'PUT', token, { role }),
        observe: (after = 0, signal?: AbortSignal) =>
          request<Observation>('observe?after=' + after, signal, 'GET', token),
        act: (action: Action, signal?: AbortSignal) => request<WorldEvent>('actions', signal, 'POST', token, action),
      }
    },
  }
}

const sealedTransfers = new Set<WorldEvent['type']>([
  'gift_add', 'gift_open', 'riddle_hide', 'riddle_solve', 'letter_seal', 'letter_interpret',
  'legacy_seal', 'legacy_recall', 'legacy_claim', 'vital_death',
])

/** Reconstruct a replay scene with the encounter's item_frames. Sealed transfers
 * disclose ownership only through these frames. Use updateWorld() for live scenes. */
export function applyEvents(snapshot: Snapshot, events: readonly WorldEvent[], cursor?: number,
  itemFrames?: Encounter['item_frames']): Snapshot {
  const later = events.filter(event => event.id > snapshot.cursor)
  if (!later.length) {
    if (cursor === undefined || cursor <= snapshot.cursor) return snapshot
    const { survival: _oldCheckpoint, ...scene } = snapshot
    return { ...scene, cursor }
  }
  const residents = new Map(snapshot.residents.map(resident => [resident.id, resident]))
  let items = new Map(snapshot.items.map(item => [item.id, item]))
  for (const event of later) {
    if (event.type === 'join' || event.type === 'move') {
      residents.set(event.actor_id, { id: event.actor_id, name: event.actor_name, location_id: event.location_id })
    }
    if (event.type === 'vital_death') residents.delete(event.actor_id)
    const frame = itemFrames?.[event.id]
    if (frame) {
      items = new Map(frame.map(item => [item.id, item]))
      continue
    }
    const id = event.target
    if (!id || (event.type === 'shop_serve' && !event.item_name)) continue
    const name = event.item_name ?? items.get(id)?.name ?? id
    switch (event.type) {
      case 'bottle_pack':
      case 'work_dismantle':
        items.delete(id)
        break
      case 'take':
      case 'bottle_unpack':
      case 'work_make':
      case 'work_reproduce':
      case 'shop_serve':
        items.set(id, { id, name, owner_id: event.actor_id })
        break
      case 'give_item':
        if (event.recipient_id) items.set(id, { id, name, owner_id: event.recipient_id })
        break
      case 'drop':
        items.set(id, { id, name, location_id: event.location_id })
        break
    }
  }

  return {
    locations: snapshot.locations,
    residents: [...residents.values()],
    items: [...items.values()],
    events: [...snapshot.events, ...later].slice(-50),
    cursor: cursor ?? later[later.length - 1].id,
  }
}
