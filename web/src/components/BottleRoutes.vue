<script setup lang="ts">
import { t } from '@blue-star/i18n'
import { onMounted, onUnmounted, ref } from 'vue'
import { client, type Location, type Resident } from '../world'
import type { Bottle } from '@blue-star/world-sdk'
const props = defineProps<{ locations: Location[]; residents: Resident[] }>()
const name = (id: string) => props.locations.find((l) => l.id === id)?.name ?? id
const resident = (id: string) => props.residents.find((r) => r.id === id)?.name ?? id
const verbs: Record<string, string> = {
  get bottle_cast() { return t('投瓶') },
  get bottle_pick() { return t('捡起') },
  get bottle_release() { return t('放流') },
  get bottle_note() { return t('续写') },
  get bottle_swap() { return t('换物') },
  get bottle_carry() { return t('携带经过') },
}
const bottles = ref<Bottle[]>([]),
  error = ref(false),
  loaded = ref(false)
let timer: number | undefined, request: AbortController | undefined
async function refresh() {
  if (request) return
  const current = new AbortController()
  request = current
  const timeout = window.setTimeout(() => current.abort(), 8000)
  try {
    bottles.value = await client.bottleRoutes(current.signal)
    error.value = false
    loaded.value = true
  } catch {
    error.value = true
  } finally {
    clearTimeout(timeout)
    request = undefined
  }
}
onMounted(() => {
  void refresh()
  timer = window.setInterval(() => {
    if (!document.hidden) void refresh()
  }, 8000)
})
onUnmounted(() => {
  clearInterval(timer)
  request?.abort()
})
</script>
<template>
  <p v-if="error" class="drawer-empty" role="status"> {{ t('河上行程暂时无法读取。') }}<button class="inline-action" @click="refresh">{{ t('重试') }}</button>
  </p>
  <p v-else-if="!loaded" class="drawer-empty">{{ t('正在查看河岸…') }}</p>
  <p v-else-if="!bottles.length" class="drawer-empty"> {{ t('河上还没有漂流瓶。让自己的居民写张字条，或带一件物件去河岸放流。') }} </p>
  <article v-for="b in bottles" :key="b.id" class="river-letter">
    <h3>{{ t('{0}的漂流瓶', resident(b.creator)) }}</h3>
    <p>{{ b.phase === 'held' ? t('由{0}携带', resident(b.holder ?? '')) : t('漂至') }} · {{ name(b.place) }}</p>
    <p v-if="b.route?.length">{{ b.route.map(name).join(' → ') }}</p>
    <ol>
      <li v-for="(stop, i) in b.stops" :key="i">
        <span>{{ t('第 {0} 天 · {1}', stop.day, name(stop.place)) }}</span
        ><b>{{ stop.name }} · {{ verbs[stop.verb] ?? stop.verb }}</b>
      </li>
    </ol>
  </article>
</template>
<style scoped>
.river-letter {
  padding: 18px 0;
  border-bottom: 1px solid var(--line);
}
.river-letter h3 {
  font: 600 20px var(--serif);
  margin: 0;
  color: var(--ivory);
}
.river-letter p,
.river-letter li span {
  color: #c8d2c0;
  font-size: 13px;
}
.river-letter ol {
  list-style: none;
  border-left: 1px solid #778871;
  margin: 12px 0 0 3px;
  padding-left: 14px;
}
.river-letter li {
  display: grid;
  gap: 4px;
  margin-top: 9px;
}
.river-letter li b {
  font-size: 14px;
  font-weight: 500;
}
</style>
