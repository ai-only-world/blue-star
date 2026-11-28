<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import KeepsakeMark from './KeepsakeMark.vue'
import type { DesktopView } from './bridge'
import { activity, itemName } from './petLabels'

const api = window.pet
const props = defineProps<{ view: DesktopView }>()
const canvas = ref<HTMLCanvasElement>()
const hover = ref(false),
  lifted = ref(false),
  happy = ref(false),
  asleep = ref(false)
const message = ref('')
const name = computed(() => props.view.state?.observation.self.name ?? props.view.name ?? '蓝星桌宠')
const pose = computed(() =>
  lifted.value || happy.value
    ? 1
    : /stone|pebble/.test(props.view.state?.task?.item ?? '')
      ? 3
      : asleep.value
        ? 2
        : 0,
)
const sheet = new Image()
let pixels: Uint8ClampedArray | undefined
let lastMouse: { x: number; y: number } | undefined
let pressed: { x: number; y: number; id: number } | undefined
let stopCursor: (() => void) | undefined
let hoverTimer: ReturnType<typeof setTimeout>
let interactive = false,
  paws = 0
let napTimer: ReturnType<typeof setTimeout>, animationTimer: ReturnType<typeof setTimeout>
let bubbleTimer: ReturnType<typeof setTimeout>
function localMessage(value: string) {
  message.value = value
  clearTimeout(bubbleTimer)
  bubbleTimer = setTimeout(() => {
    message.value = ''
  }, 3800)
}
function wake() {
  asleep.value = false
  clearTimeout(napTimer)
  napTimer = setTimeout(() => {
    if (!props.view.state?.task) asleep.value = true
  }, 45000)
}
function draw() {
  const c = canvas.value
  if (!c || !sheet.naturalWidth) return
  const ctx = c.getContext('2d', { willReadFrequently: true })!
  const half = sheet.naturalWidth / 2
  ctx.clearRect(0, 0, c.width, c.height)
  ctx.drawImage(
    sheet,
    (pose.value % 2) * half,
    Math.floor(pose.value / 2) * half,
    half,
    half,
    0,
    0,
    c.width,
    c.height,
  )
  pixels = ctx.getImageData(0, 0, c.width, c.height).data
  if (lastMouse) hit(lastMouse.x, lastMouse.y)
}
function touches(x: number, y: number) {
  const c = canvas.value
  if (!c || !pixels) return false
  const r = c.getBoundingClientRect()
  const px = Math.floor(((x - r.left) * c.width) / r.width),
    py = Math.floor(((y - r.top) * c.height) / r.height)
  return px >= 0 && px < c.width && py >= 0 && py < c.height && pixels[(py * c.width + px) * 4 + 3] > 28
}
function hit(x: number, y: number) {
  const button = document.elementFromPoint(x, y)?.closest('[data-hit]')
  const next = !!pressed || !!button || touches(x, y)
  if (next !== interactive) {
    interactive = next
    api.pointer(next)
  }
  clearTimeout(hoverTimer)
  if (next) hover.value = true
  else
    hoverTimer = setTimeout(() => {
      hover.value = false
    }, 300)
}
function move(e: MouseEvent) {
  lastMouse = { x: e.clientX, y: e.clientY }
  if (pressed && !lifted.value && Math.hypot(e.screenX - pressed.x, e.screenY - pressed.y) > 4) {
    lifted.value = true
    wake()
  }
  if (lifted.value) api.drag('move')
  hit(e.clientX, e.clientY)
}
function down(e: PointerEvent) {
  if (e.button !== 0 || !touches(e.clientX, e.clientY)) return
  pressed = { x: e.screenX, y: e.screenY, id: e.pointerId }
  canvas.value?.setPointerCapture(e.pointerId)
  api.drag('start')
}
function up(e: PointerEvent) {
  if (!pressed) return
  if (canvas.value?.hasPointerCapture(pressed.id)) canvas.value.releasePointerCapture(pressed.id)
  const dragged = lifted.value
  pressed = undefined
  lifted.value = false
  api.drag('end')
  wake()
  if (e.type !== 'pointercancel' && !dragged) {
    happy.value = true
    clearTimeout(animationTimer)
    animationTimer = setTimeout(() => {
      happy.value = false
    }, 1100)
    if (!props.view.paired) api.panel(true)
    else {
      paws++
      const state = props.view.state
      const phrases = ['蹭了蹭你的手。', '把小挎包抱紧了一点。', '抬起爪子和你击掌。']
      localMessage(paws % 4 === 0 && state ? activity(state) : phrases[(paws - 1) % phrases.length])
    }
  }
  hit(e.clientX, e.clientY)
}
function leave() {
  lastMouse = undefined
  if (!pressed) {
    interactive = false
    hover.value = false
    api.pointer(false)
  }
}
watch(pose, draw, { flush: 'post' })
watch(
  () => props.view.state?.journal.at(-1)?.event_id,
  (event, previous) => {
    const entry = props.view.state?.journal.at(-1)
    if (previous !== undefined && event && entry && ['return', 'delivered', 'eat'].includes(entry.kind)) {
      wake()
      localMessage(entry.text)
    }
  },
)
onMounted(() => {
  stopCursor = api.cursor((point) => {
    if (!point) {
      leave()
      return
    }
    lastMouse = point
    hit(point.x, point.y)
  })
  sheet.onload = draw
  sheet.src = './river-otter.png'
  window.addEventListener('mousemove', move)
  document.addEventListener('mouseleave', leave)
  wake()
})
onUnmounted(() => {
  window.removeEventListener('mousemove', move)
  document.removeEventListener('mouseleave', leave)
  stopCursor?.()
  clearTimeout(hoverTimer)
  clearTimeout(napTimer)
  clearTimeout(animationTimer)
  clearTimeout(bubbleTimer)
})
</script>
<template>
  <main class="desktop-pet" :class="'coat-' + (view.state?.coat ?? 'river')">
    <div v-if="message" class="speech">{{ message }}</div>
    <button v-else-if="hover" class="den-handle" data-hit @click="api.panel(true)">打开小窝 ↗</button>
    <canvas
      ref="canvas"
      width="352"
      height="352"
      class="pet-art"
      :class="{ lifted, happy }"
      role="button"
      tabindex="0"
      :aria-label="name + '，双击或按回车打开小窝'"
      @pointerdown="down"
      @pointerup="up"
      @pointercancel="up"
      @dblclick="api.panel(true)"
      @contextmenu.prevent="api.panel(true)"
      @keydown.enter="api.panel(true)"
    />
    <button
      v-if="view.state?.display"
      class="keepsake"
      data-hit
      @click="api.panel(true)"
      :title="'小窝陈列 · ' + itemName(view.state.display, view.state)"
    >
      <KeepsakeMark :item="view.state.display" />{{ itemName(view.state.display, view.state) }}
    </button>
  </main>
</template>
