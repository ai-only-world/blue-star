<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { PetInstruction, PetState } from '@blue-star/world-sdk'
import { placeName, goods } from './petLabels'
const props = defineProps<{ state: PetState; locked: boolean }>()
const emit = defineEmits<{ command: [PetInstruction]; workshop: [] }>()
const friend = ref('')
const item = ref('')
const visit = computed(() => props.state.visit)
const guest = computed(() => visit.value?.guest.id === props.state.observation.self.id)
const peer = computed(() => (guest.value ? visit.value?.host : visit.value?.guest))
const together = computed(
  () => !!peer.value && peer.value.location_id === props.state.observation.location.id,
)
const objects = computed(() => [
  ...props.state.observation.inventory,
  ...Object.entries(props.state.observation.survival.packs[0].goods)
    .filter(([, n]) => n > 0)
    .map(([id]) => ({ id, name: goods[id] ?? id })),
])
watch(
  () => props.state.friends,
  (friends) => {
    if (!friends?.some((p) => p.id === friend.value)) friend.value = friends?.[0]?.id ?? ''
  },
  { immediate: true },
)
watch(
  objects,
  (list) => {
    if (!list.some((p) => p.id === item.value)) item.value = list[0]?.id ?? ''
  },
  { immediate: true },
)
function visitAction(kind: 'visit_open' | 'visit_greet' | 'visit_end' | 'visit_meet') {
  if (visit.value) emit('command', { kind, target: visit.value.id })
}
</script>
<template>
  <section class="visit-room" aria-label="桌边小门">
    <header class="door-head">
      <span class="door-mark" aria-hidden="true"></span>
      <div>
        <small>{{ state.observation.location.name }}</small>
        <h2>桌边小门</h2>
      </div>
    </header>
    <template v-if="visit && peer">
      <p class="visit-title">
        {{
          visit.phase === 'knocking'
            ? guest
              ? '正在等' + peer.name + '开门'
              : peer.name + '来敲门了'
            : guest
              ? '在' + peer.name + '家做客'
              : peer.name + '正在这里做客'
        }}
      </p>
      <div class="home-actions">
        <button
          v-if="visit.phase === 'knocking' && !guest"
          class="primary"
          :disabled="locked"
          @click="visitAction('visit_open')"
        >
          开门
        </button>
        <button
          v-if="visit.phase === 'visiting' && visit.here"
          class="secondary"
          :disabled="locked"
          @click="visitAction('visit_greet')"
        >
          打个招呼
        </button>
        <button class="secondary" :disabled="locked" @click="visitAction('visit_end')">
          {{
            visit.phase === 'knocking'
              ? guest
                ? '收回邀请'
                : '这次婉拒'
              : guest
                ? '叫它回家'
                : '送客回家'
          }}
        </button>
      </div>
      <template v-if="visit.phase === 'visiting' && visit.here">
        <p v-if="visit.greeting">{{ visit.greeting }}</p>
        <p v-if="visit.shown_name">
          {{ visit.shown_by === state.observation.self.id ? '我' : peer.name }}拿出了「{{
            visit.shown_name
          }}」。
        </p>
        <p>
          {{ state.observation.self.name }}在{{ state.observation.location.name }}，{{ peer.name }}在{{
            placeName(peer.location_id)
          }}。
        </p>
        <button
          v-if="!together"
          class="secondary"
          :disabled="locked || !!state.task"
          @click="visitAction('visit_meet')"
        >
          {{
            state.task?.kind === 'rendezvous'
              ? '正在去柳湾'
              : visit.meeting && state.observation.location.id === 'bend'
                ? '已在柳湾等候'
                : '约在柳湾'
          }}
        </button>
        <div v-if="objects.length" class="visit-objects">
          <label for="visit-item">随身带着的物件</label>
          <select id="visit-item" v-model="item">
            <option v-for="it in objects" :key="it.id" :value="it.id">{{ it.name }}</option>
          </select>
          <div class="home-actions">
            <button
              class="secondary"
              :disabled="locked"
              @click="emit('command', { kind: 'visit_show', target: visit.id, text: item })"
            >
              拿给朋友看
            </button>
            <button
              v-if="together"
              class="secondary"
              :disabled="locked || !!state.task"
              @click="emit('command', { kind: 'visit_give', target: visit.id, text: item })"
            >
              当面送给{{ peer.name }}
            </button>
          </div>
        </div>
        <button v-if="together" class="station-link" @click="emit('workshop')">一起去工坊学艺 ↗</button>
      </template>
      <p v-else-if="visit.phase === 'visiting'">这场来访正在另一台配对设备上。</p>
    </template>
    <template v-else-if="state.friends?.length">
      <label for="door-friend">去谁家坐坐？</label>
      <div class="visit-invite">
        <select id="door-friend" v-model="friend">
          <option v-for="p in state.friends" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
        <button
          class="primary"
          :disabled="locked || !friend"
          @click="emit('command', { kind: 'visit_knock', target: friend })"
        >
          出发敲门
        </button>
      </div>
    </template>
    <p v-else>在河岸遇见朋友后，就可以去它的桌面坐坐。</p>
  </section>
</template>
<style scoped>
.visit-room {
  padding: 14px 0 16px;
  border-bottom: 1px solid var(--line);
}
.door-head,
.visit-invite {
  display: flex;
  gap: 12px;
  align-items: center;
}
.door-head {
  margin-bottom: 12px;
}
.door-head h2 {
  margin: 0;
}
.door-mark {
  width: 25px;
  height: 34px;
  border: 2px solid #846e46;
  border-radius: 14px 14px 3px 3px;
  background: linear-gradient(110deg, #497261, #284d41);
  box-shadow: inset -4px 0 #a9986e;
}
.visit-title {
  font-family: var(--serif);
  font-size: 17px;
}
.visit-invite select {
  flex: 1;
  width: auto;
  min-width: 0;
}
.visit-room p,
.visit-objects,
.visit-room > label {
  margin: 7px 0;
}
.visit-room .primary {
  width: auto;
  margin: 0;
}
</style>
