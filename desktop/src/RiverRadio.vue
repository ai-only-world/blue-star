<script setup lang="ts">
import { localVoice, spokenLanguage } from '@blue-star/i18n/voice'
import { t } from '@blue-star/i18n'
import { computed, onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import type { LifeEntry } from '@blue-star/world-sdk'
import { placeName } from './petLabels'

const props = defineProps<{ entries: LifeEntry[]; canInterview: boolean }>()
defineEmits<{ interview: [] }>()
const programmes = computed(() => props.entries.filter(e => e.kind === 'radio')
  .slice().sort((a, b) => (b.day ?? 0) - (a.day ?? 0)))
const chosen = ref('')
const broadcast = computed(() => programmes.value.find(p => p.id === chosen.value) ?? programmes.value[0])
const interviews = computed(() => [broadcast.value?.parent, broadcast.value?.related].flatMap(id => {
  const answer = props.entries.find(e => e.id === id)
  if (!answer) return []
  const question = props.entries.find(e => e.id === answer.parent)
  return [{ answer, question, place: question?.place ?? answer.place }]
}))
const synth = window.speechSynthesis
const installed = shallowRef<SpeechSynthesisVoice[]>([])
const voice = computed(() => localVoice(installed.value, broadcast.value?.text ?? ''))
const findingVoice = ref(true)
const playback = ref<'quiet' | 'starting' | 'playing'>('quiet')
const problem = ref('')
let sequence = 0
let utterance: SpeechSynthesisUtterance | undefined
let voiceCheck: number | undefined

function loadVoices() {
  installed.value = synth?.getVoices() ?? []
  if (installed.value.length || !synth) findingVoice.value = false
}
function stop() {
  sequence++
  if (utterance) {
    utterance.onend = null
    utterance.onerror = null
    utterance.onstart = null
    synth.cancel()
    utterance = undefined
  }
  playback.value = 'quiet'
}
function listen() {
  problem.value = ''
  if (playback.value !== 'quiet') { stop(); return }
  loadVoices()
  if (!broadcast.value || !voice.value) return
  const chunks = (broadcast.value.text.match(/[^。！？\n]{1,130}[。！？\n]*|[。！？\n]+/gu) ?? [])
    .map(chunk => chunk.trim()).filter(Boolean)
  const localVoice = voice.value
  const ticket = ++sequence
  playback.value = 'starting'
  function speak(index: number) {
    if (ticket !== sequence) return
    if (index >= chunks.length) {
      playback.value = 'quiet'
      utterance = undefined
      return
    }
    utterance = new SpeechSynthesisUtterance(chunks[index])
    utterance.voice = localVoice
    utterance.lang = localVoice.lang
    utterance.onstart = () => { if (ticket === sequence) playback.value = 'playing' }
    utterance.onend = () => speak(index + 1)
    utterance.onerror = () => {
      if (ticket !== sequence) return
      playback.value = 'quiet'
      utterance = undefined
      problem.value = t('系统朗读中断，可重新收听或阅读逐字稿。')
    }
    synth.speak(utterance)
  }
  speak(0)
}
async function visitInterview(place: string) {
  try {
    await window.pet.openStation(place)
  } catch {
    problem.value = t('暂时打不开观察站。')
  }
}
watch(() => broadcast.value?.id, () => { stop(); problem.value = '' })
onMounted(() => {
  loadVoices()
  synth?.addEventListener('voiceschanged', loadVoices)
  if (findingVoice.value) voiceCheck = window.setTimeout(() => { loadVoices(); findingVoice.value = false }, 2000)
})
onUnmounted(() => { stop(); clearTimeout(voiceCheck); synth?.removeEventListener('voiceschanged', loadVoices) })
</script>
<template>
  <section :aria-label="t('蓝星电台')" class="radio">
    <template v-if="broadcast">
      <label v-if="programmes.length > 1" class="radio-archive">{{ t('选择节目') }} <select :value="broadcast.id" @change="chosen = ($event.target as HTMLSelectElement).value">
          <option v-for="p in programmes" :key="p.id" :value="p.id">{{ p.title }}</option>
        </select>
      </label>
      <div class="radio-tuner">
        <h2>{{ broadcast.title }}</h2>
        <button class="radio-play" :disabled="!voice" @click="listen">
          <span :class="playback === 'quiet' ? 'play-mark' : 'stop-mark'" aria-hidden="true"></span>
          {{ playback === 'quiet' ? t('收听节目') : t('停止收听') }}
        </button>
        <span v-if="playback !== 'quiet'" class="radio-status" role="status">{{ playback === 'playing' ? t('正在播音') : t('正在调入声音…') }}</span>
      </div>
      <p v-if="findingVoice" class="radio-note" role="status">{{ t('正在读取系统声音…') }}</p>
      <p v-else-if="!voice" class="radio-note">{{ t(spokenLanguage(broadcast.text) === 'en' ? '在系统语音设置中添加英语声音后可收听。' : '在系统语音设置中添加中文声音后可收听。') }}</p>
      <p v-if="problem" class="radio-note" role="status">{{ problem }}</p>
      <details :key="broadcast.id" class="radio-transcript" :open="!findingVoice && !voice">
        <summary>{{ t('节目逐字稿') }}</summary>
        <p>{{ broadcast.text }}</p>
      </details>
      <section v-for="field in interviews" :key="field.answer.id" class="radio-source">
        <small>{{ t('采访现场') }}</small>
        <h3 v-if="field.place">{{ placeName(field.place) }}</h3>
        <p v-if="field.question">{{ field.question.text }}</p>
        <p>{{ field.answer.text }}</p>
        <button v-if="field.place" class="station-link" @click="visitInterview(field.place)">{{ t('去观察站看这段河岸 ↗') }}</button>
      </section>
    </template>
    <template v-else>
      <h2>{{ t('等一场河岸采访') }}</h2>
      <p class="radio-note">{{ t('居民采访到同伴后，可以在蓝星傍晚把对话播给大家。') }}</p>
      <button v-if="canInterview" class="secondary" @click="$emit('interview')">{{ t('参与电台采访') }}</button>
    </template>
  </section>
</template>
<style scoped>
.radio-archive { margin-bottom: 12px; }
.radio-archive select { margin-top: 5px; }
.radio-tuner { padding: 18px; border-radius: 8px; background: #294e40; color: #fff6e4; }
.radio-status { color: #d8e1cf; }
.radio-tuner h2 { margin: 0 0 15px; font-size: 21px; }
.radio-play { display: inline-flex; align-items: center; gap: 8px; padding: 7px 11px; min-height: 33px;
  border: 1px solid #cbd5b9; border-radius: 5px; background: #f4eedb; color: #244738; font-size: 13px; }
.play-mark { width: 0; height: 0; border-left: 8px solid currentColor;
  border-top: 5px solid transparent; border-bottom: 5px solid transparent; }
.stop-mark { width: 8px; height: 8px; background: currentColor; }
.radio-status { display: inline-block; margin-left: 10px; font-size: 12px; }
.radio-note { color: var(--muted); margin: 8px 0 12px; }
.radio-transcript p { white-space: pre-line; color: var(--ink); }
.radio-source { margin-top: 14px; border-top: 1px solid var(--line); padding-top: 12px; }
.radio-source h3 { font: 600 17px var(--serif); margin: 4px 0 7px; }
.radio-source p { margin: 4px 0; }
.radio-source .station-link { margin-top: 5px; }
</style>
