import type { Survival, SurvivalIntent } from './survival.ts'
export type * from './survival.ts'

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

export interface Item {
  id: string
  name: string
}

export type WorldItem = Item & (
  | { location_id: string; owner_id?: never }
  | { owner_id: string; location_id?: never }
)

export type Action = { request_id: string } & (
  | { type: 'move' | 'take' | 'drop'; target: string }
  | { type: 'say'; text: string }
  | SurvivalIntent
)

export interface WorldEvent {
  id: number
  type: Action['type'] | 'join'
  at: string
  actor_id: string
  actor_name: string
  location_id: string
  text: string
  target?: string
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
}

export interface Observation {
  self: Resident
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
  const events = (after: number, signal?: AbortSignal) => request<EventPage>('events?after=' + after, signal)
  async function survivalSince(after: number, tick: number, signal?: AbortSignal): Promise<Survival | null> {
    const response = await send('survival?after=' + after + '&tick=' + tick, signal)
    return response.status === 204 ? null : response.json()
  }

  return {
    snapshot, events, survivalSince,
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
      if (throughCheckpoint.at(-1)?.id !== next.cursor) return snapshot(signal)
      return { ...applyEvents(previous, throughCheckpoint, next.cursor), survival: next }
    },
    residentEvents: (id: string, signal?: AbortSignal) =>
      request<EventPage>('events?actor_id=' + encodeURIComponent(id), signal),
    olderEvents: (before: number, actorId?: string, signal?: AbortSignal) => {
      const filter = actorId ? '&actor_id=' + encodeURIComponent(actorId) : ''
      return request<EventPage>('events?before=' + before + filter, signal)
    },
    firstEncounter: (signal?: AbortSignal) => request<Encounter | null>('replays/first-encounter', signal),
    resident(token: string) {
      if (!/^[0-9a-f]{64}$/.test(token)) throw new TypeError('Expected a 32-byte lowercase hexadecimal resident token.')
      return {
        join: (name: string, signal?: AbortSignal) => request<Resident>('resident', signal, 'PUT', token, { name }),
        observe: (after = 0, signal?: AbortSignal) =>
          request<Observation>('observe?after=' + after, signal, 'GET', token),
        act: (action: Action, signal?: AbortSignal) => request<WorldEvent>('actions', signal, 'POST', token, action),
      }
    },
  }
}

/** Reconstruct positions, physical items and history. New events invalidate
 * the old survival checkpoint. Use updateWorld() for current ecology/society. */
export function applyEvents(snapshot: Snapshot, events: readonly WorldEvent[], cursor?: number): Snapshot {
  const later = events.filter(event => event.id > snapshot.cursor)
  if (!later.length) {
    if (cursor === undefined || cursor <= snapshot.cursor) return snapshot
    const { survival: _oldCheckpoint, ...scene } = snapshot
    return { ...scene, cursor }
  }
  const residents = new Map(snapshot.residents.map(resident => [resident.id, resident]))
  const items = new Map(snapshot.items.map(item => [item.id, item]))
  for (const event of later) {
    if (event.type === 'join' || event.type === 'move') {
      residents.set(event.actor_id, { id: event.actor_id, name: event.actor_name, location_id: event.location_id })
    } else if ((event.type === 'take' || event.type === 'drop') && event.target) {
      const name = event.item_name ?? items.get(event.target)?.name ?? event.target
      items.set(event.target, event.type === 'take'
        ? { id: event.target, name, owner_id: event.actor_id }
        : { id: event.target, name, location_id: event.location_id })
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
