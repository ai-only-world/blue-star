<script setup lang="ts">
import { t } from '@blue-star/i18n'
import type { Body } from '@blue-star/world-sdk'
defineProps<{ body: Body }>()
const meters = [
  { key: 'hunger', get label() { return t('饥饿') }, highIsDepleted: true },
  { key: 'thirst', get label() { return t('口渴') }, highIsDepleted: true },
  { key: 'energy', get label() { return t('体力') }, highIsDepleted: false },
] as const
</script>
<template>
  <p v-if="body.vital?.status === 'deceased'" class="vital-label">{{ t('已离世 · 生平已归档') }}</p>
  <p v-else-if="body.vital" class="vital-label">{{ t('濒危 · 还可应对 {0} 个回合', 6 - body.vital.rounds) }}</p>
  <dl v-if="body.vital?.status !== 'deceased'" class="body-meters" :aria-label="t('居民身体')">
    <div v-for="meter in meters" :key="meter.key">
      <dt>{{ meter.label }}</dt><dd>{{ body[meter.key] }}<span class="meter-track" aria-hidden="true">
        <i :class="{ depleted: meter.highIsDepleted ? body[meter.key] >= 70 : body[meter.key] <= 30 }" :style="{width: body[meter.key]+'%'}"></i>
      </span></dd>
    </div>
  </dl>
</template>

<style scoped>
.vital-label { font-size:13px; font-weight:600; margin:6px 0; }
</style>
