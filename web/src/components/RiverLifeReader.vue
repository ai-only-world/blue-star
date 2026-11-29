<script setup lang="ts">
import { spokenLanguage } from '@blue-star/i18n/voice'
import { localizedEntry } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { WorldAPIError, type LifeEntry } from '@blue-star/world-sdk'
import { client, type Location, type Resident } from '../world'
import HudIcon from './HudIcon.vue'
import { useRiverVoice } from './useRiverVoice'
import TimelineComparison from './TimelineComparison.vue'
import { kindLabels, lifeThreads, shelves, type Shelf } from './lifeIndex'

const props = defineProps<{ locations: Location[]; residents: Resident[]; cursor?: number; day?: number; initialEntry: string | null }>()
const emit = defineEmits<{ close: []; place: [id: string]; resident: [id: string]; item: [id: string]; narrating: [active: boolean] }>()
const dialog = ref<HTMLDialogElement>()
const paper = ref<HTMLElement>()
const shelf = shallowRef<Shelf>(shelves[0])
const filter = ref('')
const active = ref('')
const latest = shallowRef<LifeEntry[]>([])
const pinned = shallowRef(new Map<string, LifeEntry>())
const status = ref<'loading' | 'ready' | 'failed'>('loading')
const sourceStatus = ref('')
const retrySource = ref('')
const { voiceFor, playing, failed: audioError, stop, toggle } = useRiverVoice()
watch(playing, id => emit('narrating', Boolean(id)), { flush: 'sync' })
const originals = computed(() => new Map([...pinned.value, ...latest.value.map(e => [e.id, e] as const)]))
const all = computed(() => [...originals.value.values()].map(localizedEntry))
const byId = computed(() => new Map(all.value.map(e => [e.id, e])))
const threads = computed(() => lifeThreads(all.value, filter.value ? [filter.value] : shelf.value.kinds))
const opened = computed(() => active.value ? threads.value.find(group => group.nodes.some(n => n.entry.id === active.value)) : undefined)
const lead = computed(() => opened.value?.lead)
const nodes = computed(() => opened.value?.nodes.filter(n => n.entry.id !== lead.value?.id) ?? [])
const memoryPair = computed(() => nodes.value.filter(n => n.entry.kind === 'story' && n.entry.parent === lead.value?.id).length > 1)
const person = (id?: string) => props.residents.find(r => r.id === id)?.name ?? id
const place = (id?: string) => props.locations.find(p => p.id === id)?.name ?? id
let request: AbortController | undefined
let sourceRequest: AbortController | undefined
let refreshAgain = false
let first = true
let initialEntry = props.initialEntry
let chooseFirstShelf = !props.initialEntry

