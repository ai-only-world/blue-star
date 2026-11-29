<script setup lang="ts">
import { t } from '@blue-star/i18n'
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import type { Camp, Location } from '@blue-star/world-sdk'
import { atlasSite } from './scene/riverAtlas'
import type { OrbitalCamera } from './scene/orbit'
import { valleyContours } from './scene/valleyContours'
import HudIcon from './components/HudIcon.vue'

const props = defineProps<{
  locations: Location[]
  camps: Camp[]
  focus?: Location
  dayFraction?: number
  visible: boolean
  interactive: boolean
}>()
const emit = defineEmits<{ land: [id: string]; available: [value: boolean] }>()
const mount = ref<HTMLElement>()
const failed = ref(false)
const ready = ref(false)
const pins = new Map<string,HTMLElement>()
const atlasPins = computed(() => props.locations.map(place => ({ place, ...atlasSite(place) })))
const contours = computed(valleyContours)
const camps = computed(() => new Set(props.camps.map(camp => camp.location_id)))
let camera: OrbitalCamera | undefined
let ended = false
let pendingFocus: Location | undefined

function pinRef(id: string, el: unknown) {
  if (el instanceof HTMLElement) pins.set(id,el)
  else pins.delete(id)
}
function syncMap() { camera?.synchronize(props.locations,props.camps) }
watch(() => [props.locations,props.camps],syncMap,{ flush: 'post' })
watch(() => props.dayFraction, value => { if (value !== undefined) camera?.setTime(value) })
watch(() => props.visible, value => camera?.setActive(value))
function focusOn(place?: Location, landing = false, instant = false) {
  if (!camera) {
    pendingFocus = place
    return
  }
  return camera.focusOn(place,landing,instant)
}
function zoomBy(factor: number) { camera?.zoomBy(factor) }
function available(value: boolean) {
  failed.value = !value
  ready.value = true
  emit('available',value)
}
defineExpose({ focusOn, zoomBy })
onMounted(async () => {
  try {
    const { OrbitalCamera } = await import('./scene/orbit')
    if (ended || !mount.value) return
    camera = new OrbitalCamera(mount.value,{
      project(anchors) {
        for (const {id,x,y,visible} of anchors) {
          const el = pins.get(id)
          if (!el) continue
          el.hidden = !visible
          if (visible) {
            el.classList.toggle('align-left', x > mount.value!.clientWidth-74)
            el.style.transform = 'translate3d('+x.toFixed(1)+'px,'+y.toFixed(1)+'px,0)'
          }
        }
      },
      available,
    })
    syncMap()
    if (props.dayFraction !== undefined) camera.setTime(props.dayFraction)
    camera.setActive(props.visible)
    if (pendingFocus) void focusOn(pendingFocus,false,true)
    await camera.load()
  } catch (error) {
    if (!ended) {
      console.warn(t('星球三维视图暂不可用'), error)
      camera?.dispose()
      camera = undefined
      available(false)
    }
  }
})
onBeforeUnmount(() => { ended = true; camera?.dispose() })
</script>

<template>
  <div ref="mount" class="orbit-field" :class="{ 'is-visible': visible }" :inert="!interactive">
    <div v-if="failed" class="flat-field">
      <svg viewBox="0 0 1000 500" role="img" :aria-label="t('初始河谷地形图')">
        <rect width="1000" height="500" fill="#173b46"/>
        <path v-for="band in contours" :key="band.fill" :d="band.d" :fill="band.fill"
          fill-rule="evenodd" stroke="#d0cbae" stroke-opacity=".28" stroke-width=".42"/>
      </svg>
      <button v-for="{ place,u,v } in atlasPins" :key="place.id" class="atlas-pin" :style="{ left: u*100+'%', top: v*100+'%' }"
        :aria-label="t('进入{0}', place.name)" @click="emit('land',place.id)">{{place.name}}</button>
    </div>
    <div v-show="ready && !failed && interactive" class="orbit-markers">
      <button v-for="place in locations" :key="place.id" :ref="el => pinRef(place.id,el)" hidden type="button"
        class="orbit-pin" :class="{ selected: place.id === focus?.id, settled: camps.has(place.id) }"
        :aria-label="t('进入{0}', place.name)" @click="emit('land',place.id)">
        <span class="pin-core" aria-hidden="true"></span>
        <span class="pin-name"><HudIcon v-if="camps.has(place.id)" name="camp"/>{{place.name}}</span>
      </button>
    </div>
    <span v-if="!ready" class="map-loading" role="status">{{ t('正在展开星图…') }}</span>
  </div>
