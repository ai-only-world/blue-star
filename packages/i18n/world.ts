// The service persists narrated events and serves older worlds as text. Match only
// known system messages. Personal speech, interviews and creative writing stay verbatim.
import catalog from './world-en.json'
import terms from './terms-en.json'
import { language, t } from './index'

type Section = keyof typeof catalog
const vocabulary: Record<string, string> = terms
export function worldTerm(name: string) {
  return language.value === 'en' && Object.hasOwn(vocabulary, name) ? vocabulary[name] : name
}

export function localizedPlace<P extends { name: string; description: string }>(place: P): P {
  return { ...place, name: worldTerm(place.name), description: t(place.description) }
}

const builtInItems = new Set(['spring-stone', 'shoal-branch', 'shoal-pebble', 'bend-twig', 'reeds-stalk', 'mouth-shell'])
export function itemTitle(item: { id: string; name: string }) {
  return builtInItems.has(item.id) ? worldTerm(item.name) : item.name
}

function patterns(section: Section) {
  return Object.entries(catalog[section])
    .filter(([source]) => source.includes('{0}'))
    .sort(([a], [b]) => b.length - a.length)
    .map(([source, translation]) => ({ parts: source.split(/\{\d+\}/), translation }))
}
const templates = { choice: patterns('choice'), event: patterns('event'), record: patterns('record'), sample: patterns('sample') }

// Match literal separators in order. Captured names and quotations are inserted
// verbatim, except slots explicitly marked as world terms or destination options.
export function worldMessage(section: Section, text: string) {
  if (language.value !== 'en') return text
  const exact: Record<string, string> = catalog[section]
  if (Object.hasOwn(exact, text)) return exact[text]
  for (const { parts, translation } of templates[section]) {
    if (!text.startsWith(parts[0]) || !text.endsWith(parts[parts.length - 1])) continue
    let start = parts[0].length
    const args: string[] = []
    for (let i = 1; i < parts.length; i++) {
      const end = i === parts.length - 1 ? text.length - parts[i].length : text.indexOf(parts[i], start)
      if (end < start) break
      args.push(text.slice(start, end))
      start = end + parts[i].length
    }
    if (args.length !== parts.length - 1) continue
    return translation.replace(/\{(\d+)(?::(term|options))?\}/g, (_, i, kind) => {
      const value = args[i]
      if (kind === 'term') return worldTerm(value)
      if (kind === 'options') return value.split('、').map(option => {
        const [name, id] = option.split(' ')
        return worldTerm(name) + ' (' + id + ')'
      }).join(', ')
      return value
    })
  }
  return text
}

export function eventNarrative(event: { type: string; text: string }) {
  if (/^(say$|legacy_words$|story_|rumor_|song_|radio_)/.test(event.type)) return event.text
  if (language.value !== 'en') return event.text
  if (['propose_rule', 'withdraw_rule', 'endorse_rule'].includes(event.type)) return worldMessage('event', event.text)
  const lines = sentences(event.text)
  if (lines.length < 2) return worldMessage('event', event.text)
  const translated = lines.map(line => worldMessage('event', line))
  return translated.some((line, i) => line !== lines[i]) ? translated.join(' ') : event.text
}

// Split system prose at sentence boundaries while leaving quoted resident text intact.
function sentences(text: string) {
  const chunks: string[] = []
  let start = 0, closingQuote = ''
  for (let i = 0; i < text.length; i++) {
    const ch = text[i]
    if (closingQuote) {
      if (ch === closingQuote) closingQuote = ''
    } else if (ch === '「' || ch === '“') {
      closingQuote = ch === '「' ? '」' : '”'
    } else if (ch === '。' || ch === '；') {
      chunks.push(text.slice(start, i + 1))
      start = i + 1
    }
  }
  if (start < text.length) chunks.push(text.slice(start))
  return chunks
}

export function localizedEntry<E extends { kind: string; title: string; text: string; parent?: string }>(entry: E): E {
  if (language.value !== 'en') return entry
  const authoredTitle = ['craft', 'game', 'match'].includes(entry.kind)
    || (entry.kind === 'shop' || entry.kind === 'riddle') && !entry.parent
  const title = authoredTitle ? entry.title : worldMessage('record', entry.title)
  if (['story', 'rumor', 'song', 'radio', 'interview'].includes(entry.kind) || (entry.kind === 'riddle' && entry.parent)) {
    return { ...entry, title }
  }
  const text = sentences(entry.text).map(line => {
    const sentence = line.trim()
    const record = worldMessage('record', sentence)
    return record === sentence ? worldMessage('event', sentence) : record
  }).join(' ')
  return { ...entry, title, text }
}

export function journalText(entry: { kind: string; text: string }) {
  if (['memory', 'find', 'heard'].includes(entry.kind)) return entry.text
  return eventNarrative({ type: entry.kind, text: entry.text })
}
