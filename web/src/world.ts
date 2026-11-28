import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { applyEvents, createWorldClient, type Encounter, type Snapshot, type WorldEvent } from '@blue-star/world-sdk'
import { showingTime, usePlayback } from './playback'
export type { Location, Resident, WorldItem, WorldEvent, EventPage, Snapshot } from '@blue-star/world-sdk'

export const client = createWorldClient(import.meta.env.VITE_API_BASE_URL ?? '')

export function useObservatory() {
  const live = shallowRef<Snapshot | null>(null)
  const shown = shallowRef<Snapshot | null>(null)
  const liveEvent = shallowRef<WorldEvent | null>(null)
  const status = ref<'loading' | 'ready' | 'offline'>('loading')
  const replayStatus = ref<'loading' | 'ready' | 'empty' | 'error'>('loading')
  const available = shallowRef<Encounter | null>(null)
  const replay = usePlayback()
  const mode = computed(() => replay.clip.value ? 'replay' as const : 'live' as const)
  const world = computed(() => replay.world.value ?? shown.value)
  const event = computed(() => mode.value === 'replay' ? replay.event.value : liveEvent.value)
  const transition = computed(() => mode.value === 'replay' ? replay.transition.value : liveEvent.value !== null)
  let polling: AbortController | undefined
  let recording: AbortController | undefined
  let recordingChanged = false
  let timer: number | undefined
  let showTimer: number | undefined
  let lastSnapshotAt = 0
  let pending: WorldEvent[] = []

  function snapToLive() {
    window.clearTimeout(showTimer)
    showTimer = undefined
    pending = []
    liveEvent.value = null
    shown.value = live.value
  }

  function showNext() {
    showTimer = undefined
    const next = pending.shift()
    if (!next || !shown.value) {
      snapToLive()
      return
    }
    shown.value = applyEvents(shown.value, [next])
    liveEvent.value = next
    showTimer = window.setTimeout(showNext, showingTime(next))
  }

  // A short burst of actions can be watched in sequence. After a long absence,
  // catch up to the authoritative snapshot instead of animating stale activity.
  function receive(events: WorldEvent[], more: boolean) {
    if (mode.value === 'replay' || more || pending.length + events.length > 8) {
      snapToLive()
      return
    }
    pending.push(...events)
    if (showTimer === undefined && pending.length) showNext()
  }

  async function loadReplay() {
    if (recording) {
      recordingChanged = true
      return
    }
    const controller = new AbortController()
    recording = controller
    if (!available.value) replayStatus.value = 'loading'
    const timeout = window.setTimeout(() => controller.abort(), 10000)
    try {
      const clip = await client.firstEncounter(controller.signal)
      if (recording !== controller) return
      available.value = clip
      replayStatus.value = clip ? 'ready' : 'empty'
    } catch {
      if (recording === controller && !available.value) replayStatus.value = 'error'
    } finally {
      window.clearTimeout(timeout)
      if (recording === controller) {
        recording = undefined
        if (recordingChanged) {
          recordingChanged = false
          void loadReplay()
        }
      }
    }
  }

  function refreshRecordingOnUpdate(events: WorldEvent[]) {
    const clip = available.value
    if (!clip) {
      if (events.some(e => e.type === 'say') || replayStatus.value === 'error') void loadReplay()
    } else if (clip.events.filter(e => e.id > clip.encounter_event_id).length < 16 && events.length) {
      void loadReplay()
    }
  }

  async function sync() {
    if (polling || document.hidden) return
    window.clearTimeout(timer)
    const controller = new AbortController()
    polling = controller
    const timeout = window.setTimeout(() => controller.abort(), 10000)
    let delay = 3000
    try {
      if (!live.value || Date.now() - lastSnapshotAt > 300000) {
        const next = await client.snapshot(controller.signal)
        if (polling !== controller) return
        live.value = next
        lastSnapshotAt = Date.now()
        snapToLive()
        void loadReplay()
      } else {
        const previous = live.value
        const page = await client.events(previous.cursor, controller.signal)
        if (polling !== controller) return
        if (page.cursor < previous.cursor) {
          replay.exit()
          recording?.abort()
          recording = undefined
          recordingChanged = false
          available.value = null
          replayStatus.value = 'loading'
          lastSnapshotAt = 0
          delay = 0
        } else if (page.events.length) {
          live.value = applyEvents(previous, page.events, page.cursor)
          receive(page.events, page.has_more)
          refreshRecordingOnUpdate(page.events)
          if (page.has_more) delay = 0
        }
      }
      status.value = 'ready'
    } catch {
      if (polling === controller) status.value = 'offline'
      delay = 8000
    } finally {
      window.clearTimeout(timeout)
      if (polling === controller) {
        polling = undefined
        if (!document.hidden) timer = window.setTimeout(sync, delay)
      }
    }
  }

  function startReplay() {
    if (available.value) {
      snapToLive()
      replay.start(available.value)
    }
  }
  function goLive() {
    replay.exit()
    snapToLive()
    void sync()
  }
  function pausePolling() {
    window.clearTimeout(timer)
    polling?.abort()
    polling = undefined
    snapToLive()
  }
  function visibility() {
    if (document.hidden) pausePolling()
    else void sync()
  }
  onMounted(() => {
    document.addEventListener('visibilitychange', visibility)
    void sync()
  })
  onUnmounted(() => {
    document.removeEventListener('visibilitychange', visibility)
    pausePolling()
    recording?.abort()
    recording = undefined
  })

  return {
    world, live, event, transition, mode, status, replayStatus,
    playing: replay.playing, position: replay.position, steps: replay.steps,
    startReplay, togglePlay: replay.togglePlay, seek: replay.seek, goLive, sync, loadReplay,
  }
}
