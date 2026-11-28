<script setup lang="ts">
const glyphs = {
  river: ['M3 7c3-3 5 3 9 0s6 3 9 0M3 12c3-3 5 3 9 0s6 3 9 0M3 17c3-3 5 3 9 0s6 3 9 0'],
  story: ['M3 4h13v10H8l-5 4V4Z', 'M10 17h6l5 4V10h-2'],
  branch: ['M6 3v4c0 5 12 4 12 10v4M6 7v14', 'm3 17 3 4 3-4m6 0 3 4 3-4'],
  radio: ['M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6Z','M6.5 6.5a8 8 0 0 0 0 11m11-11a8 8 0 0 1 0 11M3.5 3.5a12 12 0 0 0 0 17m17-17a12 12 0 0 1 0 17'],
  people: ['M16 20v-2a4 4 0 0 0-4-4H8a4 4 0 0 0-4 4v2', 'M13 7a3 3 0 1 1-6 0 3 3 0 1 1 6 0', 'M16 4.2a3 3 0 0 1 0 5.7M20 20v-2a4 4 0 0 0-3-3.9'],
  camp: ['m3 19 8-14 9 14H3Zm6 0 3-5 3 5M9 4l3 3 3-4'],
  history: ['M3 11a9 9 0 1 1 2.4 7M3 5v6h6', 'M12 7v5l3 2'],
  journal: ['M5 4h14v16H6a2 2 0 0 1-2-2V6a2 2 0 0 1 1-2Z','M8 4v16M11 8h5M11 12h4'],
  arrow: ['M4 12h15m-6-6 6 6-6 6'],
  copy: ['M8 8h12v13H8z', 'M16 8V3H3v13h5'],
  down: ['m6 9 6 6 6-6'],
  close: ['m6 6 12 12M18 6 6 18'],
  focus: ['M8 3H3v5m13-5h5v5M3 16v5h5m13-5v5h-5','M14.5 12a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0'],
  map: ['m3 5 6-2 6 2 6-2v16l-6 2-6-2-6 2V5Zm6-2v16m6-14v16'],
  plus: ['M5 12h14M12 5v14'], minus: ['M5 12h14'],
  music: ['M9 17V6l11-3v12M9 9l11-3', 'M9 17c0 3-6 4-6 1s6-4 6-1Zm11-3c0 3-6 4-6 1s6-4 6-1Z'],
  next: ['m5 5 10 7-10 7V5Zm13 0v14'],
  play: ['m8 5 10.5 7L8 19V5Z'], pause: ['M8 5v14M16 5v14'],
  back: ['m11 5-7 7 7 7M4 12h10a5 5 0 0 0 5-5'],
  pin: ['M19 10c0 5-7 11-7 11S5 15 5 10a7 7 0 0 1 14 0Z','M14.2 10a2.2 2.2 0 1 1-4.4 0 2.2 2.2 0 1 1 4.4 0'],
  hand: ['M7 12V6a1.5 1.5 0 1 1 3 0v5-7a1.5 1.5 0 1 1 3 0v7-6a1.5 1.5 0 1 1 3 0v6-4a1.5 1.5 0 1 1 3 0v7c0 4-2.5 7-6.5 7-2.5 0-4-.9-5.4-2.6l-3.4-4.2a1.5 1.5 0 0 1 2.2-2.1L8 14'],
  signal: ['M4 18v2m5-7v7m5-12v12m5-17v17'],
  replay: ['M4 11a8 8 0 1 1 1 6','M4 4v7h7','m11.5 8 5 4-5 4V8Z'],
  item: ['m4 8 8-4 8 4v9l-8 4-8-4V8Zm0 0 8 4 8-4m-8 4v9'],
} as const
defineProps<{ name: keyof typeof glyphs }>()
</script>
<template><svg class="hud-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path v-for="line in glyphs[name]" :key="line" :d="line" /></svg></template>
