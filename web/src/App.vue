<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import type { Encounter } from '@blue-star/world-sdk'
import { useObservatory } from './world'
import WorldScene from './WorldScene.vue'
import HudIcon from './components/HudIcon.vue'
import BackgroundMusic from './components/BackgroundMusic.vue'
import ArchiveDrawer from './components/ArchiveDrawer.vue'
import ChronicleReader from './components/ChronicleReader.vue'
import RiverLifeReader from './components/RiverLifeReader.vue'
import ResidentInvite from './components/ResidentInvite.vue'
import BiographyReader from './components/BiographyReader.vue'
import BodyMeters from './components/BodyMeters.vue'
import { actionLabel, chronicleTitle, packContents, type Panel } from './components/survivalLabels'

const { world, live, status, clock, mode, event, playing, position, steps, transition,
  startReplay, togglePlay, seek, goLive, sync } = useObservatory()
const panel = ref<Panel | null>(null)
const chronicleOpen = ref(false)
const linkedEntry = new URL(window.location.href).searchParams.get('life')
const lifeOpen = ref(Boolean(linkedEntry))
const lifeEntry = ref(linkedEntry)
const narrating = ref(false)
const playbackButton = ref<HTMLButtonElement>()
const scene = ref<InstanceType<typeof WorldScene>>()
function residentFromURL() { return new URL(window.location.href).searchParams.get('resident') }
const selectedResident = ref<string | null>(residentFromURL())
const selectedPlace = ref<string | null>(selectedResident.value ? null : new URL(window.location.href).searchParams.get('place'))
const overview = ref(false)
const unavailable = ref(false)
const seekEpoch = ref(0)
const replay = computed(() => mode.value === 'replay')
const survival = computed(() => replay.value ? undefined : world.value?.survival)
const body = computed(() => survival.value?.bodies.find(b => b.resident_id === selectedResident.value))
const locations = computed(() => world.value?.locations ?? [])
const residents = computed(() => world.value?.residents ?? [])
const items = computed(() => world.value?.items ?? [])
const subject = computed(() => residents.value.find(r => r.id === selectedResident.value))
type ArchiveRef = { kind: 'resident' | 'item' | 'event'; id: string }
const params = new URL(location.href).searchParams
const initialRecord = (['item','event','bio'] as const).find(k => params.get(k))
const record = ref<ArchiveRef | null>(initialRecord ? { kind: initialRecord === 'bio' ? 'resident' : initialRecord, id: params.get(initialRecord)! } : null)
const departed = computed(() => new Set(survival.value?.bodies.filter(b => b.vital?.status === 'deceased').map(b => b.resident_id)))
const living = computed(() => residents.value.filter(r => !departed.value.has(r.id)))
watch([selectedResident, () => body.value?.vital?.death], ([id,death]) => {
  if (id && death && !record.value) record.value = { kind: 'resident', id }
}, { immediate:true })
function closeRecord() {
  record.value = null
  for (const key of ['item','event','bio']) updateQuery(key,null)
}
const missingResident = computed(() => !replay.value && status.value === 'ready'
  && selectedResident.value !== null && !subject.value)
const focalSite = computed(() => {
  const id = subject.value?.location_id || selectedPlace.value ||
    ((replay.value || transition.value) ? event.value?.location_id : null) || residents.value[0]?.location_id
  return locations.value.find(l => l.id === id)
})
const heading = computed(() => subject.value?.name || (!overview.value && focalSite.value?.name) || '初始河谷')
const caption = computed(() => {
  if (subject.value) {
    if (departed.value.has(subject.value.id)) return '已离世 · '+(focalSite.value?.name ?? '')
    const carried = items.value.filter(i => i.owner_id === subject.value!.id).map(i => i.name)
    const goods = survival.value?.packs.find(p => p.resident_id === subject.value!.id)?.goods
    const contents = packContents(goods, carried)
    return [focalSite.value?.name, contents.length ? '携带' + contents.join('、') : '双手空空'].filter(Boolean).join(' · ')
  }
  if (overview.value || !focalSite.value) {
    return locations.value.length ? locations.value.map(l => l.name).join(' · ') : '正在连接世界服务…'
  }
  return focalSite.value.description.split('。')[0] + '。'
})
const statusText = computed(() => ({ready:'实时观察', loading:'正在连接', offline:'连接中断'}[status.value]))
const stamp = new Intl.DateTimeFormat('zh-CN',{ hour:'2-digit',minute:'2-digit',second:'2-digit',hour12:false })
const activeStamp = computed(() => event.value ? stamp.format(new Date(event.value.at)) : '')

