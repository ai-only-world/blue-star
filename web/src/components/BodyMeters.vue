<script setup lang="ts">
import type { Body } from '@blue-star/world-sdk'
defineProps<{ body: Body }>()
const meters = [
  { key: 'hunger', label: '饥饿', highIsDepleted: true },
  { key: 'thirst', label: '口渴', highIsDepleted: true },
  { key: 'energy', label: '体力', highIsDepleted: false },
] as const
</script>
<template>
  <p v-if="body.vital?.status === 'deceased'" class="vital-label">已离世 · 生平已归档</p>
  <p v-else-if="body.vital" class="vital-label">濒危 · 还可应对 {{ 6 - body.vital.rounds }} 个回合</p>
  <dl v-if="body.vital?.status !== 'deceased'" class="body-meters" aria-label="居民身体">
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
