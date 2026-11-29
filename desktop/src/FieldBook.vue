<script setup lang="ts">
import { localizedEntry, journalText, worldTerm, itemTitle, eventNarrative } from '@blue-star/i18n/world'
import { t, language, toggleLanguage } from '@blue-star/i18n'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import type { PetInstruction, Resident } from '@blue-star/world-sdk'
import {useBottleBook} from './bottleBook'
import Bottles from './Bottles.vue'
import VisitRoom from './VisitRoom.vue'
import MemoryShelf from './MemoryShelf.vue'
import RiverLife from './RiverLife.vue'
import KeepsakeMark from './KeepsakeMark.vue'
import type { DesktopView } from './bridge'
import { activity, coats, goods, itemName } from './petLabels'

const props = defineProps<{ view: DesktopView }>()
const api = window.pet
const releaseNotice = ref<string | null>(null)
let offReleaseNotes: (() => void) | undefined
onMounted(() => { offReleaseNotes = api.releaseNotes(note => { releaseNotice.value = note }) })
onUnmounted(() => offReleaseNotes?.())
const page = ref<'home' | 'river' | 'bag' | 'journal' | 'bottles' | 'settings'>('home')
const riverGroup = ref('')
function openRiver(group: string) { riverGroup.value = group; page.value = 'river' }
const tabs = [
  { id: 'home', get text() { return t('小窝') } },
  { id: 'river', get text() { return t('河岸') } },
  { id: 'bag', get text() { return t('背包') } },
  { id: 'journal', get text() { return t('足迹') } },
  { id: 'bottles', get text() { return t('漂流瓶') } },
] as const
const invite = ref(''),
  issued = ref(''),
  feedback = ref(''),
  busy = ref(false)
const unlinking = ref(false),
  order = ref(''),
  writing = ref(false)
const selection = ref(''),
  recipient = ref('')
const modelURL = ref(''),
  modelName = ref(''),
  modelKey = ref('')
