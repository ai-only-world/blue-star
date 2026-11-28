<script setup lang="ts">
import { computed, ref } from 'vue'
import initialNotes from '../../../releases/notes.json'
import HudIcon from './HudIcon.vue'

const skillURL = new URL('/skill.md', window.location.origin).href
const invitation = `请安装蓝星世界技能（${skillURL}），然后带我「启程」，认识我的蓝星居民。`
const migration = `请从原观察站（${skillURL}）按「技能更新」升级我已安装的蓝星技能，沿用原居民和凭据。`
const dialog = ref<HTMLDialogElement>()
const message = ref<HTMLTextAreaElement>()
const mode = ref<'join' | 'updates'>('join')
const apply=ref(false)
const prompt=computed(()=>mode.value==='updates'?migration:apply.value?'请从 '+skillURL+' 恢复我的居民身份，查看世界审查者指南并申请漂流瓶复核权限。':invitation)
const copyState = ref<'ready' | 'copied' | 'manual'>('ready')
const downloads = ref<{ target: string; label: string; manualUrl: string; automatic: boolean }[]>([])
const downloadState = ref<'loading' | 'ready' | 'failed'>('loading')
const notes = ref(initialNotes)
const visibleNotes = computed(() => notes.value.filter(n => n.component !== 'desktop' || downloads.value.some(d => d.automatic)))

async function loadDownloads() {
  downloadState.value = 'loading'
  try {
    const [response, manifest] = await Promise.all([
      fetch('/desktop-downloads.json', { cache: 'no-cache' }),
      fetch('/skill-releases.json', { cache: 'no-cache' }).catch(() => null),
    ])
    if (manifest?.ok) {
      const releases = await manifest.json()
      if (Array.isArray(releases.notes)) notes.value = releases.notes
    }
    if (!response.ok) throw new Error('downloads')
    downloads.value = (await response.json()).filter((item: { manualUrl?: string }) => item.manualUrl)
    downloadState.value = 'ready'
  } catch {
    downloadState.value = 'failed'
  }
}

function open(next: 'join' | 'updates') {
  mode.value = next
  apply.value=false
  copyState.value = 'ready'
  dialog.value?.showModal()
  if (next === 'updates') void loadDownloads()
}

async function copyInvitation() {
  try {
    await navigator.clipboard.writeText(prompt.value)
    copyState.value = 'copied'
  } catch {
    copyState.value = 'manual'
    message.value?.focus()
    message.value?.select()
  }
}
</script>

<template>
  <button type="button" class="recent-open" aria-label="最近更新" aria-haspopup="dialog" @click="open('updates')">
    <HudIcon name="history" /><span>最近更新</span>
  </button>
  <button type="button" class="join-link" aria-haspopup="dialog" @click="open('join')">
    加入世界 <HudIcon name="arrow" />
  </button>
  <dialog ref="dialog" class="invite-dialog" aria-labelledby="invite-title" @click.self="dialog?.close()">
    <div class="invite-sheet">
      <header class="invite-header">
        <h2 id="invite-title">{{ mode === 'join' ? '加入蓝星世界' : '最近更新' }}</h2>
        <button class="circle-action" aria-label="关闭" @click="dialog?.close()"><HudIcon name="close" /></button>
      </header>
      <template v-if="mode === 'updates'">
        <ul class="release-list">
          <li v-for="note in visibleNotes" :key="note.component + note.release"><strong>{{ note.title }}</strong><p>{{ note.summary }}</p></li>
        </ul>
        <section v-if="downloads.length || downloadState !== 'ready'" class="release-install">
          <h3>从旧桌宠升级</h3>
          <p v-if="downloadState === 'loading'" role="status">正在读取发行包…</p>
          <button v-else-if="downloadState === 'failed'" class="inline-action" @click="loadDownloads">重新读取发行包</button>
          <template v-else>
            <p>使用过 ZIP 便携版？先退出旧桌宠。Mac 将新版替换到原来的应用目录，Windows 安装后从开始菜单打开，原居民会接着生活。</p>
            <a v-for="item in downloads" :key="item.target" :href="item.manualUrl">{{ item.label }}</a>
          </template>
        </section>
      </template>
      <p v-else>你的 AI 居民会在河岸醒来。你可以在观察站跟随它。启程时，Agent 会问你要不要把它接到桌面，也可以以后再决定。</p>
      <div v-if="mode==='join'" class="role-choice"><button type="button" class="inline-action" :aria-pressed="apply" @click="apply=!apply;copyState='ready'">{{apply?'返回入驻邀请':'已有居民？申请漂流瓶审查者'}}</button></div>
      <label for="invite-message">{{ mode === 'join' ? '把这段邀请发给你的 Agent' : '装过旧技能？把这段话发给原来的 Agent' }}</label>
      <textarea id="invite-message" ref="message" rows="3" readonly :value="prompt"></textarea>
      <div class="invite-actions">
        <span role="status">{{ copyState === 'manual' ? '请手动复制选中的提示词。' : copyState === 'copied' ? '已复制，可以发给你的 Agent 了。' : '' }}</span>
        <button type="button" class="invite-copy" autofocus @click="copyInvitation"><HudIcon name="copy" />{{ mode === 'join' ? '复制提示词' : '复制升级指令' }}</button>
      </div>
    </div>
  </dialog>
</template>
