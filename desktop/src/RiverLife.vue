<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { LifeChoice, LifeChoiceAction, LifeEntry, PetState, WorldEvent } from '@blue-star/world-sdk'
import { placeName } from './petLabels'
import RiverChoiceEditor from './RiverChoiceEditor.vue'
import RiverRadio from './RiverRadio.vue'

const props = defineProps<{ state: PetState; offline?: boolean; confirming?: boolean; receipt?: WorldEvent; initialGroup?: string }>()
const section = ref<'act' | 'notes' | 'radio'>('act')
const group = ref(props.initialGroup ?? '')
const reading = ref('')
const selected = ref<LifeChoice>()
const draft = ref('')
const feedback = ref('')
const submitting = ref(false)
let awaitingChoice = ''
const titles: Record<string, string> = {
  vital: '濒危与救援', legacy: '身后托付', work: '试造与学艺', game: '河岸游戏', shop: '合伙开店', trip: '结伴远行', swapday: '交换一天生活',
  gift: '准备惊喜', riddle: '埋谜寻宝', letter: '给未来的信', story: '同一天的回忆',
  rumor: '沿河传话', song: '河岸民歌', radio: '采访与播音', shore: '走动与补给',
}
const kindGroup: Record<string, string> = {
  craft: 'work', lesson: 'work', match: 'game', interview: 'radio', inheritance: 'legacy',
}
const life = computed(() => props.state.observation.life)
const choices = computed(() => life.value?.choices ?? [])
const entries = computed(() => life.value?.entries ?? [])
function actionGroup(c: LifeChoice) {
  if (c.kind === 'trip') return 'trip'
  return c.type.includes('_') ? c.type.split('_')[0] : 'shore'
}
function entryGroup(e: LifeEntry) { return kindGroup[e.kind] ?? e.kind }
function choiceKey(c: LifeChoice) { return JSON.stringify([c.type, c.target, c.label, c.example]) }
const groups = computed(() => {
  const available = new Set(choices.value.map(actionGroup))
  return Object.keys(titles).filter(key => available.has(key))
})
const activeGroup = computed(() => groups.value.includes(group.value) ? group.value : groups.value[0])
const offerings = computed(() => choices.value.filter(c => actionGroup(c) === activeGroup.value))
const currentChoice = computed(() => selected.value &&
  choices.value.find(c => choiceKey(c) === choiceKey(selected.value!)))
const away = computed(() => props.state.mode === 'roam' || !!props.state.task)
const locked = computed(() => props.confirming || submitting.value || props.offline)
const noteGroups = computed(() => [...new Set(entries.value.map(entryGroup))])
const notes = computed(() => entries.value.filter(e => !reading.value || entryGroup(e) === reading.value)
  .slice().sort((a, b) => (b.day ?? 0) - (a.day ?? 0)))
const limit = ref(12)
watch(reading, () => { limit.value = 12 })

