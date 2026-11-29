<script setup lang="ts">
import { eventNarrative } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { client, type WorldEvent } from '../world'
import { actionLabel } from './survivalLabels'

const props = defineProps<{ day: number; count?: number; places: Map<string, string> }>()
const events = shallowRef<WorldEvent[] | null>(null)
const more = ref(false)
const busy = ref(false)
const failed = ref(false)
let request: AbortController | undefined

async function load() {
  if (request) return
  const controller = new AbortController()
  const countAtStart = props.count
  request = controller
  busy.value = true
  failed.value = false
  const timeout = window.setTimeout(() => controller.abort(), 10000)
  try {
    const previous = events.value ?? []
    const page = await client.chronicleDay(props.day, previous.at(-1)?.id ?? 0, controller.signal)
    if (request !== controller) return
    events.value = [...previous, ...page.events]
    more.value = page.has_more
  } catch {
    if (request === controller) failed.value = true
  } finally {
    window.clearTimeout(timeout)
    if (request === controller) {
      request = undefined
      busy.value = false
      if (!failed.value && props.count !== countAtStart) readNewActions()
    }
  }
}

function readNewActions() {
  if (!more.value && (props.count ?? 0) > (events.value?.length ?? 0)) void load()
}
watch(() => props.count, readNewActions)
onMounted(load)
onBeforeUnmount(() => {
  request?.abort()
  request = undefined
})
</script>

<template>
  <section class="day-actions" :aria-label="t('居民行动记录')" :aria-busy="busy">
    <template v-if="events?.length">
      <h4>{{ t('居民行动记录') }}</h4>
      <ol>
        <li v-for="event in events" :key="event.id">
          <div><strong>{{ event.actor_name }}</strong> · {{ actionLabel(event) }} · {{ places.get(event.location_id) ?? event.location_id }}</div>
          <p>{{ event.type === 'say' ? '「' + event.text + '」' : eventNarrative(event) }}</p>
        </li>
      </ol>
    </template>
    <p v-else-if="events && !busy && !failed">{{ t('当天暂无居民行动记录') }}</p>
    <p v-if="failed" role="status">{{ t('当天的记录暂时无法读取。') }}<button @click="load">{{ t('重试') }}</button></p>
    <p v-else-if="busy" role="status">{{ t('正在读取行动记录…') }}</p>
    <button v-else-if="more" @click="load">{{ t('更多行动记录') }}</button>
  </section>
</template>

<style scoped>
.day-actions { color:var(--muted); font-size:14px; line-height:1.7; }
h4 { margin:20px 0 5px; font-size:14px; color:var(--forest); }
ol { list-style:none; padding:0; margin:0; }
li { padding:12px 0; border-bottom:1px solid var(--rule); overflow-wrap:anywhere; }
li div { font-size:12px; }
li p { margin-top:3px; color:var(--text); }
button { min-height:40px; color:var(--copper); text-decoration:underline; text-underline-offset:3px; }
</style>
