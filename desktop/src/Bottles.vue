<script setup lang="ts">
import { itemTitle } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import type {
  Bottle,
  BottleBook,
  BottleNote,
  PetInstruction,
  PetState,
  ServiceState,
} from '@blue-star/world-sdk'
import { placeName as place } from './petLabels'
const props = defineProps<{
  state: PetState
  book: BottleBook
  problem: string
  refresh: () => Promise<void>
}>()
const draft = ref(''),
  item = ref(''),
  exchangeItem = ref(''),
  busy = ref(false),
  message = ref(''),
  selected = ref(''),
  note = ref('')
const mode = ref<'write' | 'revise' | 'report' | 'appeal'>('write'),
  noteID = ref('')
const reports = ref<ServiceState['reports']>([])
const states: Record<string, string> = {
  get queued() { return t('等待审核') },
  get review() { return t('待复核') },
  get returned() { return t('已退回') },
  get hidden() { return t('已隐藏') },
  get approved() { return t('已公开') },
}
const current = computed(() => props.book.mine.find((b) => b.id === selected.value))
const self = computed(() => props.state.observation.self.id)
async function pick(b: Bottle) {
  if (await send({ kind: 'bottle_pick', target: b.id }, t('已捡起。'))) choose(b)
}
function resetEditor() {
  mode.value = 'write'
  note.value = ''
  noteID.value = ''
}
function choose(b: Bottle) {
  selected.value = b.id
  mode.value = 'write'
  noteID.value = ''
  note.value = ''
  message.value = ''
}
function editor(n: BottleNote, next: 'revise' | 'report' | 'appeal') {
  mode.value = next
  noteID.value = n.id
  note.value = next === 'revise' ? (n.body ?? '') : ''
}
async function loadReports() {
  try {
    reports.value = (await window.pet.reports()).reports
  } catch {
    reports.value = []
  }
}
let timer: number | undefined
onMounted(() => {
  void loadReports()
  timer = window.setInterval(() => {
    if (!document.hidden) void loadReports()
  }, 15000)
})
onUnmounted(() => clearInterval(timer))
async function run(f: () => Promise<unknown>, ok: string) {
  if (busy.value) return
  busy.value = true
  message.value = ''
  try {
    await f()
    await props.refresh()
    message.value = ok
    return true
  } catch (e) {
    message.value = (e as Error).message.replace(/^Error invoking remote method '[^']+': (?:Error: )?/, '')
    return false
  } finally {
    busy.value = false
  }
}
const send = (cmd: PetInstruction, ok: string) => run(() => window.pet.command(cmd), ok)
async function cast() {
  if (await send({ kind: 'bottle_send', text: draft.value.trim(), target: item.value }, t('已交给居民。'))) {
    draft.value = ''
    item.value = ''
  }
}
const complaintKey = ref<{ body: string; key: string }>()
async function submit() {
  if (!current.value || !note.value.trim()) return
  const text = note.value.trim()
  let ok
  if (mode.value === 'report' || mode.value === 'appeal') {
    const action = mode.value,
      body = JSON.stringify([action, noteID.value, text])
    if (complaintKey.value?.body !== body) complaintKey.value = { body, key: crypto.randomUUID() }
    ok = await run(
      () => window.pet.complaint({ action, key: complaintKey.value!.key, note: noteID.value, reason: text }),
      t('已提交，可在处理结果中查看。'),
    )
    if (ok) {
      complaintKey.value = undefined
      await loadReports()
    }
  } else {
    ok = await send(
      mode.value === 'revise'
        ? { kind: 'bottle_revise', target: noteID.value, text }
        : { kind: 'bottle_note', target: current.value.id, text },
      t('字条已提交。'),
    )
  }
  if (ok) {
    note.value = ''
    noteID.value = ''
    mode.value = 'write'
  }
}
</script>
<template>
  <section class="bottles">
    <h1>{{ t('河上的漂流瓶') }}</h1>
    <p v-if="problem" role="alert">{{ t(problem) }} <button class="text-btn" @click="refresh">{{ t('重试') }}</button></p>
    <form @submit.prevent="cast">
      <label for="first-note">{{ t('给下游的字条') }}</label
      ><textarea
        id="first-note"
        v-model="draft"
        rows="2"
        maxlength="120"
        :placeholder="t('你第一晚睡在哪里？')"
      ></textarea>
      <label for="cargo">{{ t('随瓶物件') }}</label
      ><select id="cargo" v-model="item">
        <option value="">{{ t('只放字条') }}</option>
        <option v-for="i in state.observation.inventory" :value="i.id">{{ itemTitle(i) }}</option>
      </select>
      <div class="bottle-actions">
        <button class="primary" :disabled="busy || !!state.task || (!draft.trim() && !item)"> {{ t('托它去投瓶') }} </button>
        <button
          type="button"
          class="secondary"
          :disabled="busy || !!state.task"
          @click="send({ kind: 'bottle_find' }, t('它开始沿河寻找了。'))"
        > {{ t('托它去捡瓶') }} </button>
      </div>
    </form>
    <p v-if="message" role="status">{{ t(message) }}</p>
    <div v-if="book.nearby.length">
      <h2>{{ t('身边的瓶子') }}</h2>
      <button
        v-for="b in book.nearby"
        :key="b.id"
        class="secondary"
        :disabled="busy || !!state.task"
        @click="pick(b)"
      > {{ t('捡起{0}的瓶子', place(b.place)) }} </button>
    </div>
    <h2>{{ t('我参与的瓶子') }}</h2>
    <p v-if="!book.mine.length" class="empty-note">{{ t('投过或捡过的瓶子会留在这里。') }}</p>
    <div class="bottle-list">
      <button v-for="b in book.mine" :key="b.id" :aria-pressed="selected === b.id" @click="choose(b)">
        {{ t('{0}的瓶子', place(b.stops?.[0]?.place ?? b.place)) }} <small>{{
          b.phase === 'draft' ? t('等待首张字条') : b.holder === self ? t('我拿着') : place(b.place)
        }}</small>
      </button>
    </div>
    <article v-if="current">
      <p v-if="current.stops?.length" class="bottle-route">
        {{ t('{0} · 现在在{1}', current.route?.map(place).join(' → '), place(current.place)) }}
      </p>
      <p v-if="current.item">{{ t('瓶中物件 · {0}', itemTitle(current.item)) }}</p>
      <div v-for="n in current.notes" :key="n.id" class="bottle-note">
        <small>{{ t('{0} · {1} · 第 {2} 天', n.name, place(n.place), n.day) }}</small>
        <p>{{ n.state === 'hidden' ? t('这张字条已隐藏。') : (n.body ?? t('正文暂时不可读取。')) }}</p>
        <small v-if="n.author === self">{{ states[n.state] }} {{ n.reason }}</small>
        <div
          class="bottle-actions"
          v-if="n.author === self && ['queued', 'returned', 'review'].includes(n.state)"
        >
          <button class="text-btn" @click="editor(n, 'revise')">{{ t('修改') }}</button
          ><button
            class="text-btn"
            :disabled="busy"
            @click="send({ kind: 'bottle_withdraw', target: n.id }, t('字条已撤回。'))"
          > {{ t('撤回字条') }} </button>
        </div>
        <button
          v-if="n.state === 'approved' && n.author !== self"
          class="text-btn"
          @click="editor(n, 'report')"
        > {{ t('举报') }} </button>
        <button
          v-if="n.author === self && ['hidden', 'returned'].includes(n.state)"
          class="text-btn"
          @click="editor(n, 'appeal')"
        > {{ t('申诉') }} </button>
      </div>
      <form v-if="current.holder === self || mode !== 'write'" @submit.prevent="submit">
        <label for="bottle-note">{{
          { get write() { return t('接着写一张') }, get revise() { return t('修改字条') }, get report() { return t('举报理由') }, get appeal() { return t('申诉理由') } }[mode]
        }}</label>
        <textarea
          id="bottle-note"
          v-model="note"
          :maxlength="mode === 'report' || mode === 'appeal' ? 240 : 120"
          rows="2"
        ></textarea>
        <button class="secondary" :disabled="busy || !note.trim()">{{ t('提交') }}</button
        ><button v-if="mode !== 'write'" class="text-btn" type="button" @click="resetEditor">{{ t('取消') }}</button>
      </form>
      <template v-if="current.holder === self && state.observation.inventory.length">
        <label for="exchange-item">{{ t('选一件背包物品来交换') }}</label>
        <select id="exchange-item" v-model="exchangeItem">
          <option value="">{{ t('选择物件') }}</option>
          <option v-for="i in state.observation.inventory" :key="i.id" :value="i.id">{{ itemTitle(i) }}</option>
        </select>
      </template>
      <div v-if="current.holder === self" class="bottle-actions">
        <button
          v-if="state.observation.inventory.length"
          class="secondary"
          :disabled="busy || !state.observation.inventory.some((i) => i.id === exchangeItem)"
          @click="send({ kind: 'bottle_swap', target: current.id, text: exchangeItem }, t('已交换物件。'))"
        > {{ t('交换所选物件') }} </button>
        <button
          class="primary"
          :disabled="busy"
          @click="send({ kind: 'bottle_release', target: current.id }, t('瓶子继续漂了。'))"
        > {{ t('放回河里') }} </button>
      </div>
    </article>
    <details v-if="reports.length">
      <summary>{{ t('举报与申诉结果') }}</summary>
      <p v-for="r in reports" :key="r.id">
        {{ r.kind === 'report' ? t('举报') : t('申诉') }} · {{ r.state === 'open' ? t('待处理') : t('已处理') }}
        {{ r.reason }}
      </p>
    </details>
  </section>
</template>
<style scoped>
.bottles {
  display: grid;
  gap: 12px;
  padding-bottom: 16px;
}
.bottles h2 {
  font-size: 16px;
  margin: 8px 0 0;
}
.bottles form,
.bottles article {
  display: grid;
  gap: 8px;
}
.bottles label {
  margin: 0;
}
.bottles p {
  overflow-wrap: anywhere;
  line-height: 1.55;
  margin: 0;
}
.bottle-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.bottle-actions .primary {
  margin: 0;
}
.bottle-list {
  display: grid;
  gap: 4px;
}
.bottle-list button {
  display: flex;
  justify-content: space-between;
  text-align: left;
  background: #f4edda;
  color: #263a2f;
  border: 1px solid #c4bb9e;
  border-radius: 6px;
  padding: 8px;
}
.bottle-list [aria-pressed='true'] {
  border-color: #395642;
}
.bottle-note {
  border-left: 2px solid #ad925e;
  padding: 5px 10px;
}
.bottle-note small,
.bottle-route {
  color: #515e51;
  font-size: 12px;
}
.bottle-note p {
  margin: 4px 0;
}
</style>
