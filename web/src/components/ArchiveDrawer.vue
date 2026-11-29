<script setup lang="ts">
import { eventNarrative } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { computed, nextTick, onBeforeUnmount, ref, shallowReactive, watch } from 'vue'
import { client, type Snapshot, type WorldEvent } from '../world'
import HudIcon from './HudIcon.vue'
import BodyMeters from './BodyMeters.vue'
import ResidentHistory from './ResidentHistory.vue'
import BottleRoutes from './BottleRoutes.vue'
import SocietyLedger from './SocietyLedger.vue'
import { panelNames, type Panel, actionLabel, actionGroup, chronicleTitle, goodLabels, journalTime, packContents } from './survivalLabels'
const props = defineProps<{
  panel: Panel | null; world: Snapshot | null; replay: boolean;
  activePlace: string | null; activeResident: string | null
}>()
const emit = defineEmits<{
  close: []; place: [id: string]; resident: [id: string]; panel: [panel: Panel]
}>()
const dialog = ref<HTMLDialogElement>()
const historyBack = ref<HTMLButtonElement>()
const historyResident = computed(() => typeof props.panel === 'object' ? props.panel?.history : undefined)
const title = computed(() => typeof props.panel === 'string' ? panelNames[props.panel] : t('{0}的经历', (historyResident.value?.name ?? t('居民'))))
const actor = ref('')
const journal = shallowReactive(new Map<number, WorldEvent>())
let before = 0
let request: AbortController | undefined
const hasMore = ref(false)
const loading = ref(false)
const failed = ref(false)
const labels = computed(() => props.replay ? { places: panelNames.places, residents: panelNames.residents, events: panelNames.events } : panelNames)
const group = ref('')
const groupNames = { get travel() { return t('行走与交流') }, get survival() { return t('采集与生存') }, get camp() { return t('营建与物资') }, get tribe() { return t('部落与约定') }, get life() { return t('河岸生活') } }
const survival = computed(() => props.replay ? undefined : props.world?.survival)
const bodyById = computed(() => new Map(survival.value?.bodies.map(b => [b.resident_id, b])))
const locations = computed(() => props.world?.locations ?? [])
const residents = computed(() => props.world?.residents ?? [])
const siteRows = computed(() => locations.value.map(place => ({
  place,
  ecology: survival.value?.sites.find(site => site.location_id === place.id),
  camp: survival.value?.camps.find(c => c.location_id === place.id),
})))
const placeName = (id: string) => locations.value.find(p => p.id === id)?.name ?? id
const locationCount = (id: string) => residents.value.filter(r => r.location_id === id && bodyById.value.get(r.id)?.vital?.status !== 'deceased').length
const inventory = (id: string) => packContents(
  survival.value?.packs.find(p => p.resident_id === id)?.goods,
  (props.world?.items ?? []).filter(i => i.owner_id === id).map(i => i.name),
)
const tribeName = (id: string) => survival.value?.tribes.find(t => t.members.includes(id))?.name
const entries = computed(() => {
  const rows = props.replay ? (props.world?.events ?? []) : [...journal.values()]
  return rows.filter(e => (!actor.value || e.actor_id === actor.value) &&
    (!group.value || actionGroup(e) === group.value)).sort((a, b) => b.id - a.id)
})

function remember(events: WorldEvent[]) {
  for (const e of events) {
    if (!actor.value || e.actor_id === actor.value) journal.set(e.id, e)
  }
}

function cancelRequest() {
  request?.abort()
  request = undefined
  loading.value = false
  failed.value = false
}

async function loadOlder() {
  if (request || !hasMore.value || props.panel !== 'events' || props.replay) return
  const controller = new AbortController()
  request = controller
  loading.value = true
  failed.value = false
  const timeout = window.setTimeout(() => controller.abort(), 10000)
  try {
    const page = await client.olderEvents(before, actor.value || undefined, controller.signal)
    if (request !== controller) return
    remember(page.events)
    before = page.cursor
    hasMore.value = page.has_more
  } catch {
    if (request === controller) failed.value = true
  } finally {
    window.clearTimeout(timeout)
    if (request === controller) {
      request = undefined
      loading.value = false
    }
  }
}

