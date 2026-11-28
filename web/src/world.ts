import { onMounted, onUnmounted, ref } from 'vue'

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

export interface WorldEvent {
  id: number
  type: string
  actor_id: string
  actor_name: string
  location_id: string
  text: string
  at: string
}

interface Snapshot {
  locations: Location[]
  residents: Resident[]
  events: WorldEvent[]
  cursor: number
}

export interface EventPage {
  events: WorldEvent[]
  cursor: number
  has_more: boolean
}

const apiBase = (import.meta.env.VITE_API_BASE_URL || '').replace(/\/+$/, '')

export async function readWorld<T>(path: string, signal: AbortSignal): Promise<T> {
  const response = await fetch(apiBase + path, { signal })
  if (!response.ok) throw new Error(String(response.status))
  return response.json() as Promise<T>
}

// The snapshot and its cursor come from the same transaction. Subsequent polls
// only transfer new events; an occasional snapshot reconciles the whole map.
export function useWorld() {
  const receivedEvents = ref<WorldEvent[]>([])
  const world = ref<Snapshot | null>(null)
  const status = ref<'loading' | 'ready' | 'offline'>('loading')
  let lastSnapshotAt = 0
  let timer: number | undefined
  let active: AbortController | undefined

  function applyPage(snapshot: Snapshot, page: EventPage) {
    const residents = new Map(snapshot.residents.map(resident => [resident.id, resident]))
    for (const event of page.events) {
      if (event.type === 'join' || event.type === 'move') {
        residents.set(event.actor_id, { id: event.actor_id, name: event.actor_name, location_id: event.location_id })
      }
    }
    snapshot.residents = [...residents.values()]
    snapshot.events = [...snapshot.events, ...page.events].slice(-50)
    snapshot.cursor = page.cursor
  }

  async function sync() {
    if (active || document.hidden) return
    window.clearTimeout(timer)
    let delay = 5000
    const controller = new AbortController()
    active = controller
    const deadline = window.setTimeout(() => controller.abort(), 12000)
    try {
      if (!world.value || Date.now() - lastSnapshotAt > 300_000) {
        world.value = await readWorld<Snapshot>('/api/world', controller.signal)
        receivedEvents.value = world.value.events
        lastSnapshotAt = Date.now()
      } else {
        const page = await readWorld<EventPage>('/api/events?after=' + world.value.cursor, controller.signal)
        if (page.cursor < world.value.cursor) {
          lastSnapshotAt = 0
          delay = 0
        } else if (page.events.length) {
          applyPage(world.value, page)
          receivedEvents.value = page.events
          if (page.has_more) delay = 0
        }
      }
      status.value = 'ready'
    } catch {
      if (active === controller) status.value = 'offline'
      delay = 10000
    } finally {
      window.clearTimeout(deadline)
      if (active === controller) {
        active = undefined
        if (!document.hidden) timer = window.setTimeout(sync, delay)
      }
    }
  }

  function pause() {
    window.clearTimeout(timer)
    active?.abort()
    active = undefined
  }
  function visibility() {
    if (document.hidden) pause()
    else void sync()
  }
  onMounted(() => {
    document.addEventListener('visibilitychange', visibility)
    void sync()
  })
  onUnmounted(() => {
    pause()
    document.removeEventListener('visibilitychange', visibility)
  })

  return { world, receivedEvents, status, sync }
}
