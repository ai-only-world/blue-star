<script setup lang="ts">
import { worldMessage, worldTerm, eventNarrative } from '@blue-star/i18n/world'
import { t, language } from '@blue-star/i18n'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import type { ChronicleCalendar, ChronicleChapter, ChronicleReading, Encounter, LiveSnapshot } from '@blue-star/world-sdk'
import { client } from '../world'
import HudIcon from './HudIcon.vue'
import ChronicleDayEvents from './ChronicleDayEvents.vue'
import { actionLabel, chronicleTitle } from './survivalLabels'
import valleyCover from '../assets/chronicle-valley.webp'

const props = defineProps<{ live: LiveSnapshot | null; today?: number }>()
const emit = defineEmits<{ close: []; play: [clip: Encounter] }>()
type Task = 'outline' | 'chapter' | 'scene'
const dialog = ref<HTMLDialogElement>()
const paper = ref<HTMLElement>()
const heading = ref<HTMLElement>()
const calendar = shallowRef<(ChronicleCalendar & { from: number; through: number }) | null>(null)
const outline = computed(() => calendar.value?.chapters)
const activeDay = ref<number | null>(null)
const selected = shallowRef<ChronicleChapter | null>(null)
const reading = shallowRef<ChronicleReading | null>(null)
const pending = ref<Task | null>(null)
const failed = ref<Task | null>(null)
let request: AbortController | undefined
let refreshAfterRead = false

const places = computed(() => new Map(props.live?.locations.map(p => [p.id, worldTerm(p.name)])))
const chapterNumber = computed(() => (outline.value?.findIndex(ch => ch.key === selected.value?.key) ?? -1) + 1)
const nextChapter = computed(() => outline.value?.[chapterNumber.value])
const chaptersByDay = computed(() => {
  const groups = new Map<number, ChronicleChapter[]>()
  for (const chapter of outline.value ?? []) {
    const day = chapter.day
    const group = groups.get(day)
    if (group) group.push(chapter)
    else groups.set(day, [chapter])
  }
  return groups
})
const dayChapters = computed(() => chaptersByDay.value.get(activeDay.value ?? 0) ?? [])
const currentDay = computed(() => props.today ?? calendar.value?.clock.day ?? 1)
const daysPerPage = 10
const pinnedThrough = ref<number | null>(null)
const through = computed(() => Math.min(pinnedThrough.value ?? currentDay.value, currentDay.value))
const from = computed(() => Math.max(1, through.value - daysPerPage + 1))
const days = computed(() => Array.from({ length: through.value - from.value + 1 }, (_, i) => from.value + i))
const humanDay = computed(() => {
  if (activeDay.value === null) return null
  const rate = props.live?.survival.clock.day_seconds ?? calendar.value?.clock.day_seconds
  return rate ? 1 + Math.floor((activeDay.value - 1) * rate / 86400) : null
})

function actionCount(day: number) {
  const page = calendar.value
  if (page && day >= page.from && day <= page.through) return page.activity[day] ?? 0
}
function daySummary(day: number) {
  const chapters = chaptersByDay.value.get(day)
  if (chapters?.length) return chapters.map(ch => worldMessage('record', ch.title)).join(' · ')
  const count = actionCount(day)
  if (count === undefined) return ''
  return count ? t('{0} 条居民行动记录', count) : t('当天暂无居民行动记录')
}
function showThrough(day: number) {
  pinnedThrough.value = day >= currentDay.value ? null : day
}
function keepDayVisible(day: number) {
  if (day < from.value || day > through.value) showThrough(day + daysPerPage - 1)
}
function ordinal(day: number) {
  if (language.value === 'en') return String(day)
  const digits = '零一二三四五六七八九'
  if (day < 10) return digits.charAt(day)
  if (day < 100) return (day < 20 ? '' : digits.charAt(Math.floor(day / 10))) + '十' + (day % 10 ? digits.charAt(day % 10) : '')
  return String(day)
}
function blueDay(day: number) { return t('蓝星第{0}天', ordinal(day)) }
const volumeDates = computed(() => currentDay.value === 1 ? blueDay(1) : t('{0}至第{1}天', blueDay(1), ordinal(currentDay.value)))
const errorText = { get outline() { return t('世界大纲暂时无法读取。') }, get chapter() { return t('这一章的记录暂时无法读取。') }, get scene() { return t('相遇现场暂时无法打开。') } }

function cancel() {
  request?.abort()
  request = undefined
  pending.value = null
  failed.value = null
  refreshAfterRead = false
}

