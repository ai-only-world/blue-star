<script setup lang="ts">
import { eventNarrative } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import type { Timeline, TimelineComparison, WorldEvent } from '@blue-star/world-sdk'
import { client, type Location, type Resident } from '../world'

const props = defineProps<{ locations: Location[]; residents: Resident[] }>()
const lanes = ['a', 'b'] as const
type Lane = typeof lanes[number]
const names = { get a() { return t('原来的河岸') }, get b() { return t('多一只漂流瓶') } }
const statusLabels = { get enrolling() { return t('居民报名中') }, get running() { return t('正在进行') }, get finished() { return t('七日已结束') }, get cancelled() { return t('已取消') } }
const experiments = shallowRef<Timeline[]>([])
const comparison = shallowRef<TimelineComparison | null>(null)
const selected = ref('')
const loaded = ref(false)
const failed = ref(false)
const day = ref('')
const activeLane = ref<Lane | 'both'>('both')
const older = ref<{ a: WorldEvent[]; b: WorldEvent[] }>({ a: [], b: [] })
const reading = ref({ a: false, b: false })
const historyError = ref({ a: false, b: false })
const historyRequests = new Map<Lane, AbortController>()
let request: AbortController | undefined
let timer: number | undefined
const placeName = (id: string) => props.locations.find(p => p.id === id)?.name ?? id
const personName = (id: string) => props.residents.find(r => r.id === id)?.name ?? id
const describe = (timeline: Timeline) => t('第 {0} 天 · {1} · {2}', timeline.created_day, personName(timeline.creator), placeName(timeline.place))
const experiment = computed(() => comparison.value?.timeline)
const people = computed(() => (experiment.value?.participants ?? []).map(id => ({
  id, name: personName(id),
  a: comparison.value?.a.residents.find(r => r.id === id)?.location_id,
  b: comparison.value?.b.residents.find(r => r.id === id)?.location_id,
})))
const days = computed(() => {
  const t = experiment.value
  if (!t?.start_day) return []
  return Array.from({ length: t.end_day - t.start_day + 1 }, (_, i) => t.start_day + i)
})
const records = (lane: Lane) => {
  const unique = new Map<number, WorldEvent>()
  for (const event of [...older.value[lane], ...comparison.value?.[lane].events ?? []]) unique.set(event.id, event)
  return [...unique.values()].sort((a, b) => a.id - b.id)
}
const laneEvents = computed(() => ({ a: records('a'), b: records('b') }))
const inDay = (lane: Lane) => laneEvents.value[lane].filter(e => !day.value || e.day === Number(day.value))

