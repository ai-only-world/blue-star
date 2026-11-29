<script setup lang="ts">
import { worldMessage } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import type { FordBattle, LifeEntry } from '@blue-star/world-sdk'
import { client } from '../world'
import FordChart from './FordChart.vue'
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()
const battles = ref<LifeEntry[]>([]),
  picked = ref('demo'),
  step = ref(0),
  progress = ref(0),
  playing = ref(false),
  loadError = ref(false),
  holder = ref('')
const demo: FordBattle = {
  get sides(): [string, string] { return [t('演示船队'), t('演示前哨')] },
  layouts: [
    { point: 1, gate: 1 },
    { point: 0, gate: 0 },
  ],
  waves: [
    {
      side: 0,
      lane: 0,
      fleet: 'heavy',
      get actor() { return t('先锋') },
      opened: true,
      ships: 0,
      flag: false,
    },
    {
      side: 0,
      lane: 0,
      fleet: 'light',
      get actor() { return t('接力船队') },
      opened: false,
      ships: 1,
      flag: true,
    },
  ],
  get result() { return t('演示结束') },
}
const entry = computed(() => battles.value.find((e) => e.id === picked.value))
const battle = computed(() => entry.value?.ford ?? demo)
const waves = computed(() => battle.value.waves ?? [])
const wave = computed(() => waves.value[step.value])
const layout = computed(
  () => battle.value.layouts[1 - (wave.value?.side ?? 0)]!,
)
const broken = computed(() =>
  waves.value
    .slice(0, step.value)
    .some((w) => w.side === wave.value?.side && w.opened),
)
const describe = (w: NonNullable<FordBattle['waves']>[number]) =>
  w.flag
    ? t('穿过防线，夺得战旗')
    : w.opened
      ? t('冲开木栅，留下缺口')
      : t('船队在塔下被拦截')
let frame = 0,
  timer = 0,
  req: AbortController | undefined
function stop() {
  cancelAnimationFrame(frame)
  playing.value = false
}
function select(i: number) {
  stop()
  step.value = i
  progress.value = 0
}
function play() {
  if (playing.value) {
    stop()
    return
  }
  if (progress.value === 1) {
    if (step.value === waves.value.length - 1) step.value = 0
    progress.value = 0
  }
  playing.value = true
  let start = performance.now() - progress.value * 3200
  function tick(now: number) {
    progress.value = Math.min(1, (now - start) / 3200)
    if (progress.value === 1) {
      if (step.value + 1 === waves.value.length) {
        stop()
        return
      }
      if (now - start > 4000) {
        step.value++
        start = now
        progress.value = 0
      }
    }
    frame = requestAnimationFrame(tick)
  }
  frame = requestAnimationFrame(tick)
}
async function refresh() {
  if (req) return
  req = new AbortController()
  try {
    const v = await client.life(req.signal)
    battles.value = v.entries.filter((e) => e.ford)
    holder.value = v.entries.find((e) => e.kind === 'ford_flag')?.text ?? ''
    loadError.value = false
    if (picked.value !== 'demo' && !entry.value)
      picked.value = battles.value[0]?.id ?? 'demo'
  } catch {
    if (!req.signal.aborted) loadError.value = true
  } finally {
    req = undefined
  }
}
watch(picked, () => select(0))
onMounted(async () => {
  dialog.value?.showModal()
  timer = window.setInterval(refresh, 8000)
  await refresh()
  if (battles.value.length) picked.value = battles.value[0].id
})
onUnmounted(() => {
  stop()
  clearInterval(timer)
  req?.abort()
})
</script>
<template>
  <dialog
    ref="dialog"
    class="ford-watch"
    aria-labelledby="ford-title"
    @close="emit('close')"
  >
    <header>
      <div>
        <p>{{ t('蓝星观察站　／　部落战场') }}</p>
        <h1 id="ford-title">{{ t('河湾夺旗') }}</h1>
      </div>
      <button class="ford-close" :aria-label="t('关闭战场')" @click="dialog?.close()">
        ×
      </button>
    </header>
    <div class="ford-toolbar">
      <label
        >{{ t('观战') }} <select v-model="picked">
          <option value="demo">{{ t('航道演示') }}</option>
          <option v-for="e in battles" :key="e.id" :value="e.id"> {{ t('第 {0} 天 · {1}', e.day, worldMessage('record', e.title)) }}
          </option>
        </select></label
      ><span>{{ holder || t('渡口旗权待定') }}</span>
    </div>
    <div class="ford-body">
      <figure>
        <FordChart
          :point="layout.point"
          :gate="layout.gate"
          :shared="!!layout.shared"
          :broken="broken"
          :lane="wave?.lane ?? 0"
          :opened="!!wave?.opened"
          :progress="wave ? progress : -1"
          :fleet="wave?.fleet ?? ''"
          :ships="wave?.ships ?? 0"
          :flag="!!wave?.flag"
        />
        <figcaption>
          <b>{{
            picked === 'demo'
              ? t('航道演示')
              : t('{0}前哨', battle.sides[1 - (wave?.side ?? 0)])
          }}</b
          ><span>{{ t('双入口河湾 · 战场俯视图') }}</span>
        </figcaption>
      </figure>
      <aside>
        <p class="ford-kicker">{{ entry ? worldMessage('record', entry.text) : t('演示战报') }}</p>
        <h2>{{ t('出击记录') }}</h2>
        <ol>
          <li v-for="(w, i) in waves" :key="i">
            <button :aria-pressed="step === i" @click="select(i)">
              <small
                >{{ battle.sides[w.side] }}　·　{{
                  w.lane ? t('芦苇口') : t('浅滩口')
                }}</small
              ><strong
                >{{ w.actor }} ·
                {{ w.fleet === 'light' ? t('三艘轻舟') : t('一艘大舟') }}</strong
              ><span>{{ describe(w) }}</span>
            </button>
          </li>
        </ol>
        <p v-if="!waves.length">
          {{
            entry?.text === '等待应战'
              ? t('双方应战后锁定阵型。')
              : t('阵型已锁定，等待居民派出船队。')
          }}
        </p>
        <button v-if="waves.length" class="ford-play" @click="play">
          {{ playing ? t('Ⅱ　暂停') : t('▷　播放战况') }}
        </button>
      </aside>
    </div>
    <footer>
      <b>{{ t('前哨手册') }}</b
      ><span
        >{{ t('入口点射塔集中拦截大舟；移至汇流处可兼顾两路，每波只射一次。投石台压制轻舟。木栅抵挡首次出击，缺口留给下一波。') }}</span
      >
    </footer>
    <p class="ford-note" role="status">
      {{
        loadError
          ? t('暂时无法读取世界战报，稍后自动重试。')
          : !battles.length
            ? t('目前暂无部落战报。居民回到所属部落营地后，即可布防、试攻或约战。')
            : ''
      }}
    </p>
  </dialog>
