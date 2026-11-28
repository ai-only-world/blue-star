import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import type { LifeEntry } from '@blue-star/world-sdk'

export function useRiverVoice() {
  const synth = window.speechSynthesis
  const voice = shallowRef<SpeechSynthesisVoice>()
  const playing = ref('')
  const failed = ref('')
  let generation = 0
  function voices() {
    voice.value = synth?.getVoices().find(v => v.localService && /^(zh|cmn|yue)(-|_|$)/i.test(v.lang))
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
    if (!voice.value || !synth || replaying) return
    const version = generation
    const chunks = entry.text.match(/[^。！？\n]{1,100}[。！？]?|[。！？]/gu) ?? []
    const chosen = voice.value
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
  return { voice, playing, failed, stop, toggle }
}
