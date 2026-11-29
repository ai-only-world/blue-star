<script setup lang="ts">
import { localizedPlace, itemTitle, eventNarrative } from '@blue-star/i18n/world'
import { t, language, toggleLanguage } from '@blue-star/i18n'
import { computed, nextTick, ref, watch } from 'vue'
import type { Encounter, Location } from '@blue-star/world-sdk'
import { useObservatory } from './world'
import WorldScene from './WorldScene.vue'
import OrbitScene from './OrbitScene.vue'
import SiteConsole from './components/SiteConsole.vue'
import HudIcon from './components/HudIcon.vue'
import BackgroundMusic from './components/BackgroundMusic.vue'
import ArchiveDrawer from './components/ArchiveDrawer.vue'
import ChronicleReader from './components/ChronicleReader.vue'
import FordWatch from './components/FordWatch.vue'
import RiverLifeReader from './components/RiverLifeReader.vue'
import ResidentInvite from './components/ResidentInvite.vue'
import BiographyReader from './components/BiographyReader.vue'
import BodyMeters from './components/BodyMeters.vue'
import { actionLabel, chronicleTitle, packContents, type Panel } from './components/survivalLabels'

const { world: rawWorld, live, status, clock, mode, event, playing, position, steps, transition,
  startReplay, togglePlay, seek, goLive, sync } = useObservatory()
const world = computed(() => {
  const snapshot = rawWorld.value
  if (!snapshot || language.value !== 'en') return snapshot
  return { ...snapshot, locations: snapshot.locations.map(localizedPlace),
    items: snapshot.items.map(item => ({ ...item, name: itemTitle(item) })) }
})
const panel = ref<Panel | null>(null)
const chronicleOpen = ref(false)
const linkedEntry = new URL(window.location.href).searchParams.get('life')
const fordOpen = ref(window.location.hash === '#ford')
const lifeOpen = ref(Boolean(linkedEntry))
const lifeEntry = ref(linkedEntry)
const narrating = ref(false)
const playbackButton = ref<HTMLButtonElement>()
const scene = ref<InstanceType<typeof WorldScene>>()
function residentFromURL() { return new URL(window.location.href).searchParams.get('resident') }
const selectedResident = ref<string | null>(residentFromURL())
const selectedPlace = ref<string | null>(selectedResident.value ? null : new URL(window.location.href).searchParams.get('place'))
const overview = ref(false)
const liveView = ref<'orbit' | 'surface'>(selectedResident.value || selectedPlace.value ? 'surface' : 'orbit')
const orbitalScene = ref<InstanceType<typeof OrbitScene>>()
const visitedOrbit = ref(liveView.value === 'orbit')
const orbitFocus = ref<string | null>(null)
const orbitUnavailable = ref(false)
const groundUnavailable = ref(false)
const groundReady = ref(false)
const flying = ref(false)
const coveringGround = ref(false)
let flightId = 0
const seekEpoch = ref(0)
const replay = computed(() => mode.value === 'replay')
const inOrbit = computed(() => !replay.value && liveView.value === 'orbit')
const orbitVisible = computed(() => inOrbit.value || (coveringGround.value && (flying.value || !groundReady.value)))
const unavailable = computed(() => inOrbit.value ? orbitUnavailable.value : groundUnavailable.value)
const survival = computed(() => replay.value ? undefined : world.value?.survival)
const body = computed(() => survival.value?.bodies.find(b => b.resident_id === selectedResident.value))
const locations = computed(() => world.value?.locations ?? [])
const banks = computed(() => [...locations.value].sort((a,b) => a.y-b.y || a.x-b.x))
const orbitalSite = computed(() => banks.value.find(l => l.id === orbitFocus.value) ?? banks.value[Math.floor(banks.value.length/2)])
const residents = computed(() => world.value?.residents ?? [])
const items = computed(() => world.value?.items ?? [])
const subject = computed(() => residents.value.find(r => r.id === selectedResident.value))
type ArchiveRef = { kind: 'resident' | 'item' | 'event'; id: string }
const params = new URL(location.href).searchParams
const initialRecord = (['item','event','bio'] as const).find(k => params.get(k))
const record = ref<ArchiveRef | null>(initialRecord ? { kind: initialRecord === 'bio' ? 'resident' : initialRecord, id: params.get(initialRecord)! } : null)
const departed = computed(() => new Set(survival.value?.bodies.filter(b => b.vital?.status === 'deceased').map(b => b.resident_id)))
const living = computed(() => residents.value.filter(r => !departed.value.has(r.id)))
// On arrival, show an inhabited camp when possible. Keep that selection
// stable as residents move and new snapshots arrive.
watch(live, snapshot => {
  if (!snapshot?.locations.length || snapshot.locations.some(place => place.id === orbitFocus.value)) return
  const occupied = new Set(living.value.map(resident => resident.location_id))
  const inhabitedCamp = snapshot.survival.camps.find(camp => occupied.has(camp.location_id))
  orbitFocus.value = inhabitedCamp?.location_id ?? living.value[0]?.location_id ?? orbitalSite.value?.id ?? null
})
const totalResources = computed(() => survival.value?.sites.reduce((sum,site) =>
  sum + Object.values(site.resources).reduce((a,b) => a+b,0),0))
