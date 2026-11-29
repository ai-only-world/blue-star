<script setup lang="ts">
import { itemTitle, journalText } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import KeepsakeMark from './KeepsakeMark.vue'
import type { PetInstruction } from '@blue-star/world-sdk'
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
const name = computed(() => props.view.state?.observation.self.name ?? props.view.name ?? t('蓝星桌宠'))
const state = computed(() => props.view.state)
const vital = computed(() => state.value?.observation.survival.bodies[0]?.vital)
const deceased = computed(() => vital.value?.status === 'deceased')
const visit = computed(() => state.value?.visit)
const isGuest = computed(() => visit.value?.guest.id === state.value?.observation.self.id)
const knocking = computed(() => visit.value?.phase === 'knocking' && !isGuest.value)
const away = computed(() => visit.value?.phase === 'visiting' && isGuest.value)
const hosting = computed(() => visit.value?.phase === 'visiting' && !isGuest.value && visit.value.here)
const returning = ref(false)
let returnTimer: ReturnType<typeof setTimeout>
watch(away, (visiting, wasVisiting) => {
  if (!wasVisiting || visiting || deceased.value) return
  returning.value = true
  localMessage(t('我回来了。'))
  clearTimeout(returnTimer)
  returnTimer = setTimeout(() => { returning.value = false }, 650)
})
const carried = computed(() => {
  const pet = state.value
  if (!pet || deceased.value || away.value) return
  const souvenirs = Object.entries(pet.keepsakes)
    .sort(([, a], [, b]) => (b.event_id ?? 0) - (a.event_id ?? 0))
    .map(([id]) => id)
  const goods = pet.observation.survival.packs[0].goods
  const id = [pet.display, pet.task?.item, ...souvenirs].find(key =>
    key && (pet.observation.inventory.some(i => i.id === key) || goods[key] > 0))
  return id ? { id, name: itemName(id, pet) } : undefined
})
const suggestionsKey = computed(() => 'visit-suggestions:' + props.view.world + '/' + state.value?.observation.self.id)
const seenFriends = ref<string[]>([])
watch(suggestionsKey, key => {
  try {
    const saved = JSON.parse(localStorage.getItem(key) ?? '[]')
    seenFriends.value = Array.isArray(saved) ? saved : []
  } catch {
    seenFriends.value = []
  }
}, { immediate: true })
const suggestion = computed(() =>
  !visit.value && !vital.value ? state.value?.friends?.find(peer => !seenFriends.value.includes(peer.id)) : undefined)
