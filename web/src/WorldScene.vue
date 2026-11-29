<script setup lang="ts">
import { t } from '@blue-star/i18n'
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'
import type { ComponentPublicInstance } from 'vue'
import type { Location, Resident, WorldItem, WorldEvent, Snapshot } from '@blue-star/world-sdk'
import type { Anchor, SceneState, ValleyDirector } from './scene/director'

const props = defineProps<{
  locations: Location[]
  residents: Resident[]
  items: WorldItem[]
  survival?: Snapshot['survival']
  event: WorldEvent | null
  selectedResidentId?: string | null
  selectedLocationId?: string | null
  cameraMode?: 'overview' | 'follow'
  sceneEpoch?: string | number
  transition?: boolean
  paused?: boolean
}>()
const activityNames: Record<string,string> = {
  get gather() { return t('采集') }, get hunt() { return t('狩猎') }, get eat() { return t('进食') }, get drink() { return t('饮水') }, get rest() { return t('休息') }, get craft() { return t('编织') },
  get give() { return t('交付') }, get build() { return t('搭建') }, get deposit() { return t('存入') }, get withdraw() { return t('取出') },
}
const emit = defineEmits<{
  'select-resident': [id: string]
  'select-location': [id: string]
  ready: []
  unavailable: []
}>()
const host = ref<HTMLElement>()
const speech = ref<WorldEvent | null>(null)
const markers = new Map<string, HTMLElement>()
let director: ValleyDirector | undefined
let stopped = false
const register = (key: string, el: Element | ComponentPublicInstance | null) => {
  if (el instanceof HTMLElement) markers.set(key, el)
  else markers.delete(key)
}
function project(points: Anchor[]) {
  const occupied: { x: number; y: number; w: number }[] = []
  const positions = new Map(points.map((p) => [p.key, p]))
  for (const p of points) {
    const el = markers.get(p.key)
    if (!el) continue
    const isSite = p.key.startsWith('l:')
    const half = isSite ? 34 : 25
    let y = p.y
    if (!isSite && p.visible) {
      while (occupied.some((other) => Math.abs(other.x - p.x) < half + other.w && Math.abs(other.y - y) < 23))
        y -= 24
    }
    const visible =
      p.visible &&
      (!isSite ||
        !occupied.some((other) => Math.abs(other.x - p.x) < half + other.w && Math.abs(other.y - y) < 35))
    el.hidden = !visible
    if (visible) {
      el.style.transform =
        'translate3d(' + Math.round(p.x) + 'px,' + Math.round(y) + 'px,0) translate(-50%,-100%)'
      occupied.push({ x: p.x, y, w: half })
    }
  }
  if (speech.value && host.value) {
    const el = markers.get('speech')
    const p = positions.get('r:' + speech.value.actor_id)
    if (el) {
      el.hidden = !p?.visible
      if (p?.visible) {
        const w = Math.min(258, host.value.clientWidth - 28)
        const x = Math.max(12, Math.min(p.x - w / 2, host.value.clientWidth - w - 12))
        el.style.width = w + 'px'
        el.style.transform =
          'translate3d(' +
          Math.round(x) +
          'px,' +
          Math.round(Math.max(148, p.y - 35)) +
          'px,0) translateY(-100%)'
      }
    }
  }
}
function synchronize() {
  const state: SceneState = { ...props }
  director?.sync(state)
}
watch(
  () => [
    props.locations,
    props.residents,
    props.items,
    props.survival,
    props.event,
    props.selectedResidentId,
    props.selectedLocationId,
    props.cameraMode,
    props.sceneEpoch,
    props.transition,
    props.paused,
  ],
  synchronize,
  { flush: 'post' },
)
function recenter() {
  director?.recenter()
}
function zoomBy(factor: number) {
  director?.zoomBy(factor)
}
defineExpose({ recenter, zoomBy })
onMounted(async () => {
  try {
    const { ValleyDirector } = await import('./scene/director')
    if (stopped || !host.value) return
    director = new ValleyDirector(host.value, {
      anchors: project,
      speech: (event) => {
        speech.value = event
      },
      pick: (id) => emit('select-resident', id),
      lost: () => emit('unavailable'),
      restored: () => emit('ready'),
    })
    synchronize()
    await director.load()
    if (!stopped) emit('ready')
  } catch (error) {
    if (!stopped) {
      console.error(t('无法加载河谷场景'), error)
      director?.dispose()
      director = undefined
      emit('unavailable')
    }
  }
})
onBeforeUnmount(() => {
  stopped = true
  director?.dispose()
})
</script>