watch(() => props.panel, async (panel, previous) => {
  if (panel === 'events' && previous !== 'events') { actor.value = props.activeResident ?? ''; group.value = '' }
  if (!panel) { dialog.value?.close(); return }
  await nextTick()
  if (!dialog.value?.open) dialog.value?.showModal()
  if (typeof panel === 'object') historyBack.value?.focus()
  else if (panel === 'residents' && previous && typeof previous === 'object') {
    dialog.value?.querySelector<HTMLButtonElement>('[data-history="' + CSS.escape(previous.history.id) + '"]')?.focus()
  }
})
watch([actor, () => props.panel, () => props.replay, () => props.world],
  ([id, panel, replay, world], [oldId, oldPanel, oldReplay, oldWorld]) => {
    const reset = id !== oldId || panel !== oldPanel || replay !== oldReplay || !oldWorld ||
      (world && (world.cursor < oldWorld.cursor || (world.survival?.clock.tick ?? 0) < (oldWorld.survival?.clock.tick ?? 0)))
    if (reset) {
      cancelRequest()
      journal.clear()
      before = 0
      hasMore.value = false
    }
    if (panel !== 'events' || replay || !world) return
    remember(world.events)
    const first = world.events[0]?.id ?? 0
    if (reset) {
      before = id ? world.cursor + 1 : first
      hasMore.value = before > 1
      if (id) void loadOlder()
    } else if (first > oldWorld.cursor + 1) {
      // A busy world can replace its entire live window between two polls.
      // Keep the visible records and page back from the new window to fill the gap.
      cancelRequest()
      before = first
      hasMore.value = true
    }
  })
onBeforeUnmount(() => { cancelRequest(); dialog.value?.close() })
function backdrop(e: MouseEvent) {
  if (e.target !== dialog.value || !dialog.value) return
  const r = dialog.value.getBoundingClientRect()
  if (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom) emit('close')
}
</script>