async function read(task: Task) {
  cancel()
  const controller = new AbortController()
  request = controller
  pending.value = task
  const timeout = window.setTimeout(() => controller.abort(), 10000)
  try {
    if (task === 'outline') {
      const range = { from: from.value, through: through.value }
      const data = await client.chronicleCalendar(range.from, range.through, controller.signal)
      if (request === controller) calendar.value = { ...range, ...data }
    } else if (task === 'chapter' && selected.value) {
      const data = await client.chapter(selected.value.key, controller.signal)
      if (request === controller) reading.value = data
    } else if (task === 'scene') {
      const clip = await client.firstEncounter(controller.signal)
      if (request !== controller || !dialog.value?.open) return
      if (!clip) throw new Error('Encounter unavailable')
      dialog.value?.close()
      emit('play', clip)
    }
  } catch {
    if (request === controller) failed.value = task
  } finally {
    window.clearTimeout(timeout)
    if (request === controller) {
      request = undefined
      pending.value = null
      if (refreshAfterRead) void read('outline')
    }
  }
}

async function openDay(day: number) {
  const previousKey = selected.value?.key
  keepDayVisible(day)
  activeDay.value = day
  selected.value = null
  reading.value = null
  if (previousKey) void read('outline')
  await nextTick()
  if (previousKey) paper.value?.querySelector<HTMLButtonElement>('[data-chapter="' + previousKey + '"]')?.focus()
  else {
    paper.value?.scrollTo(0, 0)
    heading.value?.focus({ preventScroll:true })
  }
}

async function openChapter(chapter: ChronicleChapter) {
  activeDay.value = chapter.day
  selected.value = chapter
  reading.value = null
  void read('chapter')
  await nextTick()
  paper.value?.scrollTo(0, 0)
  heading.value?.focus({ preventScroll:true })
}

async function showOutline() {
  const previousDay = activeDay.value
  if (previousDay !== null) keepDayVisible(previousDay)
  activeDay.value = null
  selected.value = null
  reading.value = null
  void read('outline')
  await nextTick()
  if (previousDay) paper.value?.querySelector<HTMLButtonElement>('[data-day="' + previousDay + '"]')?.focus()
}

// Refresh the open calendar on actions or a change of date range, including
// midnight in a quiet world. Seconds and unchanged polls need no archive read.
watch([() => props.live?.cursor, () => props.live?.survival.clock.day_seconds, from, through], ([cursor, rate], [before, oldRate]) => {
  if ((before !== undefined && cursor !== undefined && cursor < before) ||
      (oldRate !== undefined && rate !== oldRate) || (activeDay.value ?? 0) > currentDay.value) {
    calendar.value = null
    pinnedThrough.value = null
    activeDay.value = null
    void showOutline()
    return
  }
  if (selected.value) return
  if (pending.value === 'outline') refreshAfterRead = true
  else void read('outline')
})

onMounted(() => {
  dialog.value?.showModal()
  void read('outline')
})
onBeforeUnmount(cancel)
</script>

