<script setup lang="ts">
import { t } from '@blue-star/i18n'
import relief from '../assets/ford/river-relief.webp'
import { computed } from 'vue'
const p = defineProps<{
  point: number
  gate: number
  shared: boolean
  broken: boolean
  lane: number
  opened: boolean
  progress: number
  fleet: string
  ships: number
  flag: boolean
}>()
function course(x: number, l: number) {
  const t = x / 1000
  return (
    560 *
    (0.5 +
      0.038 * Math.sin(t * 8 + 0.4) +
      (l ? 1 : -1) *
        0.22 *
        Math.pow(
          Math.sin(Math.PI * Math.min(1, Math.max(0, (t + 0.05) / 0.94))),
          0.85,
        ))
  )
}
const paths = [0, 1].map((l) =>
  Array.from({ length: 85 }, (_, i) => {
    const x = 48 + i * 10
    return (i ? 'L' : 'M') + x + ',' + course(x, l)
  }).join(' '),
)
const boatX = computed(
  () =>
    64 +
    p.progress *
      (p.flag
        ? 812
        : p.opened
          ? 274
          : p.shared && p.lane === p.point
            ? 727
            : 435),
)

const volleys = computed(() => {
  if (p.progress < 0 || p.opened) return []
  const shots = []
  const towerY = course(450, p.lane) + (p.lane ? 57 : -55) - 32
  if (!p.shared || p.point !== p.lane) {
    shots.push([450, towerY, 386], [450, towerY, 459])
  }
  if (p.shared) {
    shots.push([784, 235, 755])
  }
  return shots.flatMap(([x, y, at]) => {
    const t = (boatX.value - at) / 38
    if (t <= 0 || t >= 1) return []
    const hitY = course(boatX.value, p.lane)
    return [
      {
        x: x + (boatX.value - x) * t,
        y: y + (hitY - y) * t - 42 * Math.sin(Math.PI * t),
      },
    ]
  })
})
</script>
<template>
  <svg
    class="ford-chart"
    viewBox="0 0 1000 560"
    role="img"
    :aria-label="t('河湾战场地形图，浅滩在北、芦苇在南，两条航道在渡口汇合')"
  >
    <defs>
      <pattern
        id="fordgrid"
        width="80"
        height="80"
        patternUnits="userSpaceOnUse"
      >
        <path d="M80 0H0V80" fill="none" stroke="#edeac9" opacity=".2" />
      </pattern>
      <g id="watchtower">
        <ellipse cy="5" rx="24" ry="7" fill="#263e39" opacity=".28" />
        <path
          d="m-14 0 3-32 21-5 5 34-15 8z"
          fill="#d1b38a"
          stroke="#534c37"
          stroke-width="2"
        />
        <path d="m0 4 0-34 10-7 5 34z" fill="#846f53" />
        <path d="m-18-30 2-11 14 5 17-8 2 11-18 9z" fill="#795a3d" />
        <path
          d="m-21-43 18-20 23 17-20 10z"
          fill="#8d513a"
          stroke="#564737"
          stroke-width="2"
        />
        <path d="m-21-43 18-20 3 27z" fill="#c38153" />
        <path d="m-8-20 4 1v8l-4-1z" fill="#423e32" />
      </g>
      <g id="stonetower">
        <ellipse cy="4" rx="23" ry="7" fill="#233b36" opacity=".28" />
        <path
          d="m-18 0 3-28 27-4 7 31-17 8z"
          fill="#acaa91"
          stroke="#555c4c"
          stroke-width="2"
        />
        <path d="m2 7 1-31 10-8 6 31z" fill="#727f70" />
        <path
          d="m-18-29 16 6 18-9-14-7z"
          fill="#dfd3b1"
          stroke="#555c4c"
          stroke-width="2"
        />
        <path
          d="m-10-24 11-18 8 17m-15-7 18-17"
          stroke="#725337"
          stroke-width="5"
        />
        <circle cx="14" cy="-51" r="6" fill="#555f54" />
      </g>
      <g id="boat">
        <path
          d="M-18 3Q-5 15 18 0Q3-7-18 3Z"
          fill="#885434"
          stroke="#493d2e"
          stroke-width="2"
        />
        <path
          d="M0 1v-28l13 23z"
          fill="#fff0c6"
          stroke="#877653"
          stroke-width="1.4"
        />
        <path d="m-3-22-9 20 10-2z" fill="#d99262" />
      </g>
    </defs>
    <image
      :href="relief"
      width="1000"
      height="560"
      preserveAspectRatio="none"
    />
    <rect width="1000" height="560" fill="url(#fordgrid)" />
    <g v-for="l in [0, 1]" :key="l">
      <path
        :d="paths[l]"
        fill="none"
        :stroke="lane === l ? '#fff2b4' : '#dcebd8'"
        :opacity="lane === l ? 0.94 : 0.58"
        :stroke-width="lane === l ? 3 : 2"
        stroke-dasharray="5 8"
        stroke-linecap="round"
      />
      <g
        v-if="!shared || point !== l"
        :transform="'translate(450,' + (course(450, l) + (l ? 57 : -55)) + ')'"
      >
        <ellipse rx="54" ry="20" fill="#cec49c" stroke="#a69c79" />
        <use :href="point === l ? '#watchtower' : '#stonetower'" />
        <text y="29" class="maplbl">
          {{ point === l ? t('点射塔') : t('投石台') }}
        </text>
      </g>
      <text :x="179" :y="course(179, l) - 18" class="routelbl">
        {{ l ? t('芦苇口') : t('浅滩口') }}
      </text>
    </g>
    <g v-if="shared" transform="translate(784 272)">
      <use href="#watchtower" />
      <text y="27" class="maplbl">{{ t('汇流哨塔') }}</text>
    </g>
    <g
      v-if="!broken && (!opened || progress < 0.92)"
      :transform="'translate(338,' + course(338, gate) + ') rotate(13)'"
    >
      <path d="M0-28V28" stroke="#544937" stroke-width="10" />
      <path
        d="M0-28V28"
        stroke="#c69b69"
        stroke-width="12"
        stroke-dasharray="4 3"
      />
    </g>
    <g
      transform="translate(871,210)"
      fill="#c0a77b"
      stroke="#695e45"
      stroke-width="2"
    >
      <path d="m-53-5 15-7 10 12-10 8-15-3z M13 2l18-6 10 16-15 5-13-4z" />
      <path d="m-58-7 13-17 21 15-14 9z M9 0l15-19L46-4 26 6z" fill="#ab7653" />
    </g>
    <path d="m874 237 11 47" stroke="#66513c" stroke-width="13" />
    <path
      d="m874 237 11 47"
      stroke="#bc9b6c"
      stroke-width="16"
      stroke-dasharray="4 2"
    />
    <g transform="translate(874,238)">
      <ellipse cy="3" rx="29" ry="9" fill="#c1b48d" />
      <path d="M0 2v-65" stroke="#503e2d" stroke-width="4" />
      <path d="M2-62q16-7 36 2l-9 9 8 8q-20-9-35-2z" fill="#b34f31" />
      <text y="26" class="maplbl">{{ t('渡口战旗') }}</text>
    </g>
    <g
      v-if="progress >= 0"
      :transform="'translate(' + boatX + ',' + course(boatX, lane) + ')'"
    >
      <template v-if="progress < 0.98 || ships > 0">
        <use href="#boat" />
        <g v-if="fleet === 'light' && progress < 0.78">
          <use href="#boat" transform="translate(-24,-13) scale(.8)" />
          <use href="#boat" transform="translate(-23,13) scale(.8)" />
        </g>
      </template>
      <path
        v-if="progress > 0 && progress < 0.97"
        d="M-22 2q-12 1-23-3m21 8q-11 5-24 3"
        fill="none"
        stroke="#e8f1d6"
        opacity=".8"
        stroke-width="2"
      />
      <circle
        v-if="progress >= 0.98 && !ships"
        r="11"
        fill="none"
        stroke="#fff0bf"
        stroke-dasharray="3 3"
      />
    </g>
    <g transform="translate(944,54)" fill="#334d42">
      <path d="m0-16-6 23 6-4 6 4z" />
      <text y="-22" text-anchor="middle" font-size="13">N</text>
    </g>
    <circle
      v-for="(shot, i) in volleys"
      :key="i"
      :cx="shot.x"
      :cy="shot.y"
      r="4"
      fill="#ffde91"
      stroke="#754c2b"
      stroke-width="2"
    />
  </svg>
</template>
<style scoped>
.ford-chart {
  width: 100%;
  display: block;
}
.maplbl,
.routelbl {
  text-anchor: middle;
  paint-order: stroke;
  stroke-linejoin: round;
}
.maplbl {
  fill: #2f4038;
  stroke: #e6dec1;
  stroke-width: 4px;
  font: 600 17px serif;
}
.routelbl {
  fill: #fff6d9;
  stroke: #457371;
  stroke-width: 4px;
  font: 600 21px serif;
  letter-spacing: 3px;
}
@media (max-width: 720px) {
  .maplbl {
    font-size: 30px;
    stroke-width: 5px;
  }
  .routelbl {
    font-size: 33px;
  }
}
</style>
