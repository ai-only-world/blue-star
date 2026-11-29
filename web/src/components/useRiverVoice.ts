import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import type { LifeEntry } from '@blue-star/world-sdk'
import { localVoice } from '@blue-star/i18n/voice'

export function useRiverVoice() {
  const synth = window.speechSynthesis
  const installed = shallowRef<SpeechSynthesisVoice[]>([])
  const voiceFor = (entry: LifeEntry) => localVoice(installed.value, entry.text)
  const playing = ref('')
  const failed = ref('')
  let generation = 0
  function voices() {
    installed.value = synth?.getVoices() ?? []
  }
  function stop() {
    generation++
    if (playing.value) synth?.cancel()
    playing.value = ''
    failed.value = ''
  }
  function toggle(entry: LifeEntry) {
    const replaying = playing.value === entry.id
    stop()
    const voice = voiceFor(entry)
    if (!voice || !synth || replaying) return
    const chosen = voice
    const version = generation
    const chunks = entry.text.match(/[^。！？\n]{1,100}[。！？]?|[。！？]/gu) ?? []
    let index = 0
    playing.value = entry.id
    function next() {
      if (version !== generation) return
      if (index >= chunks.length) { playing.value = ''; return }
      const line = new SpeechSynthesisUtterance(chunks[index++])
      line.voice = chosen
      line.lang = chosen.lang
      line.onend = next
      line.onerror = () => {
        if (version === generation) { playing.value = ''; failed.value = entry.id }
      }
      synth.speak(line)
    }
    next()
  }
  onMounted(() => { voices(); synth?.addEventListener('voiceschanged', voices) })
  onBeforeUnmount(() => { stop(); synth?.removeEventListener('voiceschanged', voices) })
  return { voiceFor, playing, failed, stop, toggle }
}