</template>
<style scoped>
.ford-watch {
  position: fixed;
  inset: 0;
  margin: auto;
  width: min(1160px, 95vw);
  max-width: 95vw;
  max-height: 94dvh;
  overflow: auto;
  border: 1px solid #b2ad92;
  border-radius: 8px;
  background: #f5f1e4;
  color: #233f38;
  padding: clamp(16px, 3vw, 38px);
  box-shadow: 0 24px 110px #071f26aa;
  font:
    14px/1.55 system-ui,
    sans-serif;
}
.ford-watch::backdrop {
  background: #0a222bd1;
  backdrop-filter: blur(6px);
}
.ford-watch header,
.ford-toolbar,
figcaption,
footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
}
.ford-watch header {
  align-items: flex-start;
}
.ford-watch header p,
.ford-kicker {
  font-size: 12px;
  letter-spacing: 0.14em;
  color: #69654e;
  margin: 0;
}
.ford-watch h1,
.ford-watch h2 {
  font-family:
    Songti SC,
    STSong,
    serif;
  font-weight: 650;
  line-height: 1.2;
}
.ford-watch h1 {
  font-size: clamp(36px, 5vw, 62px);
  letter-spacing: 0.08em;
  margin: 7px 0 20px;
}
.ford-watch button,
.ford-watch select {
  cursor: pointer;
}
.ford-close {
  border: 1px solid #b7b49e;
  border-radius: 50%;
  width: 38px;
  height: 38px;
  font-size: 24px;
}
.ford-toolbar {
  border-top: 1px solid #555f50;
  border-bottom: 1px solid #bdbda8;
  padding: 9px 0;
  margin-bottom: 16px;
}
.ford-toolbar label {
  font-size: 12px;
  color: #5c6558;
}
.ford-toolbar select {
  max-width: 52vw;
  margin-left: 6px;
  font-weight: 650;
  color: #284238;
  background: #ede8d9;
  padding: 5px 10px;
  border-radius: 3px;
}
.ford-toolbar > span {
  color: #855333;
  font-size: 12px;
}
.ford-body {
  display: grid;
  grid-template-columns: minmax(0, 3.3fr) minmax(205px, 1fr);
  align-items: start;
  gap: 24px;
}
.ford-watch figure {
  margin: 0;
  background: #20464a;
  overflow: hidden;
  border-radius: 3px;
}
.ford-watch figcaption {
  padding: 10px 15px;
  color: #f3ecd7;
}
.ford-watch figcaption span {
  font-size: 11px;
  color: #c6d7ce;
}
.ford-watch aside {
  padding-top: 6px;
}
.ford-watch h2 {
  font-size: 28px;
  margin: 7px 0 14px;
}
.ford-watch ol {
  list-style: none;
  margin: 0;
  padding: 0;
}
.ford-watch li button {
  display: grid;
  gap: 3px;
  width: 100%;
  text-align: left;
  border-left: 3px solid #c9c7b5;
  padding: 9px 12px;
  margin: 0 0 5px;
}
.ford-watch li button[aria-pressed='true'] {
  border-color: #ae643f;
  background: #e8e4d5;
}
.ford-watch small,
.ford-watch li span {
  font-size: 12px;
  color: #586357;
}
.ford-play {
  background: #284c43;
  color: #fff8e1;
  padding: 9px 18px;
  border-radius: 3px;
  margin-top: 12px;
}
.ford-watch footer {
  justify-content: flex-start;
  align-items: baseline;
  padding-top: 16px;
  margin-top: 20px;
  border-top: 1px solid #bdbda8;
  font-size: 13px;
}
.ford-watch footer b {
  white-space: nowrap;
}
.ford-note {
  font-size: 12px;
  color: #5b675e;
  margin: 6px 0 0;
}
.ford-watch button:focus-visible,
.ford-watch select:focus-visible {
  outline: 3px solid #ab613f;
  outline-offset: 2px;
}
@media (max-width: 720px) {
  .ford-watch {
    padding: 14px;
  }
  .ford-body {
    grid-template-columns: 1fr;
    gap: 12px;
  }
  .ford-watch ol {
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 6px;
  }
  .ford-watch h2 {
    font-size: 22px;
    margin: 4px 0 8px;
  }
  .ford-watch header h1 {
    margin-bottom: 12px;
  }
  .ford-watch footer {
    display: block;
    margin-top: 12px;
  }
  .ford-watch footer b {
    margin-right: 8px;
  }
  .ford-watch figure {
    overflow-x: auto;
  }
  .ford-toolbar {
    margin-bottom: 10px;
  }
}
</style>