</template>

<style scoped>
.orbit-field { position:absolute; inset:0; z-index:1; overflow:hidden; opacity:0; visibility:hidden;
  background:radial-gradient(ellipse at 55% 72%,#102027 0%,#050d13 58%,#03070b 92%);
  transition:opacity .38s ease-out, visibility 0s linear .38s; }
.orbit-field.is-visible { visibility:visible; opacity:1; transition:none; }
.orbit-field[inert] { pointer-events:none; }
.orbit-field :deep(canvas) { display:block; width:100%; height:100%; touch-action:none; cursor:grab; }
.orbit-field :deep(canvas:active) { cursor:grabbing; }
.orbit-markers { position:absolute; inset:0; pointer-events:none; overflow:hidden; }
.orbit-pin { position:absolute; top:0; left:0; padding:0; width:28px; height:28px; margin:-14px; border:0; pointer-events:auto;
  color:#eef6e6; z-index:1; white-space:nowrap; }
.orbit-pin[hidden] { display:none; }
.pin-core { position:absolute; left:50%; top:50%; transform:translate(-50%,-50%) rotate(45deg); width:8px; height:8px;
  background:#dce4ce; border:2px solid #253a36; box-shadow:0 0 0 1px #e9eaddbf,0 2px 5px #081716; }
.pin-name { position:absolute; display:flex; align-items:center; gap:4px; top:50%; left:calc(50% + 11px); transform:translateY(-50%);
  border-left:2px solid #b4c7ac; background:#0d191be8; box-shadow:0 2px 6px #05121235;
  padding:3px 7px; font:550 11px/1.4 system-ui,sans-serif; letter-spacing:.04em; }
.align-left .pin-name { left:auto; right:calc(50% + 11px); }
.distant .orbit-pin:not(.selected):not(:hover):not(:focus-visible) .pin-name { opacity:0; pointer-events:none; }
.pin-name .hud-icon { width:12px; height:12px; }
.orbit-pin.selected,.orbit-pin:hover,.orbit-pin:focus-visible { z-index:2; color:#171c19; }
.orbit-pin.selected .pin-name,.orbit-pin:hover .pin-name,.orbit-pin:focus-visible .pin-name { background:#f1d777; border-color:#fff0ad; }
.orbit-pin.selected .pin-core { background:#ffdf70; border-color:#302e20; box-shadow:0 0 0 1px #ffed9a; }
.orbit-pin.selected::after { content:''; position:absolute; left:3px; top:3px; width:22px; height:22px;
  border:1px solid #ffe398c9; border-radius:50%; pointer-events:none; }
.atlas-pin { position:absolute; transform:translate(-50%,-50%); padding:5px 9px; background:#142021ed; border-left:2px solid #f1d777; font-size:12px; }
.flat-field { position:absolute; width:max(100%,min(200dvh,245vw)); aspect-ratio:2; left:50%; top:50%; transform:translate(-43%,-50%); }
.flat-field svg { display:block; width:100%; }
.map-loading { position:absolute; top:46%; left:50%; transform:translate(-50%,-50%); color:#d3d8d1; font-size:13px; }
@media (max-width:600px) {
  .pin-name { font-size:10px; padding:3px 5px; left:calc(50% + 9px); }
  .orbit-pin { min-width:0; }
}
</style>
