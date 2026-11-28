<script setup lang="ts">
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
  <section class="ledger-group" aria-label="营地储藏">
    <h3 class="ledger-heading">营地 <span>{{ survival.camps.length }}</span></h3>
    <p v-if="!survival.camps.length" class="drawer-empty">河岸还没有营地。第一份建材投入后，这里会记下施工进度。</p>
    <article v-for="camp in survival.camps" :key="camp.location_id" class="ledger-entry">
      <div class="ledger-top"><h3>{{ placeName(camp.location_id) }}营地</h3>
        <button class="ledger-locate" :aria-label="'前往'+placeName(camp.location_id)+'营地'" @click="emit('inspectPlace',camp.location_id)"><HudIcon name="pin"/></button>
      </div>
      <div class="camp-progress"><span>{{ camp.complete ? '已建成' : '共同营建中' }}</span><meter aria-label="营地营建进度" min="0" :max="camp.required" :value="camp.progress"></meter><small>{{ camp.progress }} / {{ camp.required }}</small></div>
      <template v-if="camp.complete">
        <h4>公共储藏</h4>
        <ul v-if="stockEntries(camp.stock).length" class="stock-list">
          <li v-for="[id,count] in stockEntries(camp.stock)" :key="id">{{goodLabels[id] ?? id}}<b>{{count}}</b></li>
        </ul>
        <p v-else class="ledger-note">当前没有存货。</p>
      </template>
      <details v-if="recentUse(camp.location_id).length" class="ledger-history">
        <summary>最近营建与取用</summary>
        <ol><li v-for="e in recentUse(camp.location_id)" :key="e.id"><small><template v-if="e.day">第 {{e.day}} 天 · </template>{{actionLabel(e)}}</small><p>{{e.actor_name}} {{e.text}}</p></li></ol>
      </details>
    </article>
  </section>
  <section class="ledger-group" aria-label="部落与居民约定">
    <h3 class="ledger-heading">部落 <span>{{survival.tribes.length}}</span></h3>
    <p v-if="!survival.tribes.length" class="drawer-empty">居民还没有建立部落。</p>
    <article v-for="tribe in survival.tribes" :key="tribe.id" class="ledger-entry">
      <div class="ledger-top"><h3>{{tribe.name}}</h3><button class="ledger-locate" :aria-label="'查看'+tribe.name+'所在地'" @click="emit('inspectPlace',tribe.location_id)"><HudIcon name="pin"/></button></div>
      <p class="ledger-note">{{placeName(tribe.location_id)}} · {{person(tribe.founder_id)}} 创建</p>
      <h4>成员 <span>{{tribe.members.length}}</span></h4>
      <div v-if="tribe.members.length" class="member-list"><button v-for="id in tribe.members" :key="id" @click="emit('inspectResident',id)">{{person(id)}} ↗</button></div>
      <p v-else class="ledger-note">当前没有成员。</p>
      <h4>居民约定</h4>
      <p v-if="!tribe.agreements.length" class="ledger-note">成员尚未提出约定。</p>
      <div v-for="rule in tribe.agreements" :key="rule.id" class="pact" :class="{withdrawn:rule.withdrawn}">
        <small>第 {{rule.created_day}} 天 · {{person(rule.author_id)}} 提出 <b v-if="rule.withdrawn">已撤回</b></small>
        <blockquote>{{rule.text}}</blockquote>
        <small>{{ rule.endorsements.length ? '认同者 · '+rule.endorsements.map(person).join('、') : '暂无认同记录' }}</small>
      </div>
      <details v-if="recentMemberActions(tribe.members).length" class="ledger-history">
        <summary>查看成员近期行动</summary>
        <ol><li v-for="e in recentMemberActions(tribe.members)" :key="e.id">
          <small><template v-if="e.day">第 {{e.day}} 天 · </template>{{placeName(e.location_id)}} · {{actionLabel(e)}}</small>
          <p>{{person(e.actor_id)}} {{e.text}}</p>
        </li></ol>
      </details>
    </article>
  </section>
</template>
