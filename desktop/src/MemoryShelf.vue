<script setup lang="ts">
import { itemTitle, eventNarrative } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { ref, shallowRef, watch } from 'vue'
import type { Biography, Item } from '@blue-star/world-sdk'
import KeepsakeMark from './KeepsakeMark.vue'
const props = defineProps<{ id: string; memorial?: Item; locked: boolean }>()
const emit = defineEmits<{ remember: [Item]; successor: [] }>()
const book = shallowRef<Biography>()
const retry = ref(0),
  failed = ref(false),
  selected = ref('')
watch(
  [() => props.id, retry],
  async ([id], _, cleanup) => {
    let current = true
    cleanup(() => {
      current = false
    })
    book.value = undefined
    failed.value = false
    try {
      const data = await window.pet.biography(id)
      if (current) {
        book.value = data
        selected.value = props.memorial?.id ?? data.items[0]?.id ?? ''
      }
    } catch {
      if (current) failed.value = true
    }
  },
  { immediate: true },
)
function remember() {
  const item = book.value?.items.find((i) => i.id === selected.value)
  if (item) emit('remember', item)
}
const api = window.pet
</script>
<template>
  <section class="memory-shelf" :aria-label="t('居民纪念册')">
    <small>{{ t('居民纪念册') }}</small
    ><template v-if="book">
      <h1>{{ book.resident.name }}</h1>
      <p> {{ t('第 {0} 天启程', book.birth.day || 1) }}<span v-if="book.death">{{ t('，第 {0} 天离世', book.death.day) }}</span
        >{{ t('。') }}
      </p>
      <p v-if="book.death">{{ eventNarrative(book.death) }}</p>
      <p v-if="book.meeting">{{ t('最早遇见的朋友是{0}。', book.meeting.name) }}</p>
      <button class="station-link" @click="api.openRecord('resident', id)">{{ t('翻阅完整生平 ↗') }}</button>
      <fieldset v-if="book.items.length">
        <legend>{{ t('留下的旧物') }}</legend>
        <label for="memorial-item">{{ t('挑一件陈列在桌边') }}</label>
        <select v-model="selected" id="memorial-item">
          <option v-for="i in book.items" :key="i.id" :value="i.id">{{ itemTitle(i) }}</option>
        </select>
        <div class="home-actions">
          <button class="secondary" :disabled="locked || selected === memorial?.id" @click="remember">
            <KeepsakeMark :item="selected" /> {{ selected === memorial?.id ? t('已陈列') : t('留在桌边') }}
          </button>
          <button class="text-btn" @click="api.openRecord('item', selected)">{{ t('查物件来历 ↗') }}</button>
        </div>
      </fieldset>
      <button class="primary" :disabled="locked" @click="emit('successor')">{{ t('让一位新居民启程') }}</button>
    </template>
    <p v-else-if="failed">{{ t('纪念册暂时无法读取。') }}<button class="text-btn" @click="retry++">{{ t('重试') }}</button></p>
    <p v-else>{{ t('正在翻阅生平…') }}</p>
  </section>
</template>
<style scoped>
.memory-shelf {
  padding: 14px 0;
}
h1 {
  margin: 10px 0;
}
.memory-shelf > p {
  margin: 7px 0;
}
fieldset {
  margin: 16px 0;
}
</style>