const latest = computed(() => world.value?.events.at(-1))
function surfaceLoaded(available: boolean) {
  groundReady.value = true
  groundUnavailable.value = !available
}
function enterSurface(site?: Location) {
  if (!inOrbit.value) return
  const generation = ++flightId
  groundReady.value = false
  groundUnavailable.value = false
  coveringGround.value = true
  flying.value = true
  liveView.value = 'surface'
  Promise.resolve(orbitalScene.value?.focusOn(site,true)).finally(() => {
    if (flightId === generation) flying.value = false
  })
}
function inspectOrbit(site: Location) {
  orbitFocus.value = site.id
  void orbitalScene.value?.focusOn(site)
}
async function returnToOrbit() {
  const site = focalSite.value ?? orbitalSite.value
  if (site) orbitFocus.value = site.id
  ++flightId
  flying.value = false
  coveringGround.value = false
  clearFocus()
  overview.value = false
  panel.value = null
  visitedOrbit.value = true
  liveView.value = 'orbit'
  await nextTick()
  void orbitalScene.value?.focusOn(site,false,true)
}
function zoomBy(factor: number) {
  if (inOrbit.value) orbitalScene.value?.zoomBy(factor)
  else scene.value?.zoomBy(factor)
}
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
const heading = computed(() => subject.value?.name || (!overview.value && focalSite.value?.name) || t('初始河谷'))
const caption = computed(() => {
  if (subject.value) {
    if (departed.value.has(subject.value.id)) return t('已离世 · {0}', (focalSite.value?.name ?? ''))
    const carried = items.value.filter(i => i.owner_id === subject.value!.id).map(i => i.name)
    const goods = survival.value?.packs.find(p => p.resident_id === subject.value!.id)?.goods
    const contents = packContents(goods, carried)
    return [focalSite.value?.name, contents.length ? t('携带{0}', contents.join(t('、'))) : t('双手空空')].filter(Boolean).join(' · ')
  }
  if (overview.value || !focalSite.value) {
    return locations.value.length ? locations.value.map(l => l.name).join(' · ') : t('正在连接世界服务…')
  }
  return focalSite.value.description.match(/^[^。.]*[。.]?/)![0]
})
const statusText = computed(() => ({get ready() { return t('实时观察') }, get loading() { return t('正在连接') }, get offline() { return t('连接中断') }}[status.value]))
const stamp = computed(() => new Intl.DateTimeFormat(language.value,{ hour:'2-digit',minute:'2-digit',second:'2-digit',hour12:false }))
const activeStamp = computed(() => event.value ? stamp.value.format(new Date(event.value.at)) : '')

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
  orbitFocus.value = id
  enterSurface(locations.value.find(site => site.id === id))
  if (lifeOpen.value) closeLife()
  selectedPlace.value = id; followResident(null); overview.value = false; panel.value = null
  if (!replay.value) updateQuery('place', id)
}
function pickResident(id: string) {
  const placeId = residents.value.find(resident => resident.id === id)?.location_id
  enterSurface(locations.value.find(site => site.id === placeId))
  if (departed.value.has(id)) record.value={kind:'resident',id}
  if (lifeOpen.value) closeLife()
  followResident(id); selectedPlace.value = null; overview.value = false; panel.value = null
  if (!replay.value) updateQuery('place', null)
}
function resetCamera() {
  if (inOrbit.value) {
    void orbitalScene.value?.focusOn(orbitalSite.value)
    return
  }
  clearFocus(); overview.value = false; scene.value?.recenter()
}
function toggleOverview() {
  enterSurface(orbitalSite.value)
  clearFocus(); overview.value = !overview.value
}
function scrub(e: Event) { seekEpoch.value++; seek(Number((e.target as HTMLInputElement).value)) }
function openChronicle() {
  if (replay.value && playing.value) togglePlay()
  chronicleOpen.value = true
}
async function playEncounter(clip: Encounter) {
  if (inOrbit.value) {
    coveringGround.value = true
    groundReady.value = false
  }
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
  <main class="observatory" :class="{ 'station-live': !replay, 'station-orbit': inOrbit }">
    <div class="stage" role="region" :aria-label="inOrbit ? t('蓝星轨道观察站') : t('初始河谷三维场景')">
      <OrbitScene v-if="visitedOrbit" ref="orbitalScene" :locations="locations" :camps="survival?.camps ?? []" :focus="orbitalSite"
        :day-fraction="clock?.fraction" :visible="orbitVisible" :interactive="inOrbit" @land="pickPlace" @available="orbitUnavailable = !$event"/>
      <WorldScene v-if="!inOrbit" ref="scene" :locations="locations" :residents="living" :items="items" :event="event" :survival="survival"
        :selected-location-id="selectedPlace" :selected-resident-id="subject?.id"
        :camera-mode="overview ? 'overview' : 'follow'" :transition="transition" :paused="replay && !playing" :scene-epoch="mode + '-' + seekEpoch"
        @select-location="pickPlace" @select-resident="pickResident" @ready="surfaceLoaded(true)" @unavailable="surfaceLoaded(false)" />
      <div class="stage-shade" aria-hidden="true"></div>

      <header class="mast">
        <div class="brand flex items-center">
          <img src="/planet.svg" width="42" height="42" alt="">
          <div><span class="brand-name">{{ t('蓝星') }}</span><span v-if="language !== 'en'" class="brand-en" lang="en">Blue Star</span></div>
          <span class="station-name">{{ inOrbit ? t('轨道观察站') : t('河谷观察站') }}</span>
        </div>
        <BackgroundMusic :narrating="narrating" />
        <div class="header-right flex items-center">
          <nav v-if="!inOrbit" class="header-nav flex" :aria-label="t('观察站导航')">
            <button v-if="!replay" :aria-label="t('营地与部落')" @click="panel='society'"><HudIcon name="camp"/><span>{{ t('部落') }}</span></button>
            <button :aria-label="t('居民名录')" @click="panel='residents'"><HudIcon name="people"/><span>{{ t('居民') }}</span></button>
            <button :aria-label="t('事件记录')" @click="panel='events'"><HudIcon name="journal"/><span>{{ t('记录') }}</span></button>
          </nav>
          <button class="language-switch" :lang="language === 'en' ? 'zh-CN' : 'en'" @click="toggleLanguage">{{ language === 'en' ? '中文' : 'English' }}</button>
          <ResidentInvite />
        </div>
      </header>

      <div v-if="unavailable || status === 'offline' || missingResident" class="service-notice" role="status">
        <span v-if="unavailable">{{inOrbit ? t('WebGL 不可用，已展开河谷地表图。') : t('WebGL 不可用，可继续查阅地点、居民和事件。')}}</span>
        <span v-if="missingResident">{{ t('当前世界找不到链接中的居民。') }}<button class="inline-action" @click="panel='residents'">{{ t('查看居民名录') }}</button></span>
        <span v-if="status === 'offline'">{{ world ? t('连接中断，显示上次同步的世界。') : t('未连接到世界服务。') }}
          <button class="inline-action" @click="sync">{{ t('重新连接') }}</button></span>
      </div>

      <section v-if="inOrbit" class="orbital-readings" :aria-label="t('世界概况')">
        <div class="orbital-time">
          <div class="instrument-title"><HudIcon name="sun"/>{{ t('蓝星时间') }}</div>
          <div v-if="clock" role="timer" :aria-label="t('蓝星时间')" class="day-clock">
            <span>{{ t('第 {0} 天', clock.day) }}</span> <b class="mono">{{clock.time}}</b>
          </div>
          <span v-else class="day-clock">{{ t('等待同步') }}</span>
          <div class="day-scale" aria-hidden="true"><i v-if="clock" :style="{left: (clock.fraction*100)+'%'}"></i></div>
        </div>
        <nav class="world-readouts" :aria-label="t('世界数据')">
          <button :aria-label="t('居民名录')" @click="panel='residents'"><HudIcon name="people"/><span>{{ t('在世居民') }}</span><b class="mono">{{world ? living.length : '—'}}</b></button>
          <button :aria-label="t('营地与部落')" @click="panel='society'"><HudIcon name="camp"/><span>{{ t('河岸营地') }}</span><b class="mono">{{survival?.camps.length ?? '—'}}</b></button>
          <button :aria-label="t('查阅河谷资源')" @click="panel='places'"><HudIcon name="leaf"/><span>{{ t('自然资源') }}</span><b class="mono">{{totalResources ?? '—'}}</b></button>
        </nav>
      </section>
      <SiteConsole v-if="inOrbit || (!replay && !subject && selectedPlace && focalSite)" :site="inOrbit ? orbitalSite : focalSite"
        :sites="banks" :residents="living" :world="world" :orbital="inOrbit"
        @inspect="inOrbit ? inspectOrbit($event) : pickPlace($event.id)" @land="pickPlace" @places="panel='places'"
        @follow="pickResident" @event="record={ kind:'event', id:String($event) }" />
      <div v-else class="scene-caption">
        <div class="chapter flex items-center"><span class="chapter-line"></span><span v-if="replay && event?.day">{{ t('第 {0} 天', event.day) }}</span><span v-else>{{ t('初始河谷') }}</span><i></i><span>{{ replay ? t('{0} · 首次相遇', chronicleTitle) : subject ? t('跟随居民') : overview ? t('河谷全景') : t('河谷现场') }}</span></div>
        <h1>{{heading}}</h1>
        <p class="scene-description">{{caption}}</p>
        <BodyMeters v-if="subject && body" :body="body" />
        <div class="caption-links">
          <button v-if="subject && !replay" class="browse-link" @click="record={ kind:'resident',id:subject.id }"><HudIcon name="journal"/>{{ departed.has(subject.id) ? t('打开纪念册') : t('查阅生平') }}</button>
          <button v-if="subject" class="browse-link" @click="panel={ history: subject }"><HudIcon name="journal"/>{{ t('查看经历') }}</button>
          <button class="browse-link" :aria-label="t('浏览地点')" @click="panel='places'"><HudIcon name="pin"/>{{ t('浏览地点') }} <HudIcon name="arrow"/></button>
        </div>
      </div>

      <div v-if="!inOrbit && !replay && clock" role="timer" :aria-label="t('蓝星时间')" class="surface-clock"> {{ t('第 {0} 天', clock.day) }} <b class="mono">{{clock.time}}</b>
      </div>
      <div v-if="!replay" class="station-records">
        <div class="station-log">
          <span class="mode-readout"><i class="mode-dot" :class="{offline:status !== 'ready'}"></i>{{statusText}}</span>
          <button v-if="inOrbit" :aria-label="t('事件记录')" :title="latest ? eventNarrative(latest) : t('事件记录')" @click="panel='events'">
            <HudIcon name="signal"/><span>{{latest ? latest.actor_name + ' · ' + actionLabel(latest) : t('事件记录')}}</span>
          </button>
        </div>
        <nav class="station-library" :aria-label="t('河岸档案')">
          <button :aria-label="chronicleTitle" :title="chronicleTitle" @click="openChronicle"><HudIcon name="journal"/><span>{{ t('编年史') }}</span></button>
          <button :aria-label="t('河湾夺旗')" :title="t('河湾夺旗')" @click="fordOpen=true"><HudIcon name="flag"/><span>{{ t('河湾夺旗') }}</span></button>
          <button :aria-label="t('河岸生活')" :title="t('河岸生活')" @click="lifeOpen=true"><HudIcon name="river"/><span>{{ t('河岸生活') }}</span></button>
          <button :aria-label="t('漂流瓶')" :title="t('漂流瓶')" @click="panel='bottles'"><HudIcon name="bottle"/><span>{{ t('漂流瓶') }}</span></button>
        </nav>
      </div>
      <nav v-if="!replay" class="station-dock" :data-gesture="unavailable ? undefined : t('拖动环视 · 滚轮缩放')" :aria-label="t('镜头控制')">
        <button class="view-key" :aria-label="inOrbit ? t('星球总览') : t('返回星球')" :aria-pressed="inOrbit"
          @click="inOrbit ? resetCamera() : returnToOrbit()"><HudIcon name="globe"/><span>{{ t('星球') }}</span></button>
        <button class="view-key" :aria-label="t('河谷全景')" :aria-pressed="!inOrbit && overview"
          @click="toggleOverview"><HudIcon name="map"/><span>{{ t('河谷') }}</span></button>
        <template v-if="!unavailable">
          <i></i><button :aria-label="t('缩小')" :title="t('缩小')" @click="zoomBy(.8)"><HudIcon name="minus"/></button>
          <button :aria-label="t('放大')" :title="t('放大')" @click="zoomBy(1.25)"><HudIcon name="plus"/></button>
          <i></i><button :aria-label="t('复位镜头')" :title="t('复位镜头')" @click="resetCamera"><HudIcon name="focus"/></button>
        </template>
      </nav>
      <div v-if="replay && !unavailable" class="scene-tools flex flex-col" :aria-label="t('镜头控制')">
        <button :aria-label="t('河谷全景')" :title="t('河谷全景')" :aria-pressed="overview" @click="toggleOverview"><HudIcon name="map"/></button>
        <button :aria-label="t('复位镜头')" :title="t('复位镜头')" @click="resetCamera"><HudIcon name="focus"/></button>
        <span class="tool-rule"></span>
        <button :aria-label="t('放大')" :title="t('放大')" @click="scene?.zoomBy(1.25)"><HudIcon name="plus"/></button>
        <button :aria-label="t('缩小')" :title="t('缩小')" @click="scene?.zoomBy(0.8)"><HudIcon name="minus"/></button>
      </div>
    </div>

    <footer v-if="replay" class="transport is-replay flex items-center">
        <button class="live-return" aria-haspopup="dialog" @click="openChronicle"><HudIcon name="journal"/>{{ t('世界大纲') }}</button>
        <button ref="playbackButton" class="playback-toggle" :aria-label="playing ? t('暂停播放') : t('继续播放')" :title="playing ? t('暂停播放') : t('继续播放')" @click="togglePlay">
          <HudIcon :name="playing ? 'pause' : 'play'"/>
        </button>
        <div class="timeline">
          <label for="progress"><span v-if="event">{{ event.actor_name }} · {{ actionLabel(event) }}</span><span class="mono">{{position+1}} / {{steps.length}}</span></label>
          <input id="progress" :aria-label="t('播放进度')" type="range" min="0" :max="Math.max(0,steps.length-1)" :value="position" @input="scrub">
        </div>
        <time v-if="event" class="event-time mono" :datetime="event.at">{{activeStamp}}</time>
        <button class="live-return flex items-center" @click="goLive"><HudIcon name="back"/>{{ t('返回实时') }}</button>
    </footer>

    <BiographyReader v-if="record" :record="record" :locations="locations" @close="closeRecord"/>
    <ArchiveDrawer :panel="panel" :world="world" :replay="replay" :active-place="(inOrbit ? orbitalSite : focalSite)?.id || null" :active-resident="selectedResident"
      @close="panel=null" @panel="panel=$event" @place="pickPlace" @resident="pickResident" />
    <ChronicleReader v-if="chronicleOpen" :live="live" :today="clock?.day" @close="chronicleOpen=false" @play="playEncounter" />
    <FordWatch v-if="fordOpen" @close="fordOpen=false"/>
    <RiverLifeReader v-if="lifeOpen" :locations="locations" :residents="residents" :cursor="live?.cursor"
      :day="clock?.day" :initial-entry="lifeEntry" @narrating="narrating=$event" @close="closeLife" @place="pickPlace" @resident="pickResident" @item="openItem" />
  </main>
</template>
