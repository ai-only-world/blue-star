import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { applyEvents, type Encounter, type WorldEvent } from '@blue-star/world-sdk'

/** A showing interval, not an assertion about elapsed time in the recorded world. */
export function showingTime(event: WorldEvent) {
  switch (event.type) {
    case 'say': return Math.min(11000, Math.max(3500, 1300 + [...event.text].length * 135))
    case 'move': return 2400
    case 'take':
    case 'drop': return 1600
    default: return 1400
  }
}

export function usePlayback() {
  const clip = shallowRef<Encounter | null>(null)
  const position = ref(0)
  const playing = ref(false)
  const transition = ref(false)
  const steps = computed(() => clip.value?.events ?? [])
  const event = computed(() => steps.value[position.value] ?? null)
  const world = computed(() => clip.value
    ? applyEvents(clip.value.initial, steps.value.slice(0, position.value + 1), event.value?.id, clip.value.item_frames) : null)
  let timer: number | undefined
  let due = 0
  let remaining = 0

  function freeze() {
    if (timer === undefined) return
    window.clearTimeout(timer)
    timer = undefined
    remaining = Math.max(0, due - performance.now())
  }

  function schedule() {
    if (!playing.value || document.hidden || !event.value) return
    due = performance.now() + remaining
    timer = window.setTimeout(() => {
      timer = undefined
      if (position.value + 1 < steps.value.length) {
        transition.value = true
        position.value++
        remaining = showingTime(steps.value[position.value])
        schedule()
      } else {
        playing.value = false
        remaining = 0
      }
    }, remaining)
  }

  function seek(index: number) {
    if (!clip.value || !Number.isFinite(index)) return
    freeze()
    transition.value = false
    position.value = Math.max(0, Math.min(steps.value.length - 1, Math.floor(index)))
    remaining = showingTime(steps.value[position.value])
    schedule()
  }

  function start(encounter: Encounter) {
    if (!encounter.events.length) return
    freeze()
    clip.value = encounter
    playing.value = true
    seek(0)
  }

  function togglePlay() {
    if (!clip.value) return
    if (playing.value) {
      freeze()
      playing.value = false
    } else {
      playing.value = true
      if (position.value === steps.value.length - 1 && remaining === 0) seek(0)
      else schedule()
    }
  }

  function exit() {
    freeze()
    playing.value = false
    clip.value = null
    transition.value = false
    position.value = 0
  }

  function visibility() {
    if (document.hidden) freeze()
    else schedule()
  }
  onMounted(() => document.addEventListener('visibilitychange', visibility))
  onUnmounted(() => {
    document.removeEventListener('visibilitychange', visibility)
    freeze()
  })

  return { clip, world, steps, event, position, playing, transition, seek, start, togglePlay, exit }
}
