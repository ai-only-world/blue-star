<script setup lang="ts">
import { computed } from 'vue'
import terrain from './assets/map-river.webp'

import type { Location, Resident } from './world'

const props = defineProps<{
  locations: Location[]
  residents: Resident[]
  selectedLocationId?: string | null
  selectedResidentId?: string | null
}>()

const emit = defineEmits<{
  'select-location': [id: string]
  'select-resident': [id: string]
}>()

const groups = computed(() => {
  const sites = new Map<string, Resident[]>()
  for (const resident of props.residents) {
    const group = sites.get(resident.location_id) ?? []
    group.push(resident)
    sites.set(resident.location_id, group)
  }
  return sites
})

const sites = computed(() =>
  props.locations.map((place) => {
    const occupants = groups.value.get(place.id) ?? []
    const observingResident = occupants.some(resident => resident.id === props.selectedResidentId)
    return { ...place, occupants, selected: observingResident || place.id === props.selectedLocationId }
  })
)

function inspectOccupants(site: Location, occupants: Resident[]) {
  if (occupants.length === 1) {
    emit('select-resident', occupants[0]!.id)
  } else {
    emit('select-location', site.id)
  }
}
</script>

<template>
  <div class="river-atlas" role="group" aria-label="蓝星河流域地图，选择河段或居民查看详情">
    <img class="terrain" :src="terrain" width="1600" height="960" alt="" draggable="false">
    <div class="graticule" aria-hidden="true" />
    <svg class="compass" aria-hidden="true" viewBox="0 0 54 79">
      <text x="27" y="13" text-anchor="middle">N</text>
      <circle cx="27" cy="46" r="17.5" fill="none" stroke-width=".7" />
      <path d="M2 46h50M27 18v57" fill="none" stroke-width=".7" />
      <path d="m27 20 6 26-6 22-6-22Z" fill="#ece4c7" stroke-width="1.1" />
      <path d="m27 20-6 26 6-3Zm0 23 6 3-6 22Z" stroke="none" />
      <circle cx="27" cy="45" r="2" stroke="none" />
    </svg>
    <div
      v-for="site in sites" :key="site.id"
      class="site" :class="{'site--selected': site.selected, 'site--left': site.x > 65}"
      :style="{ left: site.x + '%', top: site.y + '%' }"
    >
      <button
        type="button" class="place-button"
        :aria-label="'查看' + site.name" :aria-pressed="site.selected"
        @click="emit('select-location', site.id)"
      >
        <span class="site-anchor" aria-hidden="true"><i /></span>
        <span class="place-label">{{ site.name }}</span>
      </button>
      <button
        v-if="site.occupants.length"
        type="button" class="population"
        :aria-label="site.occupants.length === 1 ? '查看居民' + site.occupants[0]!.name : '查看' + site.name + '的' + site.occupants.length + '位居民'"
        @click="inspectOccupants(site, site.occupants)"
      >
        <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
          <circle cx="8" cy="5" r="2.6"/><path d="M3 13c.3-2.5 2.2-4 5-4s4.7 1.5 5 4"/>
        </svg>
        {{ site.occupants.length }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.river-atlas {
  width: 100%;
  aspect-ratio: 5 / 3;
  background: #d8d2b4;
  position: relative;
  isolation: isolate;
  overflow: hidden;
  color: #304638;
}
.terrain, .graticule { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; }
.terrain { object-fit: fill; user-select: none; }
.graticule {
  opacity: .24;
  background-image: linear-gradient(90deg, #85857166 1px, transparent 1px), linear-gradient(#85857166 1px, transparent 1px);
  background-size: 20% 25%;
  box-shadow: inset 0 0 45px #655e3629;
}
.compass {
  position: absolute; top: 4%; right: 4%; width: clamp(26px, 5.3%, 46px);
  fill: #344e40; stroke: #344e40; pointer-events: none;
  filter: drop-shadow(0 1px 1px #f4edcf);
}
.compass text { stroke: none; fill: #344e40; font: 15px Georgia, serif; }
.site { position: absolute; z-index: 1; }
.site--selected, .site:focus-within { z-index: 2; }
.place-button {
  position: absolute; left: -13px; top: -22px; height: 44px;
  display: inline-flex; align-items: center; gap: 4px;
  padding: 0 4px; border: 0; border-radius: 3px; background: transparent;
  color: #2e4336; cursor: pointer; white-space: nowrap; font: inherit;
}
.site--left .place-button { left: auto; right: -13px; flex-direction: row-reverse; }
.site-anchor {
  display: grid; place-items: center; flex: none; width: 18px; height: 18px;
  box-sizing: border-box; border: 1.5px solid #405749; border-radius: 50%;
  background: #f4eed8ed; box-shadow: 0 1px 2px #3c462e33; transition: transform .15s ease;
}
.site-anchor i { width: 6px; height: 6px; background: #3c5244; border-radius: 50%; }
.place-label {
  padding: 2px 5px 3px; color: #263c32; font: 600 clamp(12px, 1.4vw, 17px)/1.3 Georgia, 'Songti SC', 'Noto Serif CJK SC', 'SimSun', serif;
  letter-spacing: .06em; background: #eee6cbdc; border-radius: 2px; text-shadow: 0 1px #fff4;
}
.site--selected .site-anchor { border-color: #854023; box-shadow: 0 0 0 4px #fcf4de88; }
.site--selected .site-anchor i { background: #9b4721; }
.site--selected .place-label { background: #fff6de; color: #713517; }
.place-button:hover .site-anchor { transform: scale(1.1); }
.place-button:focus-visible, .population:focus-visible { outline: 2px solid #213e39; outline-offset: 2px; }
.population {
  position: absolute; left: 11px; top: 12px;
  border: 0; border-radius: 3px; padding: 2px 5px;
  display: flex; align-items: center; gap: 3px; background: #264b40; color: #fff5da;
  font: 600 11px/1.15 ui-monospace, monospace; cursor: pointer;
}
.population::after { content: ''; position: absolute; inset: 0 -5px -9px; }
.population svg { width: 12px; height: 12px; }
.site--left .population { left: auto; right: 11px; }
@media (max-width: 600px) {
  .river-atlas { aspect-ratio: 1.37; }
  .place-button { gap: 1px; }
  .place-label { padding-inline: 3px; }
  .site-anchor { width: 16px; height: 16px; }
}
@media (prefers-reduced-motion: reduce) { .site-anchor { transition: none; } }
</style>
