<script setup lang="ts">
import { eventNarrative } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { computed } from 'vue'
import type { Location, Resident, Snapshot, WorldEvent } from '@blue-star/world-sdk'
import HudIcon from './HudIcon.vue'
import { actionLabel, goodLabels, packContents, stockEntries } from './survivalLabels'

const props = defineProps<{
  site?: Location
  sites: Location[]
  world: Snapshot | null
  residents: Resident[]
  orbital: boolean
}>()
const emit = defineEmits<{ inspect: [site: Location]; land: [id: string]; places: []; follow: [id: string]; event: [id: number] }>()
const index = computed(() => props.sites.findIndex(place => place.id === props.site?.id))
const ecology = computed(() => props.world?.survival?.sites.find(s => s.location_id === props.site?.id))
const camp = computed(() => props.world?.survival?.camps.find(s => s.location_id === props.site?.id))
const nearby = computed(() => props.residents.filter(r => r.location_id === props.site?.id))
const recent = computed(() => {
  const events = props.world?.events ?? []
  for (let i = events.length-1; i >= 0; i--) if (events[i].location_id === props.site?.id) return events[i]
})
const goods = computed(() => stockEntries(ecology.value?.resources))
const census = computed(() => goods.value.reduce((sum,[,amount]) => sum+amount,0))
function adjacent(delta: number) {
  const count = props.sites.length
  if (count) emit('inspect',props.sites[(index.value+delta+count)%count])
}
function eventText(e: WorldEvent) { return e.actor_name+' · '+actionLabel(e) }
</script>

<template>
  <aside class="site-console" :aria-label="t('河段观察')">
    <div class="site-route">
      <span><HudIcon name="river"/>{{ t('初始河谷') }}</span>
      <div v-if="sites.length > 1" class="site-stepper">
        <button :aria-label="t('上一个河段')" @click="adjacent(-1)"><HudIcon name="chevron"/></button>
        <span class="mono">{{String(index+1).padStart(2,'0')}} / {{String(sites.length).padStart(2,'0')}}</span>
        <button :aria-label="t('下一个河段')" @click="adjacent(1)"><HudIcon name="chevron"/></button>
      </div>
    </div>
    <h1>{{site?.name || t('河段观察')}}</h1>
    <p v-if="site" class="site-summary">{{site.description.match(/^[^。.]*[。.]?/)?.[0]}}</p>
    <div v-if="site" class="site-readouts">
      <div><HudIcon name="people"/><b class="mono">{{nearby.length}}</b><span>{{ t('当地居民') }}</span></div>
      <div v-if="ecology" :title="goods.map(([id,n]) => (goodLabels[id] || id)+' ×'+n).join(t('、'))">
        <HudIcon name="leaf"/><b class="mono">{{census}}</b><span>{{ t('自然资源') }}</span>
      </div>
      <div v-if="ecology"><HudIcon name="water"/><b>{{ecology.water ? t('有') : t('无')}}</b><span>{{ t('饮水点') }}</span></div>
    </div>
    <div v-if="!orbital && nearby.length" class="site-nearby" :aria-label="t('当地居民')">
      <button v-for="r in nearby" :key="r.id" :aria-label="t('跟随{0}', r.name)" @click="emit('follow',r.id)">{{r.name}} <HudIcon name="arrow"/></button>
    </div>
    <p v-if="camp" class="site-detail"><HudIcon name="camp"/>
      {{camp.complete ? t('营地储藏 · {0}', (packContents(camp.stock,[]).join(t('、')) || t('空'))) : t('营地营建中 · {0} / {1}', camp.progress, camp.required)}}
    </p>
    <div v-if="site" class="site-latest">
      <span>{{ t('近期行动') }}</span>
      <button v-if="recent" :title="eventNarrative(recent)" @click="emit('event',recent.id)">{{eventText(recent)}} <HudIcon name="arrow"/></button>
      <small v-else>{{ t('暂无记录') }}</small>
    </div>
    <div class="site-actions">
      <button v-if="orbital && site" class="descend-button" @click="emit('land',site.id)"><HudIcon name="land"/>{{ t('进入河岸') }} <HudIcon name="arrow"/></button>
      <button :aria-label="t('浏览地点')" @click="emit('places')"><HudIcon name="map"/>{{ t('浏览地点') }}</button>
    </div>
  </aside>
</template>