<template>
  <dialog ref="dialog" class="chronicle-book" :aria-label="chronicleTitle" @close="emit('close')" @click.self="dialog?.close()">
    <div class="book-spread" :class="{ 'is-reading': activeDay !== null }">
      <header class="book-cover">
        <img :src="valleyCover" class="cover-landscape" alt="">
        <div class="cover-imprint"><img src="/planet.svg" alt="">{{ chronicleTitle }}</div>
        <div class="cover-title"><p>{{ t('第一卷') }}</p><h2>{{ t('河谷初民') }}</h2></div>
        <div class="cover-location"><HudIcon name="pin"/>{{ t('初始河谷') }}<span v-if="today || calendar">{{ volumeDates }}</span></div>
      </header>
      <button class="book-close" :aria-label="t('关闭编年史')" autofocus @click="dialog?.close()"><HudIcon name="close"/></button>

      <div ref="paper" class="book-paper">
        <nav v-if="activeDay !== null" :aria-label="t('编年史导航')" class="reader-navigation">
          <button class="contents-back" @click="showOutline"><HudIcon name="back"/>{{ t('世界大纲') }}</button>
          <template v-if="selected">
            <span aria-hidden="true">/</span>
            <button class="contents-back" @click="openDay(selected.day)">{{ blueDay(selected.day) }}</button>
          </template>
        </nav>
        <template v-if="activeDay === null">
          <header class="contents-head">
            <h3>{{ t('世界大纲') }}</h3>
            <span v-if="outline?.length">{{ t('共 {0} 章', outline.length) }}</span>
          </header>
          <p v-if="!outline && !failed" class="reader-status" role="status">{{ t('正在翻开编年史…') }}</p>
          <ol v-if="calendar" class="contents-list">
            <li v-for="day in days" :key="day">
              <button class="contents-entry day-entry" :data-day="day" :aria-label="blueDay(day)" :aria-current="day === currentDay ? 'date' : undefined" :aria-describedby="'day-summary-' + day" @click="openDay(day)">
                <span class="contents-copy">
                  <strong>{{ blueDay(day) }}<small v-if="day === currentDay" class="today-mark">{{ t('今天') }}</small></strong>
                  <span :id="'day-summary-' + day" class="synopsis">{{ daySummary(day) }}</span>
                </span>
                <HudIcon name="arrow"/>
              </button>
            </li>
          </ol>
          <nav v-if="currentDay > daysPerPage && calendar" class="calendar-pages" :aria-label="t('编年史日期分页')">
            <button :disabled="from === 1" @click="showThrough(from - 1)">{{ t('更早的日期') }}</button>
            <button :disabled="through === currentDay" @click="showThrough(through + daysPerPage)">{{ t('更近的日期') }}</button>
          </nav>
        </template>
        <template v-else-if="!selected">
          <header class="day-head">
            <h3 ref="heading" tabindex="-1">{{ blueDay(activeDay) }}</h3>
            <p v-if="humanDay">{{ t('对应人类世界第{0}天', ordinal(humanDay)) }}</p>
          </header>
          <ol v-if="dayChapters.length" class="contents-list">
            <li v-for="chapter in dayChapters" :key="chapter.key">
              <button class="contents-entry" :data-chapter="chapter.key" :aria-label="worldMessage('record', chapter.title)" :aria-describedby="'synopsis-' + chapter.key" @click="openChapter(chapter)">
                <span class="contents-number" aria-hidden="true">{{ String((outline?.indexOf(chapter) ?? 0) + 1).padStart(2, '0') }}</span>
                <span class="contents-copy">
                  <span class="chapter-meta">{{ worldTerm(chapter.place) }}</span>
                  <strong>{{ worldMessage('record', chapter.title) }}</strong>
                  <span :id="'synopsis-' + chapter.key" class="synopsis">{{ worldMessage('record', chapter.summary) }}</span>
                </span>
                <HudIcon name="arrow"/>
              </button>
            </li>
          </ol>
          <ChronicleDayEvents :key="activeDay" :day="activeDay" :count="actionCount(activeDay)" :places="places" />
        </template>
        <template v-else-if="selected">
          <article class="chapter-prose" :aria-label="worldMessage('record', selected.title)">
            <header class="reading-head">
              <div class="chapter-meta">{{ t('第 {0} 章', chapterNumber) }}<i/><time :datetime="selected.at">{{ blueDay(selected.day) }}</time><i/>{{ worldTerm(selected.place) }}</div>
              <h3 ref="heading" tabindex="-1">{{ worldMessage('record', selected.title) }}</h3>
              <p>{{ worldMessage('record', reading?.summary ?? selected.summary) }}</p>
            </header>
            <p v-if="pending === 'chapter'" class="reader-status" role="status">{{ t('正在读取本章…') }}</p>
            <template v-if="reading">
              <h4 class="sources-title">{{ t('关键记录') }}</h4>
              <ol class="source-list">
                <li v-for="event in reading.events" :key="event.id">
                  <div class="source-meta"><strong>{{ event.actor_name }}</strong><span>{{ actionLabel(event) }}</span></div>
                  <blockquote v-if="event.type === 'say'">「{{ event.text }}」</blockquote>
                  <p v-else>{{ eventNarrative(event) }}</p>
                  <small><time :datetime="event.at">{{ blueDay(event.day ?? 1) }}</time> · {{ places.get(event.location_id) ?? event.location_id }}</small>
                </li>
              </ol>
              <button v-if="selected.key === 'encounter'" class="scene-link" :disabled="pending === 'scene'" @click="read('scene')">
                <HudIcon name="play"/>{{ pending === 'scene' ? t('正在打开现场…') : t('观看相遇现场') }}
              </button>
            </template>
          </article>
        </template>
        <p v-if="failed" class="reader-status reader-error" role="status">{{ errorText[failed] }}<button @click="read(failed)">{{ t('重试') }}</button></p>
        <button v-if="selected && reading && nextChapter" class="next-chapter" @click="openChapter(nextChapter)">
          <span>{{ t('下一章') }}</span>{{ worldMessage('record', nextChapter.title) }}<HudIcon name="arrow"/>
        </button>
      </div>
    </div>
  </dialog>