function clearSuggestion() {
  if (!suggestion.value) return
  seenFriends.value.push(suggestion.value.id)
  localStorage.setItem(suggestionsKey.value, JSON.stringify(seenFriends.value))
}
async function acceptSuggestion() {
  const friend = suggestion.value
  if (!friend) return
  clearSuggestion()
  await command({ kind: 'visit_knock', target: friend.id })
}
const acting = ref(false)
async function command(c: PetInstruction) {
  if (acting.value) return
  acting.value = true
  try {
    await api.command(c)
  } catch {
    api.panel(true)
  } finally {
    acting.value = false
  }
}
function visitAction(kind:'visit_open'|'visit_end'){if(visit.value)void command({kind,target:visit.value.id})}
function lookAtItem(){
  if(!carried.value) return
  if(state.value?.observation.inventory.some(i=>i.id===carried.value?.id)) void api.openRecord('item',carried.value.id)
  else api.panel(true)
}
watch(()=>vital.value?.status,(next,prior)=>{
  if (prior==='critical'&&!next){wake();happy.value=true;localMessage(t('缓过来了。'));animationTimer=setTimeout(()=>{happy.value=false},1200)}
})
const pose = computed(() =>
  vital.value?.status === 'critical' ? 2 : lifted.value || happy.value
    ? 1
    : !!carried.value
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
  if (!c || !pixels || deceased.value || away.value) return false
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
    if (!props.view.paired || vital.value || visit.value) api.panel(true)
    else {
      paws++
      const state = props.view.state
      const phrases = [t('蹭了蹭你的手。'), t('把小挎包抱紧了一点。'), t('抬起爪子和你击掌。')]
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
watch(canvas, draw, {flush:'post'})
watch(pose, draw, { flush: 'post' })
watch(
  () => props.view.state?.journal.at(-1)?.event_id,
  (event, previous) => {
    const entry = props.view.state?.journal.at(-1)
    if (previous !== undefined && event && entry && ['return', 'delivered', 'eat'].includes(entry.kind)) {
      wake()
      localMessage(journalText(entry))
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
  clearTimeout(returnTimer)
})
</script>
<template>
  <main class="desktop-pet" :class="[{ hosting, away, knocking, critical: !!vital && !deceased }, 'coat-' + (state?.coat ?? 'river')]">
    <template v-if="deceased">
      <button data-hit class="memorial-marker" @click="api.panel(true)"><KeepsakeMark :item="view.memorial?.id ?? 'spring-stone'"/>
        <span>{{ view.memorial ? itemTitle(view.memorial) : t('{0}的纪念册', name) }}</span></button>
    </template>
    <template v-else>
    <div v-if="visit && (visit.here || away)" class="river-door" aria-hidden="true"></div>
    <button v-if="knocking && visit" data-hit class="door-note" :disabled="acting" @click="visitAction('visit_open')">{{ t('{0}在敲门 · 开门', visit.guest.name) }}</button>
    <button v-else-if="away && visit" data-hit class="door-note away-note" :disabled="acting" @click="visitAction('visit_end')">{{ t('在{0}家 · 叫它回来', visit.host.name) }}</button>
    <button v-else-if="hosting && visit" class="door-note" data-hit @click="api.panel(true)">{{ t('{0}来做客', visit.guest.name) }}</button>
    <button v-else-if="vital" class="door-note care-note" data-hit @click="api.panel(true)">{{ t('需要照料 · 打开小窝') }}</button>
    <div v-if="suggestion && hover && !visit && !vital" class="visit-idea" data-hit>
      <button :disabled="acting" @click="acceptSuggestion">{{ t('去{0}家坐坐？', suggestion.name) }}</button>
      <button :aria-label="t('收起串门提议')" @click="clearSuggestion">×</button>
    </div>
    <Transition name="visitor">
      <button v-if="hosting && visit" data-hit class="guest-figure" :class="'guest-'+visit.guest.coat" :aria-label="t('{0}正在做客', visit.guest.name)" @click="api.panel(true)">
        <span class="portrait wave"></span>
        <span v-if="visit.shown_by===visit.guest.id && visit.shown_item" class="in-paws" :title="visit.shown_name"><KeepsakeMark :item="visit.shown_item"/></span>
      </button>
    </Transition>
    <div v-if="message && !visit && !vital" class="speech">{{ message }}</div>
    <button v-else-if="hover && !visit && !vital" class="den-handle" data-hit @click="api.panel(true)">{{ t('打开小窝 ↗') }}</button>
    <canvas
      ref="canvas"
      width="352"
      height="352"
      class="pet-art"
      :class="{ lifted, happy, returning, departing: away }"
      :aria-hidden="away"
      :style="{ pointerEvents: away ? 'none' : undefined }"
      role="button"
      :tabindex="away ? -1 : 0"
      :aria-label="t('{0}，双击或按回车打开小窝', name)"
      @pointerdown="down"
      @pointerup="up"
      @pointercancel="up"
      @dblclick="api.panel(true)"
      @contextmenu.prevent="api.panel(true)"
      @keydown.enter="api.panel(true)"
    />
    <button v-if="carried && !visit" class="keepsake" data-hit @click="lookAtItem" :title="t('物件来历 · {0}', carried.name)">
      <KeepsakeMark :item="carried.id"/>{{carried.name}}
    </button>
    </template>
  </main>
</template>
<style scoped>
.visit-idea { position:absolute;z-index:4;bottom:1px;left:0;display:flex;background:#faf5e8;border:1px solid #8d9e87;border-radius:5px; } .visit-idea button { padding:5px;border:0;background:none;color:#294b3d;font-size:12px; }
.river-door { position:absolute; right:4px; bottom:18px; width:41px; height:81px; border-radius:25px 25px 4px 4px; border:4px solid #a38a61;
  box-shadow:inset 4px 0 0 #6c5842,1px 3px 5px #33493b66; background:linear-gradient(125deg,#719986,#203e33 78%); }
.hosting .river-door,.knocking .river-door { left:2px; right:auto; }
.hosting .pet-art { width:135px; height:135px; left:auto; right:0; }
.guest-figure { position:absolute; z-index:1; border:0; padding:0; background:none; bottom:5px; left:0; }
.guest-figure .portrait { width:123px; height:123px; transform:scaleX(-1); }
.guest-river .portrait { filter:none; }
.guest-mist .portrait { filter:saturate(.2); } .guest-amber .portrait { filter:sepia(.45) saturate(1.3); }
.in-paws { position:absolute; left:34%; bottom:43%; display:flex; }
.visitor-enter-active { animation:arrive .65s ease-out; }
.visitor-leave-active { animation:arrive .45s ease-in reverse; pointer-events:none; }
.pet-art.returning { animation:depart .6s ease-out reverse; }
.door-note,.memorial-marker { position:absolute; z-index:3; background:#fbf5e7; color:#294b3d; border:1px solid #8c9a85; padding:7px 9px; border-radius:6px; font-size:12px; box-shadow:0 2px 5px #21372a24; }
.door-note { top:10px; left:50%; transform:translateX(-50%); width:max-content; max-width:98%; }
.away-note { top:auto; bottom:2px; } .care-note { background:#f5e7d4; }
.memorial-marker { display:flex; align-items:center; gap:7px; right:8px; bottom:9px; }
.departing { animation:depart .55s ease-in forwards; } .critical .pet-art { transform:translateY(5px) scale(.96,.92); }
@keyframes depart { to { transform:translateX(76px) scale(.2); opacity:0; } }
@keyframes arrive { from { transform:translate(-35px,-8px) scale(.35); opacity:0; } }
@media(prefers-reduced-motion:reduce){ .visitor-enter-active,.visitor-leave-active,.pet-art.returning { animation:none } .departing { animation:none;opacity:0 } }
</style>
