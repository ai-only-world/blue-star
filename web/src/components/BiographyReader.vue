<script setup lang="ts">
import { eventNarrative, itemTitle } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import type { Biography, ItemHistory, Location, WorldEvent } from '@blue-star/world-sdk'
import { client } from '../world'
import { actionLabel } from './survivalLabels'
import HudIcon from './HudIcon.vue'
type RecordRef = { kind: 'resident' | 'item' | 'event'; id: string }
const props = defineProps<{ record: RecordRef; locations: Location[] }>()
const emit = defineEmits<{ close: [] }>()
const dialog = ref<HTMLDialogElement>()
const trail = ref<RecordRef[]>([])
const current = computed(() => trail.value.at(-1) ?? props.record)
const biography = shallowRef<Biography>()
const object = shallowRef<ItemHistory>()
const event = shallowRef<WorldEvent>()
const failure = ref(false)
const retry = ref(0)
const place = (id: string) => props.locations.find((p) => p.id === id)?.name ?? id
const open = (kind: RecordRef['kind'], id: string | number) => trail.value.push({ kind, id: String(id) })
watch(
  () => props.record,
  () => {
    trail.value = []
  },
)
watch(
  [current, retry],
  async ([record], _, cleanup) => {
    const abort = new AbortController()
    cleanup(() => abort.abort())
    const signal = AbortSignal.any([abort.signal, AbortSignal.timeout(10000)])
    biography.value = undefined
    object.value = undefined
    event.value = undefined
    failure.value = false
    try {
      if (record.kind === 'resident') {
        const data = await client.biography(record.id, signal)
        if (!abort.signal.aborted) biography.value = data
      } else if (record.kind === 'item') {
        const data = await client.itemHistory(record.id, signal)
        if (!abort.signal.aborted) object.value = data
      } else {
        const data = await client.event(Number(record.id), signal)
        if (!abort.signal.aborted) event.value = data
      }
    } catch {
      if (!abort.signal.aborted) failure.value = true
    }
  },
  { immediate: true },
)
onMounted(() => dialog.value?.showModal())
</script>
<template>
  <dialog
    ref="dialog"
    class="life-album"
    :aria-label="t('河岸档案')"
    @cancel.prevent="emit('close')"
    @click="
      (e) => {
        if (e.target === dialog) emit('close')
      }
    "
  >
    <article>
      <header>
        <button v-if="trail.length" class="back" @click="trail.pop()">{{ t('‹ 返回上一页') }}</button>
        <span v-else>{{ t('蓝星 · 河岸档案') }}</span>
        <button class="close" :aria-label="t('关闭档案')" @click="emit('close')">
          <HudIcon name="close" />
        </button>
      </header>
      <main v-if="biography">
        <small>{{ biography.death ? t('居民纪念册') : t('居民生平') }}</small>
        <h2>{{ biography.resident.name }}</h2>
        <p class="dates"> {{ t('第 {0} 天，来到{1}。', biography.birth.day || 1, place(biography.birth.location_id)) }} </p>
        <p v-if="biography.death">{{ t('第 {0} 天，{1}', biography.death.day, eventNarrative(biography.death)) }}</p>
        <button v-if="biography.meeting" class="entry" @click="open('event', biography.meeting.event_id)"> {{ t('第 {0} 天 · 初次遇见{1} ↗', biography.meeting.day, biography.meeting.name) }} </button>
        <section v-if="biography.items.length">
          <h3>{{ t('留下的物件') }}</h3>
          <button
            v-for="item in biography.items"
            :key="item.id"
            class="entry"
            @click="open('item', item.id)"
          >
            {{ itemTitle(item) }} <span>{{ t('查来历 ↗') }}</span>
          </button>
        </section>
        <section v-if="biography.events.length">
          <h3>{{ t('一生的足迹') }}</h3>
          <button v-for="e in biography.events" :key="e.id" class="entry" @click="open('event', e.id)">
            <small>{{ t('第 {0} 天 · {1}', e.day, place(e.location_id)) }}</small
            >{{ e.actor_name }}{{ eventNarrative(e) }}
          </button>
        </section>
      </main>
      <main v-else-if="object">
        <small>{{ t('物件来历') }}</small>
        <h2>{{ itemTitle(object) }}</h2>
        <section v-if="object.lineage.length">
          <h3>{{ t('师承') }}</h3>
          <div v-for="g in object.lineage" :key="g.id" class="generation">
            <small>{{ t('第 {0} 天 · {1}', g.day, place(g.maker.location_id)) }}</small>
            <p>
              <button class="link" @click="open('resident', g.maker.id)">{{ g.maker.name }}</button
              >{{ t('亲手制成了「{0}」。', g.name) }} </p>
            <p v-if="g.teacher">{{ t('第 {0} 天，{1}当面示范了做法。', g.taught_day, g.teacher) }}</p>
          </div>
        </section>
        <section v-if="object.students.length">
          <h3>{{ t('亲眼学过的人') }}</h3>
          <p v-for="student in object.students" :key="student.id"> {{ t('第 {0} 天 · {1}', student.day, student.title) }}
          </p>
        </section>
        <section v-if="object.events.length">
          <h3>{{ t('流转记录') }}</h3>
          <button v-for="e in object.events" :key="e.id" class="entry" @click="open('event', e.id)">
            <small>{{ t('第 {0} 天 · {1}', e.day, place(e.location_id)) }}</small
            >{{ e.actor_name }}{{ eventNarrative(e) }}
          </button>
        </section>
      </main>
      <main v-else-if="event">
        <small>{{ t('第 {0} 天 · {1}', event.day, place(event.location_id)) }}</small>
        <h2>{{ actionLabel(event) }}</h2>
        <p>
          <button class="link" @click="open('resident', event.actor_id)">{{ event.actor_name }}</button
          >{{ eventNarrative(event) }}
        </p>
        <button
          v-if="event.target?.startsWith('craft-')"
          class="entry"
          @click="open('item', event.target)"
        > {{ t('打开这件作品的来历 ↗') }} </button>
      </main>
      <p v-else-if="failure" role="status"> {{ t('这份档案暂时无法读取。') }}<button class="back" @click="retry++">{{ t('重试') }}</button>
      </p>
      <p v-else role="status">{{ t('正在翻阅档案…') }}</p>
    </article>
  </dialog>
