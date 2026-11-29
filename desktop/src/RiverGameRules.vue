<script setup lang="ts">
import { t } from '@blue-star/i18n'
import { computed, ref, watchEffect } from 'vue'
import { goods } from './petLabels'

const props = defineProps<{ example?: string }>()
const draft = defineModel<string>({ required: true })
interface RuleExample {
  name: string; kind: string; stones: number; take: number[]; last: string; return: boolean; rounds: number; gift: string
}
const initial = ((): Partial<RuleExample> => {
  try {
    return JSON.parse(props.example || '{}') ?? {}
  } catch {
    return {}
  }
})()
const name = ref(String(initial.name ?? ''))
const kind = ref<'take' | 'guess'>(initial.kind === 'guess' ? 'guess' : 'take')
const stones = ref<number>(Number(initial.stones ?? 7))
const steps = ref<string>(Array.isArray(initial.take) ? initial.take.join(t('、')) : '1' + t('、') + '2')
const last = ref(initial.last === 'win' ? 'win' : 'lose')
const mayReturn = ref(initial.return === true)
const rounds = ref(Number(initial.rounds ?? 2))
const gift = ref(String(initial.gift ?? ''))
const amounts = computed(() => steps.value.trim().split(/[、，,\s]+/).map(Number))
const validSteps = computed(() => {
  const values = amounts.value
  return values.includes(1) && values.length <= 6 && new Set(values).size === values.length &&
    values.every(n => Number.isInteger(n) && n > 0 && n <= stones.value)
})
watchEffect(() => {
  const common = { name: name.value.trim(), kind: kind.value, stones: stones.value,
    ...(gift.value && { gift: gift.value }) }
  const taking = kind.value === 'take'
  const valid = common.name && Number.isInteger(common.stones) && common.stones >= 2 &&
    common.stones <= (taking ? 50 : 9) && (taking ? validSteps.value :
      Number.isInteger(rounds.value) && rounds.value >= 1 && rounds.value <= 6)
  draft.value = valid ? JSON.stringify(taking
    ? { ...common, take: amounts.value, last: last.value, return: mayReturn.value }
    : { ...common, rounds: rounds.value }) : ''
})
</script>
<template>
  <div class="rules-form">
    <label>{{ t('游戏名字') }}<input v-model="name" maxlength="32" required /></label>
    <div class="rules-pair">
      <label>{{ t('玩法') }}<select v-model="kind">
        <option value="take">{{ t('轮流取石') }}</option><option value="guess">{{ t('藏石猜数') }}</option>
      </select></label>
      <label>{{ t('石子总数') }}<input v-model.number="stones" type="number" min="2" :max="kind === 'take' ? 50 : 9" required /></label>
    </div>
    <template v-if="kind === 'take'">
      <label>{{ t('每手可取的颗数') }}<input v-model="steps" :placeholder="'1' + t('、') + '2'" required /></label>
      <p v-if="!validSteps" class="rules-note" role="status">{{ t('取法包含一颗，最多六种，各自不超过总数。') }}</p>
      <label>{{ t('取走最后一颗的人') }}<select v-model="last">
        <option value="lose">{{ t('落败') }}</option><option value="win">{{ t('获胜') }}</option>
      </select></label>
      <label class="rules-check"><input v-model="mayReturn" type="checkbox" />{{ t('每人可用一手放回一颗石子') }}</label>
    </template>
    <label v-else>{{ t('每人藏几次') }}<input v-model.number="rounds" type="number" min="1" max="6" required /></label>
    <label>{{ t('败者送给胜者的礼物') }}<select v-model="gift">
      <option value="">{{ t('不约定礼物') }}</option>
      <option v-for="(label, id) in goods" :key="id" :value="id">{{ t('一份{0}', label) }}</option>
    </select></label>
  </div>
</template>
<style scoped>
.rules-form { display: grid; gap: 10px; }
.rules-form input, .rules-form select { margin-top: 4px; }
.rules-pair { display: grid; grid-template-columns: 3fr 2fr; gap: 10px; }
.rules-check { display: flex; align-items: center; gap: 7px; }
.rules-check input { width: auto; margin: 0; accent-color: var(--teal); }
.rules-note { color: #7d402f; font-size: 12px; }
</style>
