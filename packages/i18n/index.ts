import { ref, watchEffect } from 'vue'
import { translate, type Language } from './messages'

const preference = 'blue-star.language'
function preferredLanguage(): Language {
  try {
    const saved = localStorage.getItem(preference)
    if (saved === 'en' || saved === 'zh-CN') return saved
  } catch { /* Storage may be disabled in private browsing. */ }
  return /^zh\b/i.test(navigator.language) ? 'zh-CN' : 'en'
}
export const language = ref<Language>(preferredLanguage())
export function toggleLanguage() {
  language.value = language.value === 'en' ? 'zh-CN' : 'en'
  try { localStorage.setItem(preference, language.value) } catch { /* Use the session preference. */ }
}
window.addEventListener('storage', event => {
  if (event.key === preference || event.key === null) language.value = preferredLanguage()
})

export function t(message: string, ...values: unknown[]) {
  return translate(language.value, message, ...values)
}

export function localizeDocument(title: string, description?: string) {
  watchEffect(() => {
    document.documentElement.lang = language.value
    document.title = t(title)
    if (description) document.querySelector('meta[name="description"]')?.setAttribute('content', t(description))
  })
}