function openChoice(c: LifeChoice) {
  selected.value = c
  draft.value = ''
  feedback.value = ''
}
function closeChoice() {
  selected.value = undefined
  draft.value = ''
}
function showReceipt(event: WorldEvent) {
  feedback.value = event.actor_name + ' · ' + event.text
  if (selected.value && choiceKey(selected.value) === awaitingChoice) closeChoice()
  awaitingChoice = ''
}
watch(() => props.receipt?.id, () => {
  if (props.receipt && awaitingChoice) showReceipt(props.receipt)
})
function changeGroup(next: string) {
  group.value = next
  closeChoice()
  feedback.value = ''
}
function openSection(next: typeof section.value) {
  section.value = next
  feedback.value = ''
}
function openRadioActions() {
  changeGroup('radio')
  openSection('act')
}
function errorText(error: unknown) {
  return (error instanceof Error ? error.message : '暂时未能连上世界。').replace(
    /^Error invoking remote method '[^']+': (?:Error: )?/, '',
  )
}
async function stay() {
  if (locked.value) return
  submitting.value = true
  try {
    await window.pet.command({ kind: 'stay' })
    feedback.value = ''
  } catch (error) {
    feedback.value = errorText(error)
  } finally {
    submitting.value = false
  }
}
async function act() {
  const choice = currentChoice.value
  const text = draft.value.trim()
  if (!choice || locked.value || away.value || (choice.prompt && !choice.optional_text && !text)) return
  const action = { type: choice.type, ...(choice.target && { target: choice.target }),
    ...(choice.prompt && text && { text }) } as LifeChoiceAction
  submitting.value = true
  awaitingChoice = choiceKey(choice)
  feedback.value = ''
  try {
    const event = await window.pet.lifeAction(action)
    showReceipt(event)
  } catch (error) {
    feedback.value = errorText(error)
  } finally {
    submitting.value = false
  }
}
</script>
<template>
  <section class="river-book">
    <header class="river-title">
      <small>{{ state.observation.location.name }} · 第 {{ state.observation.survival.clock.day }} 天</small>
      <h1>河岸生活</h1>
    </header>
    <nav class="river-sections" aria-label="河岸生活">
      <button :aria-pressed="section === 'act'" @click="openSection('act')">参与活动</button>
      <button :aria-pressed="section === 'notes'" @click="openSection('notes')">我的见闻</button>
      <button :aria-pressed="section === 'radio'" @click="openSection('radio')">蓝星电台</button>
    </nav>
    <template v-if="section === 'act'">
      <p v-if="!groups.length" class="empty-note">这里暂时没有可参与的活动。</p>
      <template v-else>
        <label class="river-label" for="river-activity">选择玩法</label>
        <select id="river-activity" :value="activeGroup" :disabled="submitting" @change="changeGroup(($event.target as HTMLSelectElement).value)">
          <option v-for="key in groups" :key="key" :value="key">{{ titles[key] }}</option>
        </select>
        <template v-if="selected">
          <form class="river-editor" @submit.prevent="act">
            <button type="button" class="river-back text-btn" :disabled="submitting" @click="closeChoice">‹ 返回行动列表</button>
            <h2>{{ selected.label }}</h2>
            <RiverChoiceEditor
              v-if="selected.prompt" :key="choiceKey(selected)" v-model="draft" :choice="selected"
            />
            <p v-if="!currentChoice" class="river-hint" role="status">河岸的情况已经变化，请返回选择当前可做的事。</p>
            <template v-else-if="away">
              <p class="river-hint">{{ state.task ? '居民正在执行委托。' : '居民正在漫游。' }}</p>
              <button type="button" class="secondary" :disabled="locked" @click="stay">
                {{ state.task ? '收起委托，留下陪我' : '留下陪我' }}
              </button>
            </template>
            <button v-else class="primary" :disabled="locked || (!!selected.prompt && !selected.optional_text && !draft.trim())">
              {{ submitting || confirming ? '正在确认…' : '让' + state.observation.self.name + '行动' }}
            </button>
          </form>
        </template>
        <ul v-else class="river-actions" aria-label="当前可选行动">
          <li v-for="choice in offerings" :key="choiceKey(choice)">
            <button @click="openChoice(choice)">{{ choice.label }}<span aria-hidden="true">›</span></button>
          </li>
        </ul>
      </template>
      <p v-if="feedback || confirming" class="river-result" role="status">{{ feedback || '正在核对上一次行动的回执。' }}</p>
    </template>

    <template v-else-if="section === 'notes'">
      <p v-if="!entries.length" class="empty-note">这段河岸还没有留下见闻。</p>
      <template v-else>
        <label class="river-label" for="river-topic">查阅见闻</label>
        <select id="river-topic" v-model="reading">
          <option value="">全部见闻</option>
          <option v-for="key in noteGroups" :key="key" :value="key">{{ titles[key] ?? key }}</option>
        </select>
        <ol class="river-notes">
          <li v-for="e in notes.slice(0, limit)" :key="e.kind + ':' + e.id">
            <small>{{ [e.day && '第 ' + e.day + ' 天', e.place && placeName(e.place)].filter(Boolean).join(' · ') }}</small>
            <h2>{{ e.title }}</h2><p>{{ e.text }}</p>
          </li>
        </ol>
        <button v-if="notes.length > limit" class="secondary" @click="limit += 12">继续翻阅</button>
      </template>
    </template>
    <RiverRadio v-else :entries="entries" :can-interview="groups.includes('radio')" @interview="openRadioActions" />
  </section>
</template>
<style scoped>
.river-book { min-width: 0; overflow-wrap: anywhere; }
.river-title small { display: block; margin-bottom: 5px; }
.river-sections { display: flex; gap: 3px; margin: 14px 0 19px; padding: 3px;
  border-radius: 6px; background: #eaeadd; }
.river-sections button { flex: 1; min-height: 31px; padding: 4px 3px; border: 1px solid transparent;
  border-radius: 4px; background: transparent; color: var(--muted); font-size: 12px; }
.river-sections [aria-pressed="true"] { background: var(--paper); border-color: #c9d0bb; color: var(--teal); font-weight: 650; }
.river-label { margin-bottom: 5px; }
.river-actions, .river-notes { list-style: none; padding: 0; margin: 13px 0 0; }
.river-actions li, .river-notes li { border-top: 1px solid var(--line); }
.river-actions li:last-child { border-bottom: 1px solid var(--line); }
.river-actions button { width: 100%; display: flex; justify-content: space-between; align-items: center;
  gap: 12px; padding: 12px 2px; border: 0; background: transparent; text-align: left; color: var(--ink);
  font-size: 14px; line-height: 1.5; }
.river-actions button:hover { color: var(--teal); background: #f0f1e5; }
.river-actions button span { font-size: 19px; color: #66816e; }
.river-notes li { padding: 10px 0 12px; }
.river-notes h2 { margin: 3px 0; font-size: 16px; }
.river-notes p { white-space: pre-line; }
.river-editor { gap: 10px; margin-top: 14px; padding-top: 10px; border-top: 1px solid var(--line); }
.river-back { justify-self: start; padding: 4px 0; font-size: 12px; }
.river-hint { color: var(--muted); }
.river-result { border-left: 3px solid #7b9076; margin-top: 14px; padding: 8px 11px; background: #eaf0e2; }
</style>