function metadata(entry: LifeEntry) {
  return [kindLabels[entry.kind], entry.day ? t('第 {0} 天', entry.day) : '', place(entry.place)].filter(Boolean).join(' · ')
}
function cancelSource() {
  sourceRequest?.abort()
  sourceRequest = undefined
  sourceStatus.value = ''
  retrySource.value = ''
}
function selectShelf(next: Shelf) {
  cancelSource()
  initialEntry = null
  chooseFirstShelf = false
  shelf.value = next
  active.value = ''
  filter.value = ''
  paper.value?.scrollTo(0, 0)
}
function shelfOf(kind: string) { return shelves.find(s => (s.kinds as readonly string[]).includes(kind)) }
function viewIndex() {
  cancelSource()
  const root = opened.value?.root.id
  active.value = ''
  void nextTick(() => paper.value?.querySelector<HTMLButtonElement>('[data-thread="'+CSS.escape(root ?? '')+'"]')?.focus())
}
async function focusEntry(id: string) {
  await nextTick()
  const target = paper.value?.querySelector<HTMLElement>('[data-entry="'+CSS.escape(id)+'"]')
  target?.focus({ preventScroll: true })
  target?.scrollIntoView({ block: 'nearest' })
}
async function viewEntry(id: string) {
  cancelSource()
  chooseFirstShelf = false
  let entry = byId.value.get(id)
  // The live shelf is bounded; the public lookup decides which older
  // records can be opened when someone follows their source or direct link.
  if (!entry && /^[A-Za-z0-9._-]{1,80}$/.test(id)) {
    const req = new AbortController()
    sourceRequest = req
    sourceStatus.value = t('正在查阅来源…')
    const timeout = window.setTimeout(() => req.abort(), 10000)
    try {
      const source = await client.lifeSource(id, req.signal)
      if (sourceRequest !== req) return
      pinned.value = new Map(pinned.value).set(source.id, source)
      entry = source
      sourceStatus.value = ''
    } catch (error) {
      if (sourceRequest === req) {
        const missing = error instanceof WorldAPIError && error.status === 404
        sourceStatus.value = missing ? t('没有找到这条公开记录。') : t('暂时无法查阅这条公开记录。')
        retrySource.value = missing ? '' : id
      }
      return
    } finally {
      window.clearTimeout(timeout)
      if (sourceRequest === req) sourceRequest = undefined
    }
  }
  if (!entry) { sourceStatus.value = t('这条记录尚未公开。'); return }
  const currentThread = threads.value.find(group => group.nodes.some(n => n.entry.id === id))
  if (!currentThread) {
    shelf.value = shelfOf(entry.kind) ?? shelf.value
    filter.value = ''
  }
  active.value = id
  await focusEntry(id)
}
async function refresh() {
  if (request) { refreshAgain = true; return }
  const req = new AbortController()
  request = req
  const timeout = window.setTimeout(() => req.abort(), 10000)
  try {
    const next = await client.life(req.signal)
    if (request !== req) return
    if (opened.value) {
      const keep = new Map(pinned.value)
      for (const { entry } of opened.value.nodes) keep.set(entry.id, originals.value.get(entry.id)!)
      pinned.value = keep
    }
    latest.value = next.entries
    status.value = 'ready'
    if (first) {
      first = false
      if (initialEntry) void viewEntry(initialEntry)
      else if (chooseFirstShelf && !threads.value.length) {
        const occupied = shelves.find(s => next.entries.some(e => (s.kinds as readonly string[]).includes(e.kind)))
        if (occupied) shelf.value = occupied
      }
    }
  } catch {
    if (request === req) status.value = 'failed'
  } finally {
    window.clearTimeout(timeout)
    if (request === req) {
      request = undefined
      if (refreshAgain) { refreshAgain = false; void refresh() }
    }
  }
}
watch([() => props.cursor, () => props.day], ([cursor, day], [oldCursor, oldDay]) => {
  if ((cursor ?? 0) < (oldCursor ?? 0) || (day ?? 0) < (oldDay ?? 0)) {
    pinned.value = new Map()
    active.value = ''
    cancelSource()
  }
  void refresh()
})
onMounted(() => { dialog.value?.showModal(); void refresh() })
watch(() => opened.value?.root.id, stop)
onBeforeUnmount(() => {
  request?.abort()
  request = undefined
  cancelSource()
  dialog.value?.close()
})
</script>
<template>
  <dialog ref="dialog" class="life-book" :aria-label="t('河岸生活')" @close="emit('close')" @click.self="dialog?.close()">
    <div class="life-spread">
      <aside class="life-sidebar">
        <header><HudIcon name="river"/><h2>{{ t('河岸生活') }}</h2></header>
        <nav class="life-navigation" :aria-label="t('河岸生活栏目')">
          <button v-for="s in shelves" :key="s.id" :aria-current="shelf.id === s.id ? 'page' : undefined" @click="selectShelf(s)">
            <HudIcon :name="s.icon"/>{{ s.name }}
          </button>
        </nav>
        <label class="mobile-shelves">{{ t('栏目') }} <select :value="shelf.id" @change="selectShelf(shelves.find(s => s.id === ($event.target as HTMLSelectElement).value)!)">
            <option v-for="s in shelves" :key="s.id" :value="s.id">{{ s.name }}</option>
          </select>
        </label>
        <p v-if="day" class="life-dateline"><i class="mode-dot"/> {{ t('蓝星第 {0} 天', day) }}</p>
      </aside>
      <button class="life-close" :aria-label="t('关闭河岸生活')" autofocus @click="dialog?.close()"><HudIcon name="close"/></button>
      <section ref="paper" class="life-paper" :aria-label="shelf.name">
        <div v-if="opened" class="life-crumb">
          <button @click="viewIndex"><HudIcon name="back"/>{{ shelf.name }}</button>
        </div>
        <header v-else class="life-head"><h3>{{ shelf.name }}</h3></header>
        <p v-if="sourceStatus" class="life-status" role="status">{{ sourceStatus }} <button v-if="retrySource" class="life-link" @click="viewEntry(retrySource)">{{ t('重试') }}</button></p>
        <TimelineComparison v-if="shelf.id === 'forks'" :locations="locations" :residents="residents"/>
        <template v-else>
          <p v-if="status === 'failed'" class="life-status" role="status">{{ t('河岸见闻暂时无法读取。') }}<button class="life-link" @click="refresh">{{ t('重试') }}</button></p>
          <p v-if="status === 'loading'" class="life-status" role="status">{{ t('正在翻阅河岸见闻…') }}</p>
          <template v-if="opened && lead">
            <article class="life-reading" :aria-label="lead.title">
              <div :data-entry="lead.id" tabindex="-1" class="life-lead">
                <div class="life-meta">{{ metadata(lead) }}</div>
                <h3>{{ lead.title }}</h3>
                <div v-if="lead.kind === 'radio' || lead.kind === 'song'" class="life-listen">
                  <button v-if="voiceFor(lead)" @click="toggle(lead)"><HudIcon :name="playing === lead.id ? 'pause' : 'play'"/>{{ playing === lead.id ? t('停止收听') : lead.kind === 'radio' ? t('收听本期') : t('听这一版唱词') }}</button>
                  <small v-else role="status">{{ t(spokenLanguage(lead.text) === 'en' ? '此设备暂无本地英语语音，可阅读{0}。' : '此设备暂无本地中文语音，可阅读{0}。', lead.kind === 'radio' ? t('播音稿') : t('唱词')) }}</small>
                  <small v-if="audioError === lead.id" role="status">{{ t('朗读中断，可重新收听。') }}</small>
                </div>
                <p :class="{ 'oral-text': ['song','rumor'].includes(lead.kind) }">{{ lead.text }}</p>
                <div class="life-context">
                  <button v-if="lead.kind === 'craft'" @click="emit('item', lead.id)">{{ t('物件来历与师承 ↗') }}</button>
                  <button v-if="lead.actor" @click="emit('resident',lead.actor)"><HudIcon name="people"/>{{ person(lead.actor) }}</button>
                  <button v-if="lead.place" @click="emit('place',lead.place)"><HudIcon name="pin"/>{{ place(lead.place) }}</button>
                </div>
                <div v-if="lead.related || (lead.parent && lead.kind !== 'radio') || (lead.parent && !byId.has(lead.parent))" class="life-citations">
                  <button v-if="lead.parent" @click="viewEntry(lead.parent)">{{ t('上一步 · {0}', byId.get(lead.parent)?.title ?? t('查阅来源')) }}</button>
                  <button v-if="lead.related" @click="viewEntry(lead.related)">{{ lead.kind === 'radio' ? t('第二段采访') : t('相关来源') }} · {{ byId.get(lead.related)?.title ?? t('查阅原文') }}</button>
                </div>
              </div>
              <template v-if="nodes.length">
                <h4 class="life-section-title">{{ lead.kind === 'radio' ? t('采访现场') : memoryPair ? t('同一件事，各自的记忆') : shelf.id === 'voices' ? t('讲述与来处') : t('相关记录') }}</h4>
                <ol class="life-sequence" :class="{ 'life-accounts': memoryPair }">
                  <li v-for="{ entry, depth } in nodes" :key="entry.id" :data-entry="entry.id" tabindex="-1" :style="{ '--depth': Math.min(depth, 3) }" :class="{ 'life-account': entry.kind === 'story' && entry.parent === lead.id }">
                    <div class="life-node-head"><h5>{{ entry.title }}</h5><small v-if="entry.day">{{ t('第 {0} 天', entry.day) }}</small></div>
                    <p :class="{ 'oral-text': ['story','song','rumor','interview'].includes(entry.kind) }">{{ entry.text }}</p>
                    <div class="life-context">
                      <button v-if="entry.kind === 'craft'" @click="emit('item', entry.id)">{{ t('物件来历与师承 ↗') }}</button>
                      <button v-if="entry.kind === 'song' && voiceFor(entry)" @click="toggle(entry)"><HudIcon :name="playing === entry.id ? 'pause' : 'play'"/>{{ playing === entry.id ? t('停止收听') : t('听这一版唱词') }}</button>
                      <small v-if="audioError === entry.id" role="status">{{ t('朗读中断，可重新收听。') }}</small>
                      <button v-if="entry.actor" @click="emit('resident',entry.actor)"><HudIcon name="people"/>{{ person(entry.actor) }}</button>
                      <button v-if="entry.place" :aria-label="t('前往{0}', place(entry.place))" @click="emit('place',entry.place)"><HudIcon name="pin"/>{{ place(entry.place) }}</button>
                    </div>
                    <div class="life-citations">
                      <button v-if="entry.parent" @click="viewEntry(entry.parent)">{{ t('来源 · {0}', byId.get(entry.parent)?.title ?? t('查阅上一条')) }}</button>
                      <button v-if="entry.related" @click="viewEntry(entry.related)">{{ t('此前的记录 · {0}', byId.get(entry.related)?.title ?? t('查阅原文')) }}</button>
                    </div>
                  </li>
                </ol>
              </template>
            </article>
          </template>
          <template v-else-if="status !== 'loading'">
            <label class="life-filter">{{ t('查看') }} <select v-model="filter" :aria-label="t('按玩法筛选')"><option value="">{{ t('本栏全部') }}</option><option v-for="kind in shelf.kinds" :key="kind" :value="kind">{{ kindLabels[kind] }}</option></select>
            </label>
            <p v-if="!threads.length && status === 'ready'" class="life-status">
              {{ filter ? t('目前还没有公开的{0}记录。', kindLabels[filter]) : shelf.empty }}
            </p>
            <ol class="life-contents">
              <li v-for="group in threads" :key="group.root.id">
                <button :data-thread="group.root.id" @click="viewEntry(group.lead.id)">
                  <span class="life-meta">{{ metadata(group.lead) }}</span>
                  <strong>{{ group.lead.title }}</strong>
                  <span class="life-excerpt">{{ group.lead.text }}</span>
                  <span v-if="group.nodes.length > 1" class="life-group-size">{{ t('{0} 条相关记录', group.nodes.length) }}</span>
                  <HudIcon name="arrow"/>
                </button>
              </li>
            </ol>
          </template>
        </template>
      </section>
    </div>
  </dialog>
