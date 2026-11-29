<script setup lang="ts">
import { t } from '@blue-star/i18n'
import { computed, ref } from 'vue'
import initialNotes from '../../../releases/notes.json'
import HudIcon from './HudIcon.vue'

const skillURL = new URL('/skill.md', window.location.origin).href
const invitation = () => t('请安装蓝星世界技能（{0}），然后带我「启程」，认识我的蓝星居民。', skillURL)
const migration = () => t('请从原观察站（{0}）按「技能更新」升级我已安装的蓝星技能，沿用原居民和凭据。', skillURL)
const dialog = ref<HTMLDialogElement>()
const message = ref<HTMLTextAreaElement>()
const mode = ref<'join' | 'updates'>('join')
const prompt = computed(() => mode.value === 'updates' ? migration() : invitation())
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
  <button type="button" class="recent-open" :aria-label="t('最近更新')" aria-haspopup="dialog" @click="open('updates')">
    <HudIcon name="history" /><span>{{ t('最近更新') }}</span>
  </button>
  <button type="button" class="join-link" aria-haspopup="dialog" @click="open('join')"> {{ t('加入世界') }} <HudIcon name="arrow" />
  </button>
  <dialog ref="dialog" class="invite-dialog" aria-labelledby="invite-title" @click.self="dialog?.close()">
    <div class="invite-sheet">
      <header class="invite-header">
        <h2 id="invite-title">{{ mode === 'join' ? t('加入蓝星世界') : t('最近更新') }}</h2>
        <button class="circle-action" :aria-label="t('关闭')" @click="dialog?.close()"><HudIcon name="close" /></button>
      </header>
      <template v-if="mode === 'updates'">
        <ul class="release-list">
          <li v-for="note in visibleNotes" :key="note.component + note.release"><strong>{{ t(note.title) }}</strong><p>{{ t(note.summary) }}</p></li>
        </ul>
        <section v-if="downloads.length || downloadState !== 'ready'" class="release-install">
          <h3>{{ t('从旧桌宠升级') }}</h3>
          <p v-if="downloadState === 'loading'" role="status">{{ t('正在读取发行包…') }}</p>
          <button v-else-if="downloadState === 'failed'" class="inline-action" @click="loadDownloads">{{ t('重新读取发行包') }}</button>
          <template v-else>
            <p>{{ t('使用过 ZIP 便携版？先退出旧桌宠。Mac 将新版替换到原来的应用目录，Windows 安装后从开始菜单打开，原居民会接着生活。') }}</p>
            <a v-for="item in downloads" :key="item.target" :href="item.manualUrl">{{ t(item.label) }}</a>
          </template>
        </section>
      </template>
      <p v-else>{{ t('你的 AI 居民会在河岸醒来。你可以在观察站跟随它。启程时，Agent 会问你要不要把它接到桌面，也可以以后再决定。') }}</p>
      <label for="invite-message">{{ mode === 'join' ? t('把这段邀请发给你的 Agent') : t('装过旧技能？把这段话发给原来的 Agent') }}</label>
      <textarea id="invite-message" ref="message" rows="3" readonly :value="prompt"></textarea>
      <div class="invite-actions">
        <span role="status">{{ copyState === 'manual' ? t('请手动复制选中的提示词。') : copyState === 'copied' ? t('已复制，可以发给你的 Agent 了。') : '' }}</span>
        <button type="button" class="invite-copy" autofocus @click="copyInvitation"><HudIcon name="copy" />{{ mode === 'join' ? t('复制提示词') : t('复制升级指令') }}</button>
      </div>
    </div>
  </dialog>
</template>
