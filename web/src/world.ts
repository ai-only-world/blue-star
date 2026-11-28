import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { createWorldClient, type Encounter, type LiveSnapshot, type WorldEvent } from '@blue-star/world-sdk'
import { showingTime, usePlayback } from './playback'
export type { Location, Resident, WorldItem, WorldEvent, EventPage, Snapshot } from '@blue-star/world-sdk'

export const client = createWorldClient(import.meta.env.VITE_API_BASE_URL ?? '')

export function useObservatory() {
  const live = shallowRef<LiveSnapshot | null>(null)
  const liveEvent = shallowRef<WorldEvent | null>(null)
  const status = ref<'loading' | 'ready' | 'offline'>('loading')
  const replayStatus = ref<'loading' | 'ready' | 'empty' | 'error'>('loading')
  const available = shallowRef<Encounter | null>(null)
  const replay = usePlayback()
  const mode = computed(() => replay.clip.value ? 'replay' as const : 'live' as const)
  const world = computed(() => replay.world.value ?? live.value)
  const event = computed(() => mode.value === 'replay' ? replay.event.value : liveEvent.value)
  const transition = computed(() => mode.value === 'replay' ? replay.transition.value : liveEvent.value !== null)
  let polling: AbortController | undefined
  let recording: AbortController | undefined
  let recordingChanged = false
  let timer: number | undefined
  let showTimer: number | undefined
  let lastSnapshotAt = 0

  function snapToLive() {
    window.clearTimeout(showTimer)
    showTimer = undefined
    liveEvent.value = null
  }

  function highlightLatest(events: WorldEvent[]) {
    snapToLive()
    const latest = events.at(-1)
    if (mode.value === 'replay' || !latest || events.length > 8) return
    // The body, stock and membership on screen all belong to this checkpoint.
    // Earlier actions in a burst remain available in the chronological journal.
    liveEvent.value = latest
    showTimer = window.setTimeout(snapToLive, showingTime(latest))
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
      const previous = live.value
      const full = !previous || Date.now() - lastSnapshotAt > 300000
      const next = full ? await client.snapshot(controller.signal) : await client.updateWorld(previous, controller.signal)
      if (polling !== controller) return
      const reset = previous && (next.cursor < previous.cursor || next.survival.clock.tick < previous.survival.clock.tick)
      if (reset) {
        replay.exit()
        recording?.abort()
        recording = undefined
        recordingChanged = false
        available.value = null
      }
      live.value = next
      if (full || reset) {
        lastSnapshotAt = Date.now()
        snapToLive()
        void loadReplay()
      } else if (next.cursor > previous.cursor) {
        const recent = next.events.filter(event => event.id > previous.cursor)
        highlightLatest(recent)
        refreshRecordingOnUpdate(recent)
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
