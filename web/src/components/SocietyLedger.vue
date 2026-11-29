<script setup lang="ts">
import { eventNarrative } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import type { Snapshot, Survival } from '@blue-star/world-sdk'
import { actionGroup, actionLabel, goodLabels, stockEntries } from './survivalLabels'
import HudIcon from './HudIcon.vue'

const props = defineProps<{ world: Snapshot; survival: Survival }>()
const emit = defineEmits<{ inspectPlace: [id: string]; inspectResident: [id: string] }>()
function placeName(id: string) { return props.world.locations.find(site => site.id === id)?.name ?? id }
function person(id: string) { return props.world.residents.find(resident => resident.id === id)?.name ?? id }
function recentUse(site: string) {
  return props.world.events.filter(e => e.location_id === site && ['build', 'deposit', 'withdraw'].includes(e.type)).slice(-4).reverse()
}
function recentMemberActions(members: string[]) {
  return props.world.events.filter(e => members.includes(e.actor_id) && actionGroup(e) !== 'tribe').slice(-5).reverse()
}
</script>
<template>
  <section class="ledger-group" :aria-label="t('营地储藏')">
    <h3 class="ledger-heading">{{ t('营地') }} <span>{{ survival.camps.length }}</span></h3>
    <p v-if="!survival.camps.length" class="drawer-empty">{{ t('河岸还没有营地。第一份建材投入后，这里会记下施工进度。') }}</p>
    <article v-for="camp in survival.camps" :key="camp.location_id" class="ledger-entry">
      <div class="ledger-top"><h3>{{ t('{0}营地', placeName(camp.location_id)) }}</h3>
        <button class="ledger-locate" :aria-label="t('前往{0}营地', placeName(camp.location_id))" @click="emit('inspectPlace',camp.location_id)"><HudIcon name="pin"/></button>
      </div>
      <div class="camp-progress"><span>{{ camp.complete ? t('已建成') : t('共同营建中') }}</span><meter :aria-label="t('营地营建进度')" min="0" :max="camp.required" :value="camp.progress"></meter><small>{{ camp.progress }} / {{ camp.required }}</small></div>
      <template v-if="camp.complete">
        <h4>{{ t('公共储藏') }}</h4>
        <ul v-if="stockEntries(camp.stock).length" class="stock-list">
          <li v-for="[id,count] in stockEntries(camp.stock)" :key="id">{{goodLabels[id] ?? id}}<b>{{count}}</b></li>
        </ul>
        <p v-else class="ledger-note">{{ t('当前没有存货。') }}</p>
      </template>
      <details v-if="recentUse(camp.location_id).length" class="ledger-history">
        <summary>{{ t('最近营建与取用') }}</summary>
        <ol><li v-for="e in recentUse(camp.location_id)" :key="e.id"><small><template v-if="e.day">{{ t('第 {0} 天 ·', e.day) }} </template>{{actionLabel(e)}}</small><p>{{e.actor_name}} {{eventNarrative(e)}}</p></li></ol>
      </details>
    </article>
  </section>
  <section class="ledger-group" :aria-label="t('部落与居民约定')">
    <h3 class="ledger-heading">{{ t('部落') }} <span>{{survival.tribes.length}}</span></h3>
    <p v-if="!survival.tribes.length" class="drawer-empty">{{ t('居民还没有建立部落。') }}</p>
    <article v-for="tribe in survival.tribes" :key="tribe.id" class="ledger-entry">
      <div class="ledger-top"><h3>{{tribe.name}}</h3><button class="ledger-locate" :aria-label="t('查看{0}所在地', tribe.name)" @click="emit('inspectPlace',tribe.location_id)"><HudIcon name="pin"/></button></div>
      <p class="ledger-note">{{ t('{0} · {1} 创建', placeName(tribe.location_id), person(tribe.founder_id)) }}</p>
      <h4>{{ t('成员') }} <span>{{tribe.members.length}}</span></h4>
      <div v-if="tribe.members.length" class="member-list"><button v-for="id in tribe.members" :key="id" @click="emit('inspectResident',id)">{{person(id)}} ↗</button></div>
      <p v-else class="ledger-note">{{ t('当前没有成员。') }}</p>
      <h4>{{ t('居民约定') }}</h4>
      <p v-if="!tribe.agreements.length" class="ledger-note">{{ t('成员尚未提出约定。') }}</p>
      <div v-for="rule in tribe.agreements" :key="rule.id" class="pact" :class="{withdrawn:rule.withdrawn}">
        <small>{{ t('第 {0} 天 · {1} 提出', rule.created_day, person(rule.author_id)) }} <b v-if="rule.withdrawn">{{ t('已撤回') }}</b></small>
        <blockquote>{{rule.text}}</blockquote>
        <small>{{ rule.endorsements.length ? t('认同者 · {0}', rule.endorsements.map(person).join(t('、'))) : t('暂无认同记录') }}</small>
      </div>
      <details v-if="recentMemberActions(tribe.members).length" class="ledger-history">
        <summary>{{ t('查看成员近期行动') }}</summary>
        <ol><li v-for="e in recentMemberActions(tribe.members)" :key="e.id">
          <small><template v-if="e.day">{{ t('第 {0} 天 ·', e.day) }} </template>{{placeName(e.location_id)}} · {{actionLabel(e)}}</small>
          <p>{{person(e.actor_id)}} {{eventNarrative(e)}}</p>
        </li></ol>
      </details>
    </article>
  </section>
</template>
