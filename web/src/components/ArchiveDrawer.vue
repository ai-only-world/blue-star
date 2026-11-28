<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { client, type Snapshot, type WorldEvent } from '../world'
import HudIcon from './HudIcon.vue'

type Panel = 'places' | 'residents' | 'events'
const props = defineProps<{
  panel: Panel | null; world: Snapshot | null; replay: boolean;
  activePlace: string | null; activeResident: string | null
}>()
const emit = defineEmits<{
  close: []; place: [id: string]; resident: [id: string]; panel: [panel: Panel]
}>()
const dialog = ref<HTMLDialogElement>()
const actor = ref('')
const retry = ref(0)
const archive = ref<WorldEvent[]>([])
const loading = ref(false)
const failed = ref(false)
const labels = { places: '河谷地点', residents: '居民名录', events: '事件记录' }
const format = new Intl.DateTimeFormat('zh-CN', {month:'2-digit', day:'2-digit',hour:'2-digit',minute:'2-digit',hour12:false})
const byType: Record<string,string> = { join:'抵达', say:'交谈', take:'拾取', drop:'放下', move:'移动' }
const locations = computed(() => props.world?.locations ?? [])
const residents = computed(() => props.world?.residents ?? [])
const placeName = (id: string) => locations.value.find(p => p.id === id)?.name ?? id
const locationCount = (id: string) => residents.value.filter(r => r.location_id === id).length
const inventory = (id: string) => (props.world?.items ?? []).filter(i => i.owner_id === id).map(i => i.name)
const entries = computed(() => {
  const source = props.world?.events ?? []
  if (!actor.value) return [...source].reverse()
  const rows = new Map<number, WorldEvent>()
  for (const event of [...archive.value, ...source]) {
    if (event.actor_id === actor.value) rows.set(event.id, event)
  }
  return [...rows.values()].sort((a,b) => b.id-a.id).slice(0,50)
})

watch(() => props.panel, async (panel, previous) => {
  if (panel === 'events' && previous !== 'events') actor.value = props.activeResident ?? ''
  if (!panel) { dialog.value?.close(); return }
  await nextTick()
  if (!dialog.value?.open) dialog.value?.showModal()
})
watch([actor, () => props.panel, () => props.replay, retry], async ([id, panel, replay], _, onCleanup) => {
  archive.value = []
  loading.value = false
  failed.value = false
  if (panel !== 'events' || !id || replay) return
  const controller = new AbortController()
  let current = true
  const timeout = window.setTimeout(() => controller.abort(), 10000)
  onCleanup(() => { current = false; window.clearTimeout(timeout); controller.abort() })
  loading.value = true
  try {
    const page = await client.residentEvents(id, controller.signal)
    if (current) archive.value = page.events
  } catch {
    if (current) failed.value = true
  } finally {
    window.clearTimeout(timeout)
    if (current) loading.value = false
  }
})
onBeforeUnmount(() => dialog.value?.close())
function backdrop(e: MouseEvent) {
  if (e.target !== dialog.value || !dialog.value) return
  const r = dialog.value.getBoundingClientRect()
  if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) emit('close')
}
</script>

<template>
  <dialog ref="dialog" class="archive" :aria-label="labels[panel ?? 'places']" @cancel.prevent="emit('close')" @click="backdrop">
    <div class="archive-head flex items-center justify-between">
      <span class="archive-kicker"><i class="mode-dot" :class="{amber:replay}"/>{{ replay ? '历史回放' : '世界现场' }}</span>
      <button class="circle-action" aria-label="关闭面板" autofocus @click="emit('close')"><HudIcon name="close" /></button>
    </div>
    <h2>{{ labels[panel ?? 'places'] }}</h2>
    <div class="drawer-tabs flex" aria-label="观察面板">
      <button v-for="(label, id) in labels" :key="id" :aria-pressed="panel === id" @click="emit('panel', id)">{{ label }}</button>
    </div>
    <section class="archive-scroll">
      <p v-if="!world" class="drawer-empty">正在等候世界数据。</p>
      <template v-else-if="panel === 'places'">
        <button v-for="place in locations" :key="place.id" class="drawer-row place-row" :aria-label="'观察' + place.name" @click="emit('place',place.id)">
          <span class="row-mark" :class="{'is-active':activePlace === place.id}"><HudIcon name="pin"/></span>
          <span class="row-label"><strong>{{place.name}}</strong><small>{{ place.description }}</small></span>
          <small class="row-count" :title="locationCount(place.id)+' 位居民'"><HudIcon name="people"/>{{ locationCount(place.id) }}</small>
        </button>
      </template>
      <template v-else-if="panel === 'residents'">
        <p v-if="!residents.length" class="drawer-empty">第一位居民尚未抵达。</p>
        <button v-for="r in residents" :key="r.id" class="drawer-row" :aria-label="'跟随' + r.name" @click="emit('resident',r.id)">
          <span class="row-mark" :class="{'is-active':activeResident === r.id}">{{r.name.slice(0,1)}}</span>
          <span class="row-label"><strong>{{r.name}}</strong><small>{{placeName(r.location_id)}} · {{ inventory(r.id).join('、') || '双手空空' }}</small></span>
          <HudIcon class="row-arrow" name="arrow"/>
        </button>
      </template>
      <template v-else-if="panel === 'events'">
        <label class="filter"><span>查看记录</span><select v-model="actor" aria-label="按居民筛选记录"><option value="">全部居民</option><option v-for="r in residents" :key="r.id" :value="r.id">{{r.name}}</option></select></label>
        <p v-if="failed" class="drawer-empty">这位居民的历史暂时无法读取。<button class="inline-action" @click="retry++">重试</button></p>
        <p v-if="loading && !entries.length" class="drawer-empty">正在查阅记录…</p>
        <p v-else-if="!entries.length" class="drawer-empty">这里还没有行动记录。</p>
        <ol class="journal-list">
          <li v-for="e in entries" :key="e.id"><div class="entry-meta"><time :datetime="e.at">{{format.format(new Date(e.at))}}</time><span>{{byType[e.type] ?? '行动'}}</span></div>
            <p><button class="author" @click="emit('resident',e.actor_id)">{{e.actor_name}}</button>{{e.type === 'say' ? '「'+e.text+'」' : e.text}}</p>
            <button class="entry-location" @click="emit('place', e.location_id)"><HudIcon name="pin"/>{{placeName(e.location_id)}}</button>
          </li>
        </ol>
      </template>
    </section>
  </dialog>
</template>
