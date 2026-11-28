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
  <dl class="body-meters" aria-label="居民身体">
    <div v-for="meter in meters" :key="meter.key">
      <dt>{{ meter.label }}</dt><dd>{{ body[meter.key] }}<span class="meter-track" aria-hidden="true">
        <i :class="{ depleted: meter.highIsDepleted ? body[meter.key] >= 70 : body[meter.key] <= 30 }" :style="{width: body[meter.key]+'%'}"></i>
      </span></dd>
    </div>
  </dl>
</template>