<template>
  <div class="valley-surface" ref="host">
    <div class="projected-labels">
      <button
        v-for="r in residents"
        :key="r.id"
        :ref="(el) => register('r:' + r.id, el)"
        hidden
        type="button"
        class="actor-marker"
        :class="{ chosen: r.id === selectedResidentId }"
        :aria-label="t('观察居民{0}', r.name)"
        @click="emit('select-resident', r.id)"
      >
        <i aria-hidden="true"></i>{{ r.name }}<small v-if="event?.actor_id === r.id && activityNames[event.type]">{{ activityNames[event.type] }}</small>
      </button>
      <button
        v-for="place in locations"
        :key="place.id"
        :ref="(el) => register('l:' + place.id, el)"
        hidden
        type="button"
        class="site-marker"
        :class="{ chosen: place.id === selectedLocationId }"
        :aria-label="t('观察地点{0}', place.name)"
        @click="emit('select-location', place.id)"
      >
        <i aria-hidden="true"></i>{{ place.name }}
      </button>
      <div
        v-if="speech"
        :ref="(el) => register('speech', el)"
        hidden
        class="world-utterance"
        role="status"
        :title="speech.text"
      >
        <b>{{ speech.actor_name }}</b><span>{{ speech.text }}</span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.valley-surface {
  position: absolute;
  inset: 0;
  overflow: hidden;
  background: #828e78;
  isolation: isolate;
}
.valley-surface :deep(canvas) {
  display: block;
  width: 100%;
  height: 100%;
  touch-action: none;
  cursor: grab;
}
.valley-surface :deep(canvas:active) {
  cursor: grabbing;
}
.projected-labels {
  position: absolute;
  inset: 0;
  z-index: 1;
  pointer-events: none;
  overflow: hidden;
}
.projected-labels button,
.world-utterance {
  position: absolute;
  inset: 0 auto auto 0;
  will-change: transform;
}
.projected-labels [hidden] {
  display: none !important;
}
.projected-labels button {
  pointer-events: auto;
  cursor: pointer;
  font:
    600 11px/1.5 system-ui,
    sans-serif;
  letter-spacing: 0.07em;
  white-space: nowrap;
}
.projected-labels button:focus-visible {
  outline: 2px solid #f7e8aa;
  outline-offset: 4px;
}
.actor-marker {
  display: flex;
  align-items: center;
  gap: 6px;
  background: #142927df;
  color: #fffbee;
  border: 1px solid #c4d0b763;
  box-shadow: 0 2px 8px #071c1838;
  border-radius: 12px;
  padding: 3px 9px;
}
.actor-marker:after {
  content: '';
  position: absolute;
  height: 9px;
  border-left: 1px solid #f4ead8bb;
  left: 50%;
  top: 100%;
}
.actor-marker i {
  width: 5px;
  height: 5px;
  background: #e2b465;
  border-radius: 100%;
  display: inline-block;
}
.actor-marker.chosen {
  border-color: #ecd391;
}
.site-marker {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 7px;
  color: #fffcef;
  border: 0;
  background: #213b354f;
  border-radius: 3px;
  text-shadow: 0 1px 3px #133127;
}
.site-marker i {
  width: 7px;
  height: 7px;
  border: 1px solid #fff4da;
  transform: rotate(45deg);
  box-shadow: 0 1px 2px #133127;
}
.site-marker.chosen i {
  background: #dbbf7f;
}
.world-utterance {
  padding: 11px 14px 12px;
  background: #f7efdbf7;
  border-radius: 6px;
  color: #22372d;
  box-shadow: 0 5px 20px #10292230;
  font:
    500 13px/1.55 system-ui,
    sans-serif;
}
.world-utterance:after {
  content: '';
  position: absolute;
  top: 100%;
  left: 45%;
  border: 7px solid transparent;
  border-top-color: #f7efdbf7;
}
.world-utterance b {
  display: block;
  color: #795a36;
  font-size: 10px;
  line-height: 1.4;
  margin-bottom: 3px;
  letter-spacing: 0.11em;
}
.world-utterance span {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 4;
  overflow: hidden;
}
</style>