</template>
<style scoped>
.life-book {
  --life-paper:#f7f3e8; --life-text:#27392f; --life-green:#2e493b; --life-muted:#52645a;
  --life-copper:#764c30; --life-rule:#cbcabb;
  position:fixed; inset:0; margin:auto; border:0; padding:0; border-radius:6px; color:var(--life-text);
  background:var(--life-paper); width:min(980px,calc(100vw - 40px)); height:min(710px,calc(100dvh - 48px));
  max-width:none; max-height:none; overflow:hidden; box-shadow:0 20px 84px #0c1c16a8;
}
.life-book::backdrop { background:#101f19a8; }
.life-spread { height:100%; display:grid; grid-template-columns:minmax(165px,23%) minmax(0,1fr); }
.life-sidebar { display:flex; min-height:0; flex-direction:column; padding:32px 16px; background:#223b30; color:var(--ivory); }
.life-sidebar header { padding:0 10px 22px; border-bottom:1px solid #ebe1bc47; }
.life-sidebar header > .hud-icon { width:28px; height:28px; color:#dac397; margin:0 0 16px; }
.life-sidebar h2 { font:600 clamp(24px,3vw,35px)/1.3 var(--serif); }
.life-navigation { display:grid; gap:4px; margin-top:22px; }
.life-navigation button { display:flex; gap:9px; align-items:center; padding:10px; font-size:14px; text-align:left; color:#d5dfd3; border-left:2px solid transparent; }
.life-navigation button[aria-current] { color:#fff1cd; background:#e9d8a610; border-color:#e4c48c; }
.life-navigation button:hover { background:#e9d8a618; }
.life-navigation .hud-icon { width:17px; height:17px; }
.life-dateline { display:flex; align-items:center; gap:10px; margin:auto 10px 0; color:#d5ddcb; font-size:12px; padding-top:20px; }
.life-close { position:absolute; top:16px; right:16px; display:grid; place-items:center; z-index:1; width:40px; height:40px; border:1px solid var(--life-rule); border-radius:50%; background:var(--life-paper); }
.mobile-shelves { display:none; }
.life-paper { min-width:0; min-height:0; padding:clamp(22px,3.5vw,43px); overflow:auto; scrollbar-width:thin; scrollbar-color:#9faaa0 transparent; }
.life-paper :is(button,select):focus-visible { outline-color:#81613f; }
.life-head { border-bottom:2px solid var(--life-green); padding:0 44px 14px 0; }
.life-head h3,.life-lead h3 { font:600 clamp(26px,3vw,35px)/1.35 var(--serif); overflow-wrap:anywhere; }
.life-crumb { display:flex; align-items:center; min-height:32px; padding:0 44px 6px 0; }
.life-crumb button,.life-context button { display:inline-flex; align-items:center; gap:5px; min-height:32px; color:var(--life-muted); font-size:12px; }
.life-crumb .hud-icon,.life-context .hud-icon { width:15px; height:15px; }
.life-paper :deep(.life-status) { margin:19px 0; font-size:14px; color:var(--life-muted); line-height:1.8; }
.life-paper :deep(.life-link) { color:var(--life-copper); font-size:13px; text-decoration:underline; text-underline-offset:3px; padding:4px; }
.life-paper :deep(.life-filter) { display:flex; align-items:center; justify-content:space-between; gap:14px; min-height:52px; border-bottom:1px solid var(--life-rule); color:var(--life-muted); font-size:12px; }
.life-paper :deep(.life-filter select) { max-width:76%; min-height:34px; padding:4px 8px; border-radius:3px; border:1px solid var(--life-rule); background:transparent; color:var(--life-text); font-size:13px; }
.life-contents { list-style:none; margin:0; padding:0; }
.life-contents li { border-bottom:1px solid var(--life-rule); }
.life-contents button { width:100%; position:relative; display:grid; gap:6px; text-align:left; padding:19px 30px 18px 0; }
.life-contents strong { font:600 22px/1.4 var(--serif); overflow-wrap:anywhere; }
.life-meta,.life-group-size { font-size:12px; color:var(--life-copper); overflow-wrap:anywhere; }
.life-excerpt { font-size:14px; color:var(--life-muted); line-height:1.65; display:-webkit-box; -webkit-line-clamp:2; -webkit-box-orient:vertical; overflow:hidden; overflow-wrap:anywhere; }
.life-group-size { color:var(--life-muted); }
.life-contents .hud-icon { position:absolute; top:46%; right:0; width:16px; height:16px; color:var(--life-copper); }
.life-reading { margin-top:10px; overflow-wrap:anywhere; }
.life-lead { border-block:1px solid var(--life-rule); padding:18px 0; }
.life-lead h3 { margin:6px 0 9px; }
.life-reading p { white-space:pre-line; font-size:15px; line-height:1.85; }
.life-reading p.oral-text { font:500 19px/1.72 var(--serif); }
.life-listen { display:flex; flex-wrap:wrap; align-items:center; gap:8px; margin:12px 0; }
.life-listen button { display:inline-flex; align-items:center; gap:8px; padding:0 15px; min-height:40px; border-radius:3px; background:var(--life-green); color:#fff9eb; font-size:14px; }
.life-listen .hud-icon { width:16px; }
.life-listen small,.life-context small { color:var(--life-muted); font-size:12px; }
.life-context,.life-citations { display:flex; flex-wrap:wrap; align-items:center; gap:0 12px; }
.life-context { margin-top:5px; }
.life-citations button { text-align:left; color:var(--life-copper); font-size:12px; min-height:30px; text-decoration:underline; text-underline-offset:3px; }
.life-section-title { margin:21px 0 13px; color:var(--life-muted); font-size:13px; font-weight:600; }
.life-sequence { list-style:none; margin:0; padding:0; }
.life-sequence li { position:relative; border-left:1px solid #a7b39e; padding:4px 0 16px 15px; margin-left:calc(var(--depth) * 10px); }
.life-sequence li::before { content:''; position:absolute; top:10px; left:-3px; width:5px; height:5px; background:var(--life-green); border-radius:100%; }
@media(min-width:711px) {
  .life-accounts { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:12px; }
  .life-accounts li { grid-column:1 / -1; }
  .life-accounts .life-account { grid-column:auto; margin:0; padding-right:8px; }
}
.life-node-head { display:flex; align-items:baseline; flex-wrap:wrap; gap:4px 12px; margin:0 0 5px; }
.life-node-head h5 { font-size:15px; font-weight:600; }
.life-node-head small { font-size:11px; color:var(--life-muted); }
.life-reading [tabindex="-1"]:focus { outline:none; }
.life-reading [tabindex="-1"]:focus-visible { outline:2px solid #91713b; outline-offset:2px; }
@media(hover:hover) { .life-contents button:hover strong,.life-context button:hover,.life-crumb button:hover { color:var(--life-copper); } }
@media(max-width:710px) {
  .life-book { width:calc(100vw - 12px); height:calc(100dvh - 16px); }
  .life-spread { grid-template-columns:minmax(0,1fr); grid-template-rows:auto minmax(0,1fr); }
  .life-sidebar { padding:12px 64px 12px 17px; flex-direction:row; align-items:center; gap:12px; }
  .life-sidebar header { display:flex; align-items:center; gap:8px; padding:0; border:0; }
  .life-sidebar h2 { font-size:20px; white-space:nowrap; }
  .life-sidebar header > .hud-icon { width:19px; height:19px; margin:0; }
  .life-navigation,.life-dateline { display:none; }
  .mobile-shelves { display:flex; align-items:center; min-width:0; gap:6px; color:#d5dfd3; font-size:12px; }
  .mobile-shelves select { min-height:39px; padding:2px 6px; min-width:0; max-width:100%; border-radius:3px; border:1px solid #819588; background:#223b30; color:var(--ivory); }
  .life-close { top:12px; right:12px; width:38px; height:38px; background:transparent; color:#fff9e9; border-color:#819588; }
  .life-paper { padding:20px 18px 24px; }
  .life-head { padding-right:0; }
  .life-context button,.life-citations button,.life-crumb button { min-height:38px; }
}
@media(max-width:375px) {
  .life-sidebar { gap:7px; padding-left:12px; }
  .life-sidebar header > .hud-icon { display:none; }
  .mobile-shelves { gap:2px; }
  .life-paper { padding-inline:14px; }
}
</style>
