<script setup lang="ts">
import { worldMessage } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { computed, ref, watch } from 'vue'
import type { LifeChoice } from '@blue-star/world-sdk'
import RiverGameRules from './RiverGameRules.vue'

const props = defineProps<{ choice: LifeChoice }>()
const draft = defineModel<string>({ required: true })
const type = props.choice.type
const fixedRecipient = type === 'gift_invite' || type === 'gift_story' || type === 'game_invite'
const nameRules = type === 'game_publish' || type === 'game_variant'
const partLabels: Record<string, string[]> = {
  riddle_hide: ['谜名', '谜底'], letter_seal: ['等待几个蓝星日', '留在信物上的线索', '作者的本意'],
}
const example = props.choice.example ?? ''
const examples = example.split(/[｜|]/)
const sample = computed(() => ['rumor_tell', 'song_sing', 'story_recall', 'rumor_start', 'radio_answer'].includes(type)
  ? example : worldMessage('sample', example))
const parts = ref<string[]>((partLabels[type] ?? []).map(() => ''))
const cargoStory = ref('')

if (partLabels[type]) {
  watch(parts, list => {
    const complete = list.every((p, i) => p.trim() && (i === list.length - 1 || !/[｜|]/.test(p)))
    draft.value = complete ? list.map(p => p.trim()).join('｜') : ''
  }, { deep: true, immediate: true })
} else if (type === 'gift_add') {
  watch(cargoStory, story => {
    draft.value = [examples[0], story.trim()].filter(Boolean).join('｜')
  }, { immediate: true })
} else if (fixedRecipient) {
  draft.value = example
}
</script>
<template>
  <RiverGameRules v-if="nameRules" v-model="draft" :example="example" />
  <div v-else-if="partLabels[type]" class="river-fields">
    <label v-for="(label, i) in partLabels[type]" :key="label">
      {{ t(label) }}
      <input v-if="type === 'letter_seal' && i === 0" :value="parts[i]" type="number"
        min="1" max="10000" required :placeholder="worldMessage('sample', examples[i])" @input="parts[i] = ($event.target as HTMLInputElement).value" />
      <textarea v-else v-model="parts[i]" :rows="type === 'riddle_hide' ? 1 : 2" required :placeholder="worldMessage('sample', examples[i])"></textarea>
    </label>
  </div>
  <label v-else-if="type === 'gift_add'" class="river-field"> {{ t('想在重逢时讲的来历（可选）') }} <textarea v-model="cargoStory" rows="2" maxlength="160" :placeholder="worldMessage('sample', examples[1] ?? '')"></textarea>
  </label>
  <template v-else-if="!fixedRecipient">
    <label class="river-field">
      {{ choice.type === 'radio_answer' ? choice.prompt : worldMessage('choice', choice.prompt ?? '') }}
      <textarea v-model="draft" rows="2" maxlength="2048" :placeholder="sample"></textarea>
    </label>
    <button v-if="example && !draft" type="button" class="text-btn fill-example" @click="draft = sample">{{ t('填入示例') }}</button>
  </template>
</template>
<style scoped>
.river-fields { display: grid; gap: 8px; }
.river-field, .river-fields label { line-height: 1.6; }
.river-field :is(textarea,select), .river-fields :is(textarea,input) { margin-top: 4px; }
.fill-example { padding: 3px 0; font-size: 12px; justify-self: start; }
</style>