<style scoped>
.site-console { position:absolute; z-index:4; right:var(--edge); bottom:var(--bottom); width:clamp(270px,23vw,348px);
  color:#f1f3e9; background:linear-gradient(128deg,#122026f5,#0a1317f7 72%);
  border:1px solid #61737776; border-top:2px solid #adb9a6; border-radius:4px;
  box-shadow:0 6px 28px #02080854; padding:12px 15px 15px; }
.site-route,.site-route > span,.site-stepper,.site-latest,.site-actions,.site-actions button,.site-detail,.site-nearby button { display:flex; align-items:center; }
.site-route { justify-content:space-between; gap:8px; color:#bfcac6; font-size:11px; letter-spacing:.08em; }
.site-route > span { gap:7px; }
.site-route .hud-icon { width:15px; height:15px; }
.site-stepper { gap:2px; font-size:10px; letter-spacing:.04em; }
.site-stepper button { display:grid; place-items:center; width:25px; height:25px; color:#e3e5d5; }
.site-stepper button:first-child { transform:rotate(180deg); }
.site-stepper .hud-icon { width:13px; height:13px; }
.site-console h1 { margin:5px 0 3px; font:600 clamp(25px,2.35vw,36px)/1.25 var(--serif); letter-spacing:.07em; overflow-wrap:anywhere; }
.site-summary,.site-detail { margin:0; font-size:12px; line-height:1.65; color:#c0c9c6; }
.site-readouts { display:flex; gap:0; margin:13px 0 9px; }
.site-readouts > div { flex:1; display:grid; grid-template-columns:16px auto; column-gap:5px; align-items:center; padding:0 10px; border-left:1px solid #60727361; }
.site-readouts > div:first-child { padding-left:0; border:0; }
.site-readouts .hud-icon { width:15px; height:15px; color:#c4d7bf; }
.site-readouts b { font-size:15px; line-height:1.2; font-weight:600; }
.site-readouts span { grid-column:1/-1; margin-top:3px; color:#aebdb7; font-size:10px; letter-spacing:.08em; }
.site-detail { gap:6px; overflow-wrap:anywhere; margin:3px 0; color:#e7cf91; }
.site-detail .hud-icon { width:14px; height:14px; }
.site-nearby { display:flex; gap:12px; overflow:auto; scrollbar-width:thin; }
.site-nearby button { gap:3px; min-height:28px; white-space:nowrap; color:var(--amber); font-size:12px; }
.site-nearby .hud-icon,.site-latest .hud-icon { width:12px; height:12px; }
.site-latest { border-top:1px solid #73807b4d; min-height:32px; gap:10px; font-size:11px; }
.site-latest > span,.site-latest small { color:#a5b2af; font-size:inherit; flex:none; }
.site-latest button { display:flex; align-items:center; gap:5px; margin-left:auto; color:#edf0e4; text-align:right; min-width:0; overflow-wrap:anywhere; }
.site-latest small { margin-left:auto; }
.site-actions { margin-top:4px; gap:6px; }
.site-actions button { min-height:36px; padding:0 11px; justify-content:center; gap:6px; color:#e6e8dc; border:1px solid #56645f; border-radius:2px; font-size:12px; font-weight:600; }
.site-actions .descend-button { flex:1; background:#f2d46f; border-color:#f2d46f; color:#1b221b; }
.site-actions .descend-button .hud-icon:last-child { margin-left:auto; }
.site-actions .hud-icon { width:15px; height:15px; }
@media (hover:hover) {
  .site-stepper button:hover,.site-latest button:hover { color:#f2d46f; }
  .site-actions button:hover { border-color:#f2d46f; }
  .site-actions .descend-button:hover { background:#ffe79a; }
}
@media (max-width:850px) and (min-width:701px) { .site-console { width:242px; padding:9px 11px 11px; } }
@media (max-width:700px) {
  .site-console { width:min(302px,calc(100% - var(--edge)*2)); bottom:75px; padding:8px 11px 10px; }
  .site-console h1 { font-size:24px; margin:0 0 3px; }
  .site-route { font-size:10px; }
  .site-readouts { margin:7px 0; }
  .site-readouts > div { display:flex; gap:4px; padding:0 8px; }
  .site-readouts span { font-size:10px; margin:0; }
  .site-readouts b { font-size:12px; }
  .site-readouts .hud-icon { width:12px; height:12px; }
  .site-latest { min-height:26px; }
}
@media (max-height:540px) {
  .site-console { width:235px; bottom:var(--bottom); padding:6px 10px 10px; }
  .site-console h1 { font-size:20px; }
  .site-summary { display:none; }
  .site-readouts { margin:5px 0; }
}
@media (pointer:coarse) { .site-actions button { min-height:40px; } .site-stepper button { min-width:32px; min-height:32px; } }
</style>
