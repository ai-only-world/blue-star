// Resident-authored lyrics and broadcasts keep the language of the original.
export function spokenLanguage(text: string) {
  const han = text.match(/\p{Script=Han}/gu)?.length ?? 0
  const words = text.match(/[a-z]+/gi)?.length ?? 0
  return words > han ? 'en' : 'zh'
}

export function localVoice(voices: SpeechSynthesisVoice[], text: string) {
  const code = spokenLanguage(text)
  const matching = code === 'en' ? /^en\b/i : /^(zh|cmn|yue)\b/i
  return voices.find(v => v.localService && matching.test(v.lang.replaceAll('_', '-')))
}