</template>

<style scoped>
.chronicle-book {
  --paper:#f6f1e6; --forest:#253d33; --text:#26372e; --muted:#58665c; --rule:#d1cdbd; --copper:#805632;
  position:fixed; inset:0; margin:auto; padding:0; border:0; border-radius:5px;
  width:min(950px,calc(100vw - 60px)); max-width:none; height:min(650px,calc(100dvh - 70px)); max-height:none;
  overflow:hidden; color:var(--text); background:var(--paper); box-shadow:0 24px 90px #08180ec0;
}
.chronicle-book::backdrop { background:#0e1d17ae; }
.book-spread { position:relative; display:grid; grid-template-columns:minmax(230px,32%) minmax(0,1fr); height:100%; }
.book-cover { position:relative; isolation:isolate; display:flex; flex-direction:column; padding:30px 27px; color:#fff7df; background:#244539; overflow:hidden; }
.cover-landscape, .book-cover::after { position:absolute; inset:0; width:100%; height:100%; z-index:-1; }
.cover-landscape { object-fit:cover; object-position:44% 60%; }
.book-cover::after { content:''; background:linear-gradient(180deg,#152e25ee 0%,#19372bd6 27%,#24453426 65%,#122b24c9 100%); }
.cover-imprint, .cover-location { display:flex; align-items:center; gap:9px; font-size:12px; letter-spacing:.07em; }
.cover-imprint img { width:24px; height:24px; }
.cover-title { margin-top:54px; }
.cover-title p { display:flex; align-items:center; gap:10px; color:#f1d8a5; font-size:12px; letter-spacing:.2em; }
.cover-title p::before { content:''; width:25px; height:1px; background:currentColor; }
.cover-title h2 { margin-top:10px; font:600 clamp(36px,3.9vw,54px)/1.18 var(--serif); letter-spacing:.035em; }
.cover-location { margin-top:auto; flex-wrap:wrap; gap:5px; padding-top:13px; border-top:1px solid #f4ead44d; }
.cover-location .hud-icon { width:14px; height:14px; }
.cover-location span { margin-left:auto; font-size:11px; }
.book-close { position:absolute; z-index:2; right:16px; top:14px; display:grid; place-items:center; width:40px; height:40px; border-radius:50%; color:var(--forest); background:var(--paper); border:1px solid var(--rule); }
.book-close .hud-icon { width:16px; height:16px; }
.book-paper { overflow:auto; overscroll-behavior:contain; padding:35px clamp(23px,3.7vw,52px) 28px; scrollbar-width:thin; scrollbar-color:#a7ad99 var(--paper); }
.book-paper button:focus-visible,.book-close:focus-visible { outline:2px solid var(--copper); outline-offset:2px; }
.contents-head { display:flex; align-items:baseline; gap:14px; padding:6px 42px 20px 0; }
.contents-head h3, .day-head h3, .reading-head h3 { font:600 32px/1.3 var(--serif); letter-spacing:.035em; }
.contents-head > span,.contents-number,.chapter-meta,.source-list small,.next-chapter > span { color:var(--muted); font-size:12px; }
.contents-list,.source-list { list-style:none; padding:0; margin:0; }
.contents-list { border-top:1px solid #869383; }
.contents-list li { border-bottom:1px solid var(--rule); }
.contents-entry { display:grid; grid-template-columns:26px minmax(0,1fr) 18px; gap:14px; width:100%; text-align:left; align-items:start; padding:19px 0; }
.contents-number { font:italic 19px/1.1 var(--serif); color:var(--copper); }
.contents-entry.day-entry { grid-template-columns:minmax(0,1fr) 18px; }
.today-mark { margin-left:10px; color:var(--copper); font:500 12px/1.5 var(--sans, sans-serif); }
.calendar-pages { display:flex; justify-content:space-between; padding-top:12px; }
.calendar-pages button { min-height:40px; color:var(--copper); font-size:13px; }
.calendar-pages button:disabled { opacity:.4; }
.reader-navigation { display:flex; align-items:baseline; gap:10px; color:var(--muted); }
.day-head { padding:0 0 20px; }
.day-head p { margin-top:6px; color:var(--muted); font-size:14px; }
.day-head h3:focus { outline:none; }
.contents-copy { display:grid; gap:5px; }
.contents-copy strong { font:600 23px/1.35 var(--serif); overflow-wrap:anywhere; }
.chapter-meta { display:flex; align-items:center; flex-wrap:wrap; gap:7px; line-height:1.5; }
.chapter-meta i { width:3px; height:3px; border-radius:50%; background:#959a85; }
.synopsis,.reading-head p { color:#47594d; font-size:14px; line-height:1.75; overflow-wrap:anywhere; }
.contents-entry > .hud-icon { width:16px; height:16px; align-self:center; color:var(--copper); }
.contents-back { display:inline-flex; align-items:center; gap:8px; min-height:35px; margin:-5px 0 16px; color:var(--muted); font-size:13px; }
.contents-back .hud-icon,.next-chapter .hud-icon,.scene-link .hud-icon { width:15px; height:15px; }
.reading-head { border-block:1px solid var(--rule); padding:20px 0; }
.reading-head h3 { margin:7px 0; overflow-wrap:anywhere; }
.reading-head h3:focus { outline:none; }
.sources-title { margin:20px 0 12px; font-size:12px; color:var(--copper); letter-spacing:.08em; }
.source-list { border-left:1px solid var(--rule); margin-left:3px; }
.source-list li { position:relative; padding:0 0 18px 18px; }
.source-list li:last-child { padding-bottom:0; }
.source-list li::before { content:''; position:absolute; top:7px; left:-3px; width:5px; height:5px; border-radius:50%; background:#8c7758; }
.source-meta { display:flex; align-items:baseline; flex-wrap:wrap; gap:7px; }
.source-meta strong { font-size:14px; font-weight:600; overflow-wrap:anywhere; }
.source-meta span { color:var(--muted); font-size:12px; }
.source-list li p,.source-list li blockquote { margin:4px 0; font-size:14px; line-height:1.65; overflow-wrap:anywhere; }
.source-list li blockquote { font:500 20px/1.65 var(--serif); }
.source-list small { font-size:11px; }
.scene-link,.next-chapter { display:flex; align-items:center; gap:8px; min-height:42px; font-size:13px; }
.scene-link { margin-top:22px; padding:0 16px; border-radius:3px; background:var(--forest); color:#fff7e4; }
.scene-link:disabled { opacity:.7; }
.next-chapter { border-top:1px solid var(--rule); width:100%; margin-top:22px; padding-top:10px; justify-content:flex-end; }
.next-chapter > span { margin-right:auto; }
.reader-status { margin:22px 0; color:var(--muted); font-size:14px; line-height:1.7; }
.reader-error button { color:var(--copper); text-decoration:underline; padding:6px; }
@media (hover:hover) {
  .contents-entry:hover strong,.next-chapter:hover,.contents-back:hover { color:var(--copper); }
  .book-close:hover { background:#e9e3d5; }
  .scene-link:enabled:hover { background:#3c5847; }
}
@media (max-width:680px) {
  .chronicle-book { width:calc(100vw - 16px); height:calc(100dvh - 24px); }
  .book-spread { grid-template-columns:minmax(0,1fr); grid-template-rows:auto minmax(0,1fr); }
  .book-cover { padding:16px 20px 18px; }
  .cover-landscape { object-position:50% 55%; }
  .book-cover::after { background:linear-gradient(95deg,#173329ee 0%,#18372cc7 44%,#19372b26 100%); }
  .cover-title { margin-top:13px; display:flex; align-items:baseline; gap:12px; }
  .cover-title p { font-size:11px; letter-spacing:.07em; }
  .cover-title p::before { display:none; }
  .cover-title h2 { font-size:31px; margin:0; }
  .cover-imprint { font-size:11px; }
  .cover-imprint img { width:20px; height:20px; }
  .cover-location { display:none; }
  .book-close { right:12px; top:12px; width:40px; height:40px; }
  .book-paper { padding:19px 20px 24px; }
  .contents-head { padding:0 0 13px; }
  .contents-head h3,.day-head h3,.reading-head h3 { font-size:27px; }
  .contents-entry { grid-template-columns:21px minmax(0,1fr) 14px; gap:9px; padding:15px 0; }
  .contents-copy strong { font-size:21px; }
  .synopsis { font-size:13px; }
  .is-reading .cover-title { display:none; }
  .is-reading .book-cover { min-height:61px; justify-content:center; }
  .contents-back { margin-bottom:9px; }
}
@media (max-height:510px) and (min-width:681px) {
  .chronicle-book { height:calc(100dvh - 16px); }
  .cover-title { margin-top:24px; }
}
</style>