function updateQuery(key: string, value: string | null) {
  const url = new URL(window.location.href)
  if (url.searchParams.get(key) === value) return
  if (value === null) url.searchParams.delete(key)
  else url.searchParams.set(key, value)
  window.history.replaceState(window.history.state, '', url)
}
function followResident(id: string | null) {
  selectedResident.value = id
  if (!replay.value) updateQuery('resident', id)
}
function closeLife() {
  lifeOpen.value = false
  lifeEntry.value = null
  updateQuery('life', null)
}
function openItem(id: string) {
  closeLife()
  record.value = { kind: 'item', id }
  updateQuery('item', id)
}
function clearFocus() {
  selectedPlace.value = null; followResident(null)
  if (!replay.value) updateQuery('place', null)
}
function pickPlace(id: string) {
  if (lifeOpen.value) closeLife()
  selectedPlace.value = id; followResident(null); overview.value = false; panel.value = null
  if (!replay.value) updateQuery('place', id)
}
function pickResident(id: string) {
  if (departed.value.has(id)) record.value={kind:'resident',id}
  if (lifeOpen.value) closeLife()
  followResident(id); selectedPlace.value = null; overview.value = false; panel.value = null
  if (!replay.value) updateQuery('place', null)
}
function resetCamera() {
  clearFocus(); overview.value = false; scene.value?.recenter()
}
function toggleOverview() {
  clearFocus(); overview.value = !overview.value
}
function scrub(e: Event) { seekEpoch.value++; seek(Number((e.target as HTMLInputElement).value)) }
function openChronicle() {
  if (replay.value && playing.value) togglePlay()
  chronicleOpen.value = true
}
async function playEncounter(clip: Encounter) {
  startReplay(clip)
  clearFocus()
  overview.value = false
  seekEpoch.value++
  await nextTick()
  playbackButton.value?.focus({ preventScroll:true })
}
watch(mode, () => {
  selectedResident.value = replay.value ? null : residentFromURL()
  selectedPlace.value = replay.value || selectedResident.value ? null : new URL(window.location.href).searchParams.get('place')
  overview.value = false; panel.value = null
})
</script>