</template>
<style scoped>
.life-album {
  width: min(470px, calc(100vw - 28px));
  max-height: 82dvh;
  margin: auto;
  padding: 0;
  border: 1px solid #9caa95;
  border-radius: 8px;
  color: #253c33;
  background: #faf7ec;
  box-shadow: 0 20px 80px #102b2445;
}
.life-album::backdrop {
  background: #102b245c;
}
article {
  padding: 18px clamp(20px, 6vw, 34px) 30px;
}
header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  border-bottom: 1px solid #ccd1c0;
  padding-bottom: 8px;
  font-size: 12px;
}
main {
  padding-top: 22px;
}
h2,
h3 {
  font-family: 'Songti SC', 'SimSun', Georgia, serif;
  color: #26473c;
}
h2 {
  font-size: 34px;
  margin: 4px 0 10px;
}
h3 {
  font-size: 18px;
  margin: 20px 0 6px;
}
p,
button {
  font-size: 14px;
  line-height: 1.7;
}
small {
  color: #526858;
  font-size: 12px;
}
button {
  color: inherit;
  cursor: pointer;
}
.close {
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
}
.close svg {
  width: 15px;
}
.link,
.back,
.close {
  background: none;
  border: 0;
}
.link,
.back {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.entry {
  width: 100%;
  padding: 10px 0;
  text-align: left;
  background: transparent;
  border: 0;
  border-top: 1px solid #d7dbcb;
}
.entry:hover {
  color: #216752;
}
.entry small,
.generation small {
  display: block;
}
.entry span {
  color: #607364;
  font-size: 12px;
  float: right;
}
.generation {
  padding: 6px 0 6px 12px;
  border-left: 2px solid #9daa8e;
  margin-top: 9px;
}
</style>
