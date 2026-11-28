<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { client, type Location, type WorldEvent } from '../world'
import { actionLabel, journalTime } from './survivalLabels'

const props = defineProps<{ residentId: string; locations: Location[] }>()
const places = computed(() => new Map(props.locations.map(place => [place.id, place.name])))
const rows = shallowRef<WorldEvent[]>([])
const pageNumber = ref(1)
const hasNext = ref(false)
const failedPage = ref<number | null>(null)
const request = shallowRef<AbortController | null>(null)
const scroll = ref<HTMLElement>()

async function loadPage(target: number) {
  if (request.value) return
  const controller = new AbortController()
  request.value = controller
  failedPage.value = null
  const timer = window.setTimeout(() => controller.abort(), 10000)
  const backwards = target < pageNumber.value
  try {
    const page = backwards
      ? await client.olderEvents(rows.value[0].id, props.residentId, controller.signal)
      : await client.residentHistory(props.residentId, rows.value.at(-1)?.id ?? 0, controller.signal)
    if (request.value !== controller) return
    rows.value = page.events
    hasNext.value = backwards || page.has_more
    pageNumber.value = target
    await nextTick()
    scroll.value?.scrollTo(0, 0)
  } catch {
    if (request.value === controller) failedPage.value = target
  } finally {
    window.clearTimeout(timer)
    if (request.value === controller) request.value = null
  }
}

onMounted(() => loadPage(1))
onBeforeUnmount(() => {
  request.value?.abort()
  request.value = null
})
</script>

<template>
  <p v-if="failedPage !== null" class="drawer-empty" role="status">
    经历暂时无法读取。<button class="inline-action" @click="loadPage(failedPage)">重试</button>
  </p>
  <section ref="scroll" class="archive-scroll" aria-label="个人行动记录" :aria-busy="!!request">
    <ol v-if="rows.length" class="journal-list">
      <li v-for="event in rows" :key="event.id">
        <div class="entry-meta">
          <time :datetime="event.at"><span v-if="event.day">第 {{event.day}} 天 · </span>{{ journalTime.format(new Date(event.at)) }}</time>
          <span>{{ places.get(event.location_id) ?? event.location_id }}</span>
        </div>
        <p><strong class="history-action">{{ actionLabel(event) }}</strong>{{ event.type === 'say' ? '「' + event.text + '」' : event.text }}</p>
      </li>
    </ol>
    <p v-else-if="request" class="drawer-empty" role="status">正在读取经历…</p>
    <p v-else-if="failedPage === null" class="drawer-empty">这位居民还没有行动记录。</p>
  </section>
  <nav v-if="pageNumber > 1 || hasNext" class="journal-pages history-pages" aria-label="经历分页">
    <button :disabled="!!request || pageNumber === 1" @click="loadPage(pageNumber - 1)">上一页</button>
    <span aria-live="polite">第 {{ pageNumber }} 页</span>
    <button :disabled="!!request || !hasNext" @click="loadPage(pageNumber + 1)">下一页</button>
  </nav>
</template>