<template>
  <main class="observatory">
    <div class="stage" role="region" aria-label="初始河谷三维场景">
      <WorldScene ref="scene" :locations="locations" :residents="living" :items="items" :event="event" :survival="survival"
        :selected-location-id="selectedPlace" :selected-resident-id="subject?.id"
        :camera-mode="overview ? 'overview' : 'follow'" :transition="transition" :paused="replay && !playing" :scene-epoch="mode + '-' + seekEpoch"
        @select-location="pickPlace" @select-resident="pickResident" @ready="unavailable = false" @unavailable="unavailable = true" />
      <div class="stage-shade" aria-hidden="true"></div>

      <header class="mast">
        <div class="brand flex items-center">
          <img src="/planet.svg" width="42" height="42" alt="">
          <div><span class="brand-name">蓝星</span><span class="brand-en" lang="en">Blue Star</span></div>
        </div>
        <BackgroundMusic :narrating="narrating" />
        <div class="header-right flex items-center">
          <nav class="header-nav flex" aria-label="观察站导航">
            <button v-if="!replay" aria-label="营地与部落" @click="panel='society'"><HudIcon name="camp"/><span>部落</span></button>
            <button aria-label="居民名录" @click="panel='residents'"><HudIcon name="people"/><span>居民</span></button>
            <button aria-label="事件记录" @click="panel='events'"><HudIcon name="journal"/><span>记录</span></button>
          </nav>
          <ResidentInvite />
        </div>
      </header>

      <div v-if="unavailable || status === 'offline' || missingResident" class="service-notice" role="status">
        <span v-if="unavailable">WebGL 不可用，可继续查阅地点、居民和事件。</span>
        <span v-if="missingResident">当前世界找不到链接中的居民。<button class="inline-action" @click="panel='residents'">查看居民名录</button></span>
        <span v-if="status === 'offline'">{{ world ? '连接中断，显示上次同步的世界。' : '未连接到世界服务。' }}
          <button class="inline-action" @click="sync">重新连接</button></span>
      </div>

      <div class="scene-caption">
        <div class="chapter flex items-center"><span class="chapter-line"></span><span v-if="!replay && clock" role="timer" aria-label="蓝星时间">第 {{clock.day}} 天 <span class="clock-hour mono">{{ clock.time }}</span></span><span v-else-if="replay && event?.day">第 {{event.day}} 天</span><span v-else>蓝星</span><i></i><span>{{ replay ? chronicleTitle + ' · 首次相遇' : subject ? '跟随居民' : overview ? '河谷全景' : '河谷现场' }}</span></div>
        <h1>{{heading}}</h1>
        <p class="scene-description">{{caption}}</p>
        <BodyMeters v-if="subject && body" :body="body" />
        <div class="caption-links">
          <button v-if="subject && !replay" class="browse-link" @click="record={ kind:'resident',id:subject.id }"><HudIcon name="journal"/>{{ departed.has(subject.id) ? '打开纪念册' : '查阅生平' }}</button>
          <button v-if="subject" class="browse-link" @click="panel={ history: subject }"><HudIcon name="journal"/>查看经历</button>
          <button v-if="!replay" class="browse-link" aria-haspopup="dialog" @click="lifeOpen=true"><HudIcon name="river"/>河岸生活</button>
          <button v-if="!replay" class="browse-link" @click="panel='bottles'"><HudIcon name="journal"/>漂流瓶</button>
          <button class="browse-link" aria-label="浏览地点" @click="panel='places'"><HudIcon name="pin"/>浏览地点 <HudIcon name="arrow"/></button>
        </div>
      </div>

      <div v-if="!unavailable" class="scene-tools flex flex-col" aria-label="镜头控制">
        <button aria-label="河谷全景" title="河谷全景" :aria-pressed="overview" @click="toggleOverview"><HudIcon name="map"/></button>
        <button aria-label="复位镜头" title="复位镜头" @click="resetCamera"><HudIcon name="focus"/></button>
        <span class="tool-rule"></span>
        <button aria-label="放大" title="放大" @click="scene?.zoomBy(1.25)"><HudIcon name="plus"/></button>
        <button aria-label="缩小" title="缩小" @click="scene?.zoomBy(0.8)"><HudIcon name="minus"/></button>
      </div>
    </div>

    <footer class="transport flex items-center" :class="{ 'is-replay':replay }">
      <div v-if="!replay" class="mode-readout flex items-center" aria-live="polite">
        <i class="mode-dot" :class="{offline:status !== 'ready'}"></i>
        <span>{{ statusText }}</span>
      </div>
      <template v-if="!replay">
        <button class="replay-start flex items-center" aria-haspopup="dialog" @click="openChronicle">
          <HudIcon name="journal"/>{{ chronicleTitle }}
        </button>
        <span class="gesture flex items-center"><HudIcon name="hand"/>拖动环视<span class="gesture-more"> · 滚轮缩放</span></span>
        <button class="population-link flex items-center" @click="panel='residents'" :aria-label="'查看 ' + residents.length + ' 位居民'"><HudIcon name="people"/>{{residents.length}} 位居民</button>
      </template>
      <template v-else>
        <button class="live-return" aria-haspopup="dialog" @click="openChronicle"><HudIcon name="journal"/>世界大纲</button>
        <button ref="playbackButton" class="playback-toggle" :aria-label="playing ? '暂停播放' : '继续播放'" :title="playing ? '暂停播放' : '继续播放'" @click="togglePlay">
          <HudIcon :name="playing ? 'pause' : 'play'"/>
        </button>
        <div class="timeline">
          <label for="progress"><span v-if="event">{{ event.actor_name }} · {{ actionLabel(event) }}</span><span class="mono">{{position+1}} / {{steps.length}}</span></label>
          <input id="progress" aria-label="播放进度" type="range" min="0" :max="Math.max(0,steps.length-1)" :value="position" @input="scrub">
        </div>
        <time v-if="event" class="event-time mono" :datetime="event.at">{{activeStamp}}</time>
        <button class="live-return flex items-center" @click="goLive"><HudIcon name="back"/>返回实时</button>
      </template>
    </footer>

    <BiographyReader v-if="record" :record="record" :locations="locations" @close="closeRecord"/>
    <ArchiveDrawer :panel="panel" :world="world" :replay="replay" :active-place="focalSite?.id || null" :active-resident="selectedResident"
      @close="panel=null" @panel="panel=$event" @place="pickPlace" @resident="pickResident" />
    <ChronicleReader v-if="chronicleOpen" :live="live" :today="clock?.day" @close="chronicleOpen=false" @play="playEncounter" />
    <RiverLifeReader v-if="lifeOpen" :locations="locations" :residents="residents" :cursor="live?.cursor"
      :day="clock?.day" :initial-entry="lifeEntry" @narrating="narrating=$event" @close="closeLife" @place="pickPlace" @resident="pickResident" @item="openItem" />
  </main>
</template>