<template>
  <dialog ref="dialog" class="archive" :aria-label="title" @cancel.prevent="emit('close')" @click="backdrop">
    <div class="archive-head flex items-center justify-between">
      <button v-if="historyResident" ref="historyBack" class="archive-kicker history-back" @click="emit('panel','residents')"><HudIcon name="back"/>{{ t('居民名录') }}</button>
      <span v-else class="archive-kicker"><i class="mode-dot" :class="{amber:replay}"/>{{ replay ? chronicleTitle : t('世界现场') }}</span>
      <button class="circle-action" :aria-label="t('关闭面板')" autofocus @click="emit('close')"><HudIcon name="close" /></button>
    </div>
    <h2>{{ title }}</h2>
    <ResidentHistory v-if="historyResident" :key="historyResident.id" :resident-id="historyResident.id" :locations="locations" />
    <div v-if="!historyResident" class="drawer-tabs flex" :aria-label="t('观察面板')">
      <button v-for="(label, id) in labels" :key="id" :aria-pressed="panel === id" @click="emit('panel', id)">{{ label }}</button>
    </div>
    <section v-if="!historyResident" class="archive-scroll">
      <p v-if="!world" class="drawer-empty">{{ t('正在等候世界数据。') }}</p>
      <template v-else-if="panel === 'places'">
        <article v-for="{place, ecology, camp} in siteRows" :key="place.id" class="site-folio">
        <button class="drawer-row place-row" :aria-label="t('观察{0}', place.name)" @click="emit('place',place.id)">
          <span class="row-mark" :class="{'is-active':activePlace === place.id}"><HudIcon name="pin"/></span>
          <span class="row-label"><strong>{{place.name}}</strong><small>{{ place.description }}</small></span>
          <small class="row-count" :title="t('{0} 位居民', locationCount(place.id))"><HudIcon name="people"/>{{ locationCount(place.id) }}</small>
        </button>
        <div v-if="ecology" class="site-resources" :aria-label="t('{0}自然资源', place.name)">
          <span>{{ecology.water ? t('可饮水') : t('无饮水点')}}</span>
          <span v-for="(amount, id) in ecology.resources" :key="id">{{goodLabels[id] ?? id}} {{amount}}</span>
        </div>
        <template v-if="camp">
          <p v-if="camp.complete" class="site-camp"><HudIcon name="camp"/>{{ t('已建成营地 · 公共储藏 {0}', packContents(camp.stock, []).join(t('、')) || t('空')) }}</p>
          <p v-else class="site-camp"><HudIcon name="camp"/>{{ t('营建中 · {0} / {1}', camp.progress, camp.required) }}</p>
        </template>
        </article>
      </template>
      <BottleRoutes v-else-if="panel==='bottles' && !replay" :residents="residents" :locations="locations"/>
      <template v-else-if="panel === 'society'">
        <SocietyLedger v-if="survival" :world="world" :survival="survival" @inspect-place="emit('place',$event)" @inspect-resident="emit('resident',$event)" />
        <p v-else class="drawer-empty">{{ t('等待营地和部落记录。') }}</p>
      </template>
      <template v-else-if="panel === 'residents'">
        <p v-if="!residents.length" class="drawer-empty">{{ t('第一位居民尚未抵达。') }}</p>
        <article v-for="r in residents" :key="r.id" class="resident-folio">
        <button class="drawer-row" :aria-label="t(bodyById.get(r.id)?.vital?.status === 'deceased' ? '打开纪念册{0}' : '跟随{0}', r.name)" @click="emit('resident',r.id)">
          <span class="row-mark" :class="{'is-active':activeResident === r.id}">{{r.name.slice(0,1)}}</span>
          <span class="row-label"><strong>{{r.name}}</strong><small>{{placeName(r.location_id)}}<template v-if="tribeName(r.id)"> · {{ tribeName(r.id) }}</template></small></span>
          <HudIcon class="row-arrow" name="arrow"/>
        </button>
        <BodyMeters v-if="bodyById.get(r.id)" :body="bodyById.get(r.id)!" />
        <div class="folio-footer">
          <p class="folio-pack"><HudIcon name="item"/>{{inventory(r.id).join(t('、')) || t('双手空空')}}</p>
          <button class="folio-history" :data-history="r.id" :aria-label="t('查看{0}的经历', r.name)" @click="emit('panel',{ history: r })"><HudIcon name="journal"/>{{ t('经历') }}</button>
        </div>
        </article>
      </template>
      <template v-else-if="panel === 'events'">
        <label class="filter"><span>{{ t('查看记录') }}</span><select v-model="actor" :aria-label="t('按居民筛选记录')"><option value="">{{ t('全部居民') }}</option><option v-for="r in residents" :key="r.id" :value="r.id">{{r.name}}</option></select></label>
        <label class="filter event-category"><span>{{ t('行动种类') }}</span><select v-model="group" :aria-label="t('按行动种类筛选')"><option value="">{{ t('全部行动') }}</option><option v-for="(label, id) in groupNames" :key="id" :value="id">{{label}}</option></select></label>
        <p v-if="!entries.length && !loading && !failed" class="drawer-empty">{{hasMore ? t('已查阅的记录中没有这类行动。') : t('当前范围内还没有行动记录。')}}</p>
        <ol class="journal-list">
          <li v-for="e in entries" :key="e.id"><div class="entry-meta"><time :datetime="e.at"><span v-if="e.day">{{ t('第 {0} 天 ·', e.day) }} </span>{{journalTime.format(new Date(e.at))}}</time><span>{{actionLabel(e)}}</span></div>
            <p><button class="author" @click="emit('resident',e.actor_id)">{{e.actor_name}}</button>{{e.type === 'say' ? '「'+e.text+'」' : eventNarrative(e)}}</p>
            <button class="entry-location" @click="emit('place', e.location_id)"><HudIcon name="pin"/>{{placeName(e.location_id)}}</button>
          </li>
        </ol>
        <div v-if="!replay && hasMore" class="journal-pages">
          <p v-if="failed" role="status">{{ t('历史记录暂时无法读取。') }}</p>
          <button :disabled="loading" @click="loadOlder">{{loading ? t('正在查阅…') : failed ? t('重试') : t('更早的记录')}}</button>
        </div>
      </template>
    </section>
  </dialog>
</template>
