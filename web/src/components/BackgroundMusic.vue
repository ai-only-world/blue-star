<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import morning from '../assets/music/river-morning.mp3'
import afternoon from '../assets/music/camp-afternoon.mp3'
import night from '../assets/music/blue-hour.mp3'
import HudIcon from './HudIcon.vue'

const tracks = [
  { title: '河谷清晨', src: morning },
  { title: '营地午后', src: afternoon },
  { title: '蓝星夜色', src: night },
]
const props = defineProps<{ narrating: boolean }>()
const audio = ref<HTMLAudioElement>()
const index = ref(0)
const track = computed(() => tracks[index.value])
const started = ref(false)
const playing = ref(false)
const failed = ref(false)
const action = computed(() => failed.value ? '重试播放背景音乐' : playing.value ? '暂停背景音乐' : '播放背景音乐')
const level = computed(() => props.narrating ? .10 : .48)
let context: AudioContext | undefined
let gain: GainNode | undefined
let attempt = 0

function prepareOutput(media: HTMLAudioElement) {
  if (!window.AudioContext) {
    media.volume = level.value
    return
  }
  if (!context) {
    context = new AudioContext()
    gain = context.createGain()
    gain.gain.value = level.value
    context.createMediaElementSource(media).connect(gain).connect(context.destination)
  }
  if (context.state !== 'running') return context.resume()
}

watch(level, value => {
  if (gain && context) {
    gain.gain.setTargetAtTime(value, context.currentTime, props.narrating ? .06 : .22)
  } else if (audio.value && !window.AudioContext) {
    audio.value.volume = value
  }
})

function playbackFailed() {
  audio.value?.pause()
  playing.value = false
  failed.value = true
}

async function play() {
  const media = audio.value!
  const currentAttempt = ++attempt
  started.value = true
  failed.value = false
  if (!media.hasAttribute('src') || media.error) media.src = track.value.src
  try {
    // Start both outputs in the user gesture, including on mobile Safari.
    await Promise.all([prepareOutput(media), media.play()])
  } catch {
    if (currentAttempt === attempt) playbackFailed()
  }
}

function toggle() {
  const media = audio.value!
  if (media.paused) void play()
  else {
    attempt++
    media.pause()
  }
}

function nextTrack(autoplay = !audio.value!.paused) {
  attempt++
  index.value = (index.value + 1) % tracks.length
  failed.value = false
  audio.value!.src = track.value.src
  if (autoplay) void play()
}

function syncPlaying() {
  playing.value = !audio.value!.paused
}

onBeforeUnmount(() => {
  attempt++
  const media = audio.value!
  media.pause()
  media.removeAttribute('src')
  media.load()
  void context?.close()
})
</script>

<template>
  <div class="world-music" role="group" aria-label="背景音乐">
    <audio ref="audio" preload="none" @play="syncPlaying" @pause="syncPlaying"
      @ended="nextTrack(true)" @error="audio?.error && playbackFailed()" />
    <button class="music-toggle" :aria-label="action + ' · ' + track.title" :title="action + ' · ' + track.title"
      :class="{ 'is-playing': playing }" @click="toggle">
      <HudIcon :name="playing ? 'pause' : started ? 'play' : 'music'" />
      <span>{{ failed ? '重试播放' : started ? track.title : '背景音乐' }}</span>
    </button>
    <button v-if="started" class="music-next" aria-label="下一首背景音乐" title="下一首背景音乐" @click="nextTrack()">
      <HudIcon name="next" />
    </button>
    <span v-if="failed" class="sr-only" role="status">音乐暂时无法播放，可以重试或切到下一首。</span>
  </div>
</template>

<style scoped>
.world-music {
  display:inline-flex; align-items:center; justify-self:start;
  border:1px solid #efe6cd48; border-radius:4px; background:#1b3027b3;
  color:var(--ivory); backdrop-filter:blur(8px); text-shadow:none;
}
.world-music button { display:inline-flex; align-items:center; justify-content:center; min-height:34px; border-radius:3px; }
.music-toggle { gap:7px; padding:0 10px; font-size:12px; white-space:nowrap; }
.music-toggle .hud-icon { width:15px; height:15px; color:#ebd3a4; }
.music-toggle.is-playing .hud-icon { color:var(--amber); }
.music-next { position:relative; width:34px; }
.music-next::before { content:''; position:absolute; left:0; height:13px; border-left:1px solid var(--line); }
.music-next .hud-icon { width:14px; height:14px; }
@media (hover:hover) { .world-music button:hover { background:#c8d5bd26; } }
@media (pointer:coarse) {
  .world-music button { min-height:42px; }
  .music-next { width:42px; }
}
</style>