const s = computed(() => props.view.state)
const o = computed(() => s.value?.observation)
const deceased = computed(() => o.value?.survival.bodies[0]?.vital?.status === 'deceased')
const visibleTabs = computed(() => deceased.value ? [] : tabs.filter(tab => tab.id !== 'river' || o.value?.life))
const bottleIdentity=computed(()=>o.value&&props.view.paired?(props.view.world??'')+'|'+o.value.self.id:'')
const {book:bottleBook,problem:bottleProblem,unread:bottleUnread,refresh:refreshBottles}=useBottleBook(bottleIdentity,computed(()=>page.value==='bottles'))
const bag = computed(() => [
  ...(o.value?.inventory ?? []).map((item) => ({ ...item, name: itemTitle(item), count: 1 })),
  ...Object.entries(o.value?.survival.packs[0]?.goods ?? {})
    .filter(([, quantity]) => quantity > 0)
    .map(([id, count]) => ({ id, name: goods[id] ?? id, count })),
])
const peers = computed(() => {
  const all = new Map<string, Resident>(Object.entries(s.value?.contacts ?? {}))
  for (const peer of o.value?.nearby ?? []) all.set(peer.id, peer)
  return [...all.values()]
})
const last = computed(() => s.value?.journal.at(-1))
const entries = computed(() => [...(s.value?.journal ?? [])].reverse())
const status = computed(() => (props.view.offline ? t('等待重连') : s.value ? activity(s.value) : t('正在同步')))
const body = computed(() => o.value?.survival.bodies[0])
const inheritances = computed(() => o.value?.life?.entries.filter(e => e.kind === 'inheritance').map(localizedEntry) ?? [])
const highlightKey = computed(() => (props.view.world ?? '')+'|'+(o.value?.self.id ?? ''))
const lastRead = ref(0)
watch(highlightKey,key=>{lastRead.value = Number(localStorage.getItem('highlights:'+key) ?? 0)}, {immediate:true})
const missed = computed(() => (s.value?.highlights ?? []).filter(e=>e.id>lastRead.value))
function markRead() {
  lastRead.value = Math.max(lastRead.value,...missed.value.map(e=>e.id))
  localStorage.setItem('highlights:'+highlightKey.value,String(lastRead.value))
}
const taskDetail = computed(() => {
  const task = s.value?.task
  if (!task) return ''
  if(task.kind==='rendezvous')return t('沿河前往柳湾与朋友见面。')
  if(task.kind==='bottle_send')return t('正在准备从这段河岸放流。')
  if(task.kind==='bottle_find')return t('留意沿途搁浅的瓶子。')
  if (task.text) return task.text
  if (task.kind === 'gift')
    return (
      t('把{0}交给{1}', itemName(task.item!, s.value!), (peers.value.find((p) => p.id === task.recipient)?.name ?? task.recipient))
    )
  return task.found_at
    ? t('在{0}挑好了纪念品，正在回来。', worldTerm(task.found_at))
    : t('去别的河段挑件喜欢的东西，再回到出发的地方。')
})
watch(
  [() => props.view.model.url, () => props.view.model.name],
  ([url, name]) => {
    modelURL.value = url
    modelName.value = name
  },
  { immediate: true },
)
watch(
  bag,
  (list) => {
    if (!list.some((i) => i.id === selection.value)) selection.value = list[0]?.id ?? ''
  },
  { immediate: true },
)
watch(
  peers,
  (list) => {
    if (!list.some((i) => i.id === recipient.value)) recipient.value = list[0]?.id ?? ''
  },
  { immediate: true },
)
watch(page, () => {
  feedback.value = ''
  issued.value = ''
  unlinking.value = false
})
watch(
  () => props.view.paired,
  (paired) => {
    if (paired) {
      invite.value = ''
      page.value = 'home'
    }
  },
)
const taskNames: Record<string, string> = {
  get move() { return t('沿河前行') },
  get take() { return t('拾得物件') },
  get gather() { return t('采集') },
  get return() { return t('带回小窝') },
  get task() { return t('收到委托') },
  get delivered() { return t('礼物送达') },
  get memory() { return t('私人记忆') },
  get cancel() { return t('收起委托') },
  get received() { return t('收到礼物') },
  get heard() { return t('河岸来信') },
  get eat() { return t('进食') },
  get say() { return t('相遇交谈') },
  get rest() { return t('歇歇脚') },
}
async function run(fn: () => Promise<unknown>, success = '') {
  if (busy.value) return
  busy.value = true
  feedback.value = ''
  try {
    await fn()
    feedback.value = success
  } catch (e) {
    feedback.value = (e instanceof Error ? e.message : t('操作失败，请重试。')).replace(
      /^Error invoking remote method '[^']+': (?:Error: )?/,
      '',
    )
  } finally {
    busy.value = false
  }
}
function send(c: PetInstruction) {
  return run(() => api.command(c))
}
function saveModel() {
  void run(async () => {
    await api.model({ url: modelURL.value, name: modelName.value, key: modelKey.value || undefined })
    modelKey.value = ''
  }, t('模型设置已保存。'))
}
function assign() {
  const text = order.value.trim()
  if (text)
    void run(async () => {
      await api.command({ kind: 'errand', text })
      order.value = ''
      writing.value = false
    })
}
</script>
<template>
  <main class="fieldbook">
    <header class="masthead">
      <span class="brand-seal" aria-hidden="true">✦</span
      ><span>{{ t('蓝星') }}<span class="mast-dot"> / </span>{{ t('居民手记') }}</span>
      <button class="text-btn language-switch" :lang="language === 'en' ? 'zh-CN' : 'en'" @click="toggleLanguage">{{ language === 'en' ? '中文' : 'English' }}</button>
      <button
        v-if="view.paired"
        class="text-btn settings-btn"
        @click="page = page === 'settings' ? 'home' : 'settings'"
      >
        {{ page === 'settings' ? t('返回小窝') : t('设置') }}
      </button>
    </header>

    <p v-if="releaseNotice" class="release-note" role="status">{{ t(releaseNotice) }}</p>

    <div v-if="!view.paired" class="pair-page">
      <div class="pair-art"><span class="portrait wave"></span></div>
      <h1>{{ t('接居民回家') }}</h1>
        <p>{{ t('对你的 Agent 说「把居民接到桌面」，它会自动配对。换电脑时，也可以粘贴原设备的邀请。') }}</p>
      <form @submit.prevent="run(() => api.pair(invite.trim()))">
        <label for="invite">{{ t('配对邀请') }}</label>
        <textarea
          id="invite"
          v-model="invite"
          rows="2"
          placeholder="bluestar-pet://pair…"
          required
          spellcheck="false"
        ></textarea>
        <button class="primary" :disabled="busy || !invite.trim()">
          {{ busy ? t('正在接回…') : t('接到桌面') }}
        </button>
      </form>
    </div>

    <template v-else>
      <nav v-if="page !== 'settings' && visibleTabs.length" class="tabs" :aria-label="t('居民手记')">
        <button
          v-for="tab in visibleTabs"
          :key="tab.id"
          :aria-current="page === tab.id ? 'page' : undefined"
          @click="riverGroup='';page = tab.id"
        >
          {{ tab.text }}<small v-if="tab.id==='bottles'&&bottleUnread" :aria-label="t('漂流瓶有新动静')"> · {{bottleUnread}}</small>
        </button>
      </nav>
      <div class="pages">
        <template v-if="page === 'settings'">
          <h1>{{ t('小窝设置') }}</h1>
          <fieldset v-if="!deceased">
            <legend>{{ t('毛色') }}</legend>
            <div class="choices">
              <button
                v-for="coat in coats"
                :key="coat.id"
                :class="['coat-choice', coat.id]"
                :aria-pressed="s?.coat === coat.id"
                :disabled="busy || !s"
                @click="send({ kind: 'coat', target: coat.id })"
              >
                <i></i>{{ coat.name }}
              </button>
            </div>
          </fieldset>
          <fieldset>
            <legend>{{ t('另一台电脑') }}</legend>
            <p>{{ t('在另一台桌宠中打开邀请，可接续同一位居民的背包、记忆和委托。') }}</p>
            <button
              class="secondary"
              :disabled="busy"
              @click="run(async () => {
                  issued = await api.invite()
                  await api.copy(issued)
                }, t('邀请已复制，五分钟内有效。'))"
            > {{ t('复制配对邀请') }} </button>
            <input
              v-if="issued"
              class="issued"
              :aria-label="t('新设备配对邀请')"
              :value="issued"
              readonly
              @focus="($event.target as HTMLInputElement).select()"
            />
          </fieldset>
          <details v-if="!deceased">
            <summary>{{ t('自由委托的模型') }}</summary>
            <p>{{ t('保存后，这台电脑会将委托、近期记忆和居民感知发送给指定的模型服务。寻宝与送礼可直接运行。') }}</p>
            <form @submit.prevent="saveModel">
              <label for="model-url">{{ t('服务地址') }}</label
              ><input id="model-url" v-model="modelURL" placeholder="http://127.0.0.1:11434/v1" />
              <label for="model-name">{{ t('模型名称') }}</label
              ><input id="model-name" v-model="modelName" :placeholder="t('服务中已加载的模型')" />
              <label for="model-key">{{ t('密钥（可选）') }}</label
              ><input
                id="model-key"
                v-model="modelKey"
                type="password"
                autocomplete="off"
                :placeholder="view.model.hasKey ? t('已保存，留空沿用') : ''"
              />
              <button class="secondary" :disabled="busy">{{ t('保存模型设置') }}</button>
            </form>
          </details>
          <fieldset>
            <legend>{{ t('本机连接') }}</legend>
            <p class="world-url">{{ view.world }}</p>
            <button v-if="!unlinking" class="text-btn" @click="unlinking = true">{{ t('解除本机配对') }}</button>
            <div v-else>
              <p>{{ t('解除后可连接另一位居民。当前居民保留在蓝星。') }}</p>
              <button class="secondary" :disabled="busy" @click="run(() => api.releaseDevice())"> {{ t('确认解除') }} </button>
              <button class="text-btn" @click="unlinking = false">{{ t('取消') }}</button>
            </div>
          </fieldset>
        </template>
        <template v-else-if="!s"
          ><p>{{ t('正在寻找{0}…', view.name) }}</p>
          <button class="secondary" @click="run(() => api.refresh())">{{ t('重新连接') }}</button></template
        >
        <MemoryShelf v-else-if="deceased" :id="s.observation.self.id" :memorial="view.memorial" :locked="busy || !!view.offline"
          @remember="i => run(()=>api.remember(i))" @successor="run(()=>api.successor())"/>
        <template v-else-if="page === 'home'">
          <section class="resident-card" :class="'coat-' + s.coat">
            <div class="resident-copy">
              <div class="date">{{ t('第 {0} 天 · {1}', o?.survival.clock.day, worldTerm(o?.location.name ?? '')) }}</div>
              <h1>{{ o?.self.name }}</h1>
              <p class="current-activity"><i></i>{{ status }}</p>
            </div>
            <span class="portrait" :class="{ carrying: /stone|pebble/.test(s.task?.item ?? '') }"></span>
          </section>
          <div v-if="body" class="body-line">
            <span
              v-for="[label, value] in [
                [t('饥饿'), body.hunger],
                [t('口渴'), body.thirst],
                [t('体力'), body.energy],
              ]"
              :key="label"
            >
              {{ label }} <b>{{ value }}</b
              ><i><em :style="{ width: value + '%' }"></em></i
            ></span>
          </div>
          <section v-if="body?.vital" class="care-card" role="status">
            <h2>{{ t('需要照料') }}</h2><p>{{ t('还可应对 {0} 个回合。两项饥渴指标都降到 90 以下就能脱险。', 6-body.vital.rounds) }}</p>
            <div class="home-actions"><button v-if="body.thirst >= 90" class="secondary" :disabled="busy" @click="run(()=>api.lifeAction({type:'drink'}))">{{ t('喝口水') }}</button>
            <button v-for="food in (['berries','meat'] as const).filter(f => s!.observation.survival.packs[0].goods[f]>0)" :key="food" class="secondary" :disabled="busy" @click="send({kind:'feed',target:food})">{{ t('喂一份{0}', goods[food]) }}</button>
            <button class="secondary" :disabled="busy" @click="run(()=>api.lifeAction({type:'vital_help'}))">{{ t('向伙伴求助') }}</button></div>
          </section>
          <button v-if="o?.life?.choices.some(c=>['vital_water','vital_berries','vital_meat'].includes(c.type))" class="station-link" @click="openRiver('vital')">{{ t('去照顾身边的伙伴 ↗') }}</button>
          <section v-for="heirloom in inheritances" :key="heirloom.id" class="last-entry">
            <small>{{ t('留给你的信物') }}</small>
            <h2>{{ heirloom.title }}</h2>
            <p>{{ heirloom.text }}</p>
            <button class="station-link" @click="openRiver('legacy')">{{ t('查看这份托付 ↗') }}</button>
          </section>
          <VisitRoom v-if="s.friends || s.visit || o?.life?.choices.some(c=>c.type==='legacy_words')" :state="s" :locked="!!(busy || view.offline || view.confirming)" @command="send" @workshop="openRiver('work')"/>
          <section class="plans">
            <h2>{{ s.task ? t('进行中的委托') : t('一起做点什么') }}</h2>
            <p v-if="s.task" class="task-text">{{ taskDetail }}</p>
            <button
              v-if="!s.task"
              class="primary"
              :disabled="busy || view.offline"
              @click="send({ kind: 'outing' })"
            > {{ t('去河边，带件纪念品回来') }} <span>↗</span>
            </button>
            <div class="home-actions">
              <button
                v-if="s.task || s.mode === 'roam'"
                class="secondary"
                :disabled="busy"
                @click="send({ kind: 'stay' })"
              > {{ t('留下陪我') }} </button>
              <button v-else class="secondary" :disabled="busy" @click="send({ kind: 'roam' })"> {{ t('自己去逛逛') }} </button>
              <button v-if="!s.task" class="secondary" @click="writing = !writing">{{ t('写份委托') }}</button>
              <button v-else class="secondary" @click="page = 'journal'">{{ t('查看足迹') }}</button>
            </div>
            <form v-if="writing && !s.task" class="order-form" @submit.prevent="assign">
              <label for="order">{{ t('想让{0}做什么？', o?.self.name) }}</label
              ><textarea id="order" v-model="order" maxlength="300" rows="2"></textarea>
              <p v-if="!view.model.name">{{ t('这份委托可由 Codex 接手，或在设置中连接模型。') }}</p>
              <button class="secondary" :disabled="busy || !order.trim()">{{ t('交给它') }}</button>
            </form>
          </section>
          <div v-if="s.display" class="shelf">
            <KeepsakeMark :item="s.display" />
            <div>
              <small>{{ t('小窝陈列') }}</small><strong>{{ itemName(s.display, s) }}</strong>
            </div>
          </div>
          <section v-if="missed.length" class="last-entry">
            <small>{{ t('上次看过以后') }}</small>
            <button v-for="e in missed" :key="e.id" class="news-entry" @click="run(()=>api.openRecord('event',String(e.id)))">{{ t('第 {0} 天 · {1}{2} ↗', e.day, e.actor_name, eventNarrative(e)) }}</button>
            <button class="text-btn" @click="markRead">{{ t('已读') }}</button>
          </section>
          <button v-for="past in view.previous" :key="past.id" class="station-link" @click="run(()=>api.openRecord('resident',past.id))">{{ t('翻阅{0}的纪念册 ↗', past.name) }}</button>
          <div v-if="last" class="last-entry">
            <small>{{ t('最近的足迹') }}</small>
            <p>{{ journalText(last) }}</p>
          </div>
          <button v-if="bottleUnread" class="station-link" @click="page='bottles'">{{ t('漂流瓶有 {0} 条新动静 ↗', bottleUnread) }}</button>
          <button class="station-link" @click="run(() => api.openStation())"> {{ t('在观察站看{0} ↗', o?.self.name) }} </button>
        </template>
        <RiverLife
          v-else-if="page === 'river'"
          :key="bottleIdentity"
          :initial-group="riverGroup"
          :state="s"
          :offline="view.offline"
          :confirming="view.confirming"
          :receipt="view.lifeReceipt"
        />
        <Bottles v-else-if="page==='bottles' && s" :state="s" :book="bottleBook" :problem="bottleProblem" :refresh="refreshBottles"/>
        <template v-else-if="page === 'bag'">
          <h1>{{ t('随身背包') }}</h1>
          <p v-if="!bag.length" class="empty-note">{{ t('背包还是空的。去河边走一趟，带件东西回来。') }}</p>
          <div v-else>
            <div class="inventory">
              <button
                v-for="entry in bag"
                :key="entry.id"
                :aria-pressed="selection === entry.id"
                @click="selection = entry.id"
              >
                <span>{{ entry.name }}</span
                ><small>× {{ entry.count }}</small
                ><span v-if="s.display === entry.id" class="on-shelf">{{ t('陈列中') }}</span>
              </button>
            </div>
            <div class="home-actions">
              <button
                class="secondary"
                :disabled="busy"
                @click="send({ kind: 'display', target: s.display === selection ? '' : selection })"
              >
                {{ s.display === selection ? t('收起陈列') : t('摆进小窝') }}
              </button>
              <button
                v-if="selection === 'berries' || selection === 'meat'"
                class="primary"
                :disabled="busy"
                @click="send({ kind: 'feed', target: selection })"
              > {{ t('喂它一份') }} </button>
            </div>
            <button v-if="o?.inventory.some(i=>i.id===selection)" class="station-link" @click="run(()=>api.openRecord('item',selection))">{{ t('查看来历与师承 ↗') }}</button>
            <button v-if="o?.life?.choices.some(c=>c.type==='legacy_seal' && c.target?.endsWith('/'+selection))" class="station-link" @click="openRiver('legacy')">{{ t('托付一件身后信物 ↗') }}</button>
            <details v-if="s.keepsakes?.[selection]" :key="selection" class="item-story">
              <summary>{{ t('问问它，这件东西怎么来的？') }}</summary>
              <small>{{ t('第 {0} 天', s.keepsakes[selection].day) }}</small>
              <p>{{ journalText(s.keepsakes[selection]) }}</p>
            </details>
            <fieldset>
              <legend>{{ t('送给伙伴') }}</legend>
              <template v-if="peers.length"
                ><label for="recipient">{{ t('收礼人') }}</label
                ><select id="recipient" v-model="recipient">
                  <option v-for="peer in peers" :key="peer.id" :value="peer.id">{{ peer.name }}</option>
                </select>
                <button
                  class="secondary"
                  :disabled="busy || !!s.task"
                  @click="send({ kind: 'gift', target: selection, recipient })"
                > {{ t('下次见面时送出') }} </button>
                <p v-if="s.task">{{ t('先完成手里的委托，就可以去送礼。') }}</p>
              </template>
              <p v-else>{{ t('沿河遇见伙伴后，就能给它准备礼物。') }}</p>
            </fieldset>
          </div>
        </template>
        <template v-else
          ><h1>{{ t('河岸足迹') }}</h1>
          <p v-if="!entries.length" class="empty-note">{{ t('第一趟旅程会记录在这里。') }}</p>
          <ol class="journal">
            <li v-for="(entry, i) in entries" :key="entries.length - i">
              <small>{{ t('第 {0} 天 · {1}', entry.day, taskNames[entry.kind] ?? t('河岸生活')) }}</small>
              <p>{{ journalText(entry) }}</p>
            </li>
          </ol>
        </template>
      </div>
    </template>
    <div v-if="feedback || view.error" class="notice" role="status">{{ t(feedback || view.error || '') }}</div>
  </main>
</template>

<style scoped>
.care-card { margin-top:12px; padding:11px; background:#f1e4cf; border-left:3px solid #976d45; } .news-entry { display:block; padding:6px 0; text-align:left; border:0; background:none; color:var(--teal); font-size:13px; }
</style>