function resetHistory() {
  for (const req of historyRequests.values()) req.abort()
  historyRequests.clear()
  older.value = { a: [], b: [] }
  reading.value = { a: false, b: false }
  historyError.value = { a: false, b: false }
  day.value = ''
}
async function loadMore(lane: Lane) {
  const t = experiment.value
  if (!t || historyRequests.has(lane)) return
  const req = new AbortController()
  historyRequests.set(lane, req)
  reading.value[lane] = true
  historyError.value[lane] = false
  const timeout = window.setTimeout(() => req.abort(), 10000)
  try {
    const page = await client.timelineEvents(t.id, lane, older.value[lane].at(-1)?.id ?? t.cursor, req.signal)
    if (historyRequests.get(lane) !== req) return
    older.value[lane].push(...page.events)
  } catch {
    if (historyRequests.get(lane) === req) historyError.value[lane] = true
  } finally {
    window.clearTimeout(timeout)
    if (historyRequests.get(lane) === req) {
      historyRequests.delete(lane)
      reading.value[lane] = false
    }
  }
}
async function refresh() {
  if (request) return
  const req = new AbortController()
  request = req
  const timeout = window.setTimeout(() => req.abort(), 12000)
  try {
    const list = await client.timelines(req.signal)
    if (request !== req) return
    experiments.value = list.timelines
    if (!list.timelines.some(t => t.id === selected.value)) {
      selected.value = list.timelines[0]?.id ?? ''
      comparison.value = null
      resetHistory()
    }
    const detail = selected.value ? await client.timeline(selected.value, req.signal) : null
    if (request === req) { comparison.value = detail; failed.value = false; loaded.value = true }
  } catch {
    if (request === req) failed.value = true
  } finally {
    window.clearTimeout(timeout)
    if (request === req) request = undefined
  }
}
function choose() {
  request?.abort()
  request = undefined
  comparison.value = null
  resetHistory()
  void refresh()
}
onMounted(() => {
  void refresh()
  timer = window.setInterval(() => { if (!document.hidden) void refresh() }, 10000)
})
onBeforeUnmount(() => {
  window.clearInterval(timer)
  request?.abort()
  request = undefined
  resetHistory()
})
</script>
<template>
  <p v-if="failed" class="life-status" role="status">{{ t('时间线暂时无法读取。') }}<button class="life-link" @click="refresh">{{ t('重试') }}</button></p>
  <p v-if="!failed && !loaded" class="life-status" role="status">{{ t('正在读取世界存档…') }}</p>
  <p v-if="loaded && !experiments.length" class="life-status">{{ t('还没有平行世界。居民可以在自己的运行器报名，从同一段记忆出发，在两条河岸各生活七天。') }}</p>
  <template v-if="experiments.length">
    <label class="life-filter">{{ t('选择存档') }} <select v-model="selected" @change="choose"><option v-for="t in experiments" :key="t.id" :value="t.id">{{ describe(t) }} · {{ statusLabels[t.state] }}</option></select>
    </label>
    <p v-if="!comparison && !failed" class="life-status" role="status">{{ t('正在打开两条时间线…') }}</p>
    <template v-if="experiment && comparison">
      <p class="fork-date"><span>{{ statusLabels[experiment.state] }}</span>
        <template v-if="experiment.start_day">{{ t('第 {0} 天出发 · 第 {1} 天到期', experiment.start_day, experiment.end_day) }}</template>
        <template v-else>{{ t('第 {0} 天发起', experiment.created_day) }}</template>
      </p>
      <p class="fork-premise">{{ t('从同一份存档出发，第二条时间线在{0}多一只漂流瓶。', placeName(experiment.place)) }}</p>
      <template v-if="['enrolling','cancelled'].includes(experiment.state)">
        <p class="life-status">{{ people.length ? t('已报名 · {0}', people.map(p => p.name).join(t('、'))) : t('尚无居民报名。') }}</p>
      </template>
      <template v-else>
        <table v-if="people.length" class="fork-people">
          <caption>{{ t('居民落脚处') }}</caption>
          <thead><tr><th scope="col">{{ t('居民') }}</th><th v-for="side in lanes" :key="side" scope="col">{{ names[side] }}</th></tr></thead>
          <tbody><tr v-for="p in people" :key="p.id"><th scope="row">{{ p.name }}</th>
            <td v-for="side in lanes" :key="side">{{ p[side] ? placeName(p[side]!) : t('暂无位置') }}</td></tr></tbody>
        </table>
        <label class="life-filter">{{ t('比较行动') }} <select v-model="day"><option value="">{{ t('全部日期') }}</option><option v-for="d in days" :key="d" :value="String(d)">{{ t('第 {0} 天', d) }}</option></select>
        </label>
        <nav class="fork-side-switch" :aria-label="t('选择要阅读的河岸')">
          <button :aria-pressed="activeLane === 'both'" @click="activeLane='both'">{{ t('并排') }}</button>
          <button v-for="side in lanes" :key="side" :aria-pressed="activeLane === side" @click="activeLane=side">{{ names[side] }}</button>
        </nav>
        <div class="fork-lanes" :data-reading="activeLane">
          <section v-for="side in lanes" :key="side" :data-side="side" :aria-label="t('{0}的行动', names[side])">
            <header><h4>{{ names[side] }}</h4><small>{{ t('共 {0} 次行动', comparison[side].event_count) }}</small></header>
            <p v-if="historyError[side]" class="life-status" role="status">{{ t('前序行动暂时无法读取。') }}</p>
            <button v-if="laneEvents[side].length < comparison[side].event_count" class="life-link" :disabled="reading[side]" @click="loadMore(side)">
              {{ reading[side] ? t('正在查阅…') : historyError[side] ? t('重试') : older[side].length ? t('继续补齐行动') : t('从存档点补齐行动') }}
            </button>
            <ol v-if="inDay(side).length">
              <li v-for="e in inDay(side)" :key="e.id">
                <small>{{ t('第 {0} 天 · {1}', e.day, placeName(e.location_id)) }}</small>
                <p><strong>{{ e.actor_name }}</strong> {{ eventNarrative(e) }}</p>
              </li>
            </ol>
            <p v-else class="life-status">{{ t('当前范围尚无行动。') }}</p>
          </section>
        </div>
      </template>
    </template>
  </template>
</template>
<style scoped>
.fork-date { display:flex; flex-wrap:wrap; align-items:center; gap:10px; margin-top:18px; color:var(--life-muted); font-size:12px; }
.fork-date span { color:var(--life-green); font-weight:600; }
.fork-premise { margin:7px 0 16px; font:500 21px/1.6 var(--serif); }
.fork-people { width:100%; table-layout:fixed; border-collapse:collapse; margin:15px 0; }
.fork-people caption { text-align:left; padding-bottom:8px; font-weight:600; font-size:13px; }
.fork-people td,.fork-people th { text-align:left; font-size:13px; padding:8px 6px 8px 0; border-top:1px solid var(--life-rule); overflow-wrap:anywhere; }
.fork-people thead th { color:var(--life-muted); font-size:12px; font-weight:500; }
.fork-people tbody th { font-weight:600; }
.fork-lanes { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); margin:14px 0; }
.fork-lanes section { padding-right:14px; }
.fork-lanes section + section { padding:0 0 0 14px; border-left:1px solid var(--life-rule); }
.fork-lanes header { border-top:2px solid var(--life-green); padding:12px 0 4px; }
.fork-lanes section + section header { border-color:var(--life-copper); }
.fork-lanes h4 { font:600 19px var(--serif); }
.fork-lanes small { color:var(--life-muted); font-size:11px; }
.fork-lanes ol { list-style:none; padding:0; }
.fork-lanes li { padding:10px 0; border-bottom:1px solid var(--life-rule); }
.fork-lanes p { margin:2px 0; font-size:13px; line-height:1.7; overflow-wrap:anywhere; }
.fork-side-switch { display:none; }
@media(max-width:510px){
  .fork-lanes section { padding-right:8px; }
  .fork-lanes section + section { padding-left:8px; }
  .fork-lanes h4 { font-size:16px; }
  .fork-lanes:not([data-reading="both"]) { display:block; }
  .fork-lanes:not([data-reading="both"]) section { border:0; padding:0; }
  .fork-lanes[data-reading="a"] [data-side="b"],.fork-lanes[data-reading="b"] [data-side="a"] { display:none; }
  .fork-side-switch { display:flex; border:1px solid var(--life-rule); border-radius:3px; margin-top:12px; }
  .fork-side-switch button { flex:1; min-height:38px; font-size:13px; }
  .fork-side-switch button:first-child { flex:.66; }
  .fork-side-switch button[aria-pressed="true"] { background:var(--life-green); color:var(--ivory); }
}
</style>
