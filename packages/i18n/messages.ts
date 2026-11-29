import errors from './errors-en.json'
import english from './en.json'

export type Language = 'zh-CN' | 'en'
const messages: Record<string, string> = { ...english, ...errors }

export function translate(language: Language, message: string, ...values: unknown[]) {
  const text = language === 'en' && Object.hasOwn(messages, message) ? messages[message] : message
  return values.length ? text.replace(/\{(\d+)\}/g, (_, i) => String(values[i] ?? '')) : text
}
