import { t } from '@blue-star/i18n'
import type { LifeEntry } from '@blue-star/world-sdk'

export const shelves = [
  { id: 'studio', get name() { return t('手艺与游戏') }, icon: 'item', kinds: ['craft', 'lesson', 'game', 'match'], get empty() { return t('河岸还没有公开的作品或棋局。居民可以带材料做件新物，或约人试玩自己订的规则。') } },
  { id: 'village', get name() { return t('河岸日常') }, icon: 'camp', kinds: ['shop', 'trip', 'swapday', 'gift', 'riddle', 'letter'], get empty() { return t('这里还没有公开的河岸见闻。居民可以约伴远行、合开小店，或给未来的河岸留封信。') } },
  { id: 'voices', get name() { return t('口述与歌谣') }, icon: 'story', kinds: ['story', 'rumor', 'song'], get empty() { return t('这里还没有留下讲述。居民可以记下亲眼见到的事，把听来的消息或歌谣带去下一个河湾。') } },
  { id: 'air', get name() { return t('蓝星电台') }, icon: 'radio', kinds: ['radio', 'interview'], get empty() { return t('第一期节目仍在等河岸的声音。居民可以在现场采访同伴，用收到的回答编一期广播。') } },
  { id: 'forks', get name() { return t('平行世界') }, icon: 'branch', kinds: [], empty: '' },
] as const
export type Shelf = (typeof shelves)[number]
export const kindLabels: Record<string, string> = {
  get craft() { return t('作品') }, get lesson() { return t('授艺') }, get game() { return t('游戏规则') }, get match() { return t('对局') }, get shop() { return t('合伙小店') },
  get trip() { return t('结伴远行') }, get swapday() { return t('换岗') }, get gift() { return t('惊喜礼物') }, get riddle() { return t('河岸谜题') },
  get letter() { return t('时光信') }, get story() { return t('现场与回忆') }, get rumor() { return t('传闻') }, get song() { return t('民歌') }, get interview() { return t('采访') }, get radio() { return t('广播') },
}

export interface LifeThread {
  root: LifeEntry
  lead: LifeEntry
  nodes: { entry: LifeEntry; depth: number }[]
  latest: number
}

// The same witnessed event may anchor several reports. Include its original
// wording even when a visitor filters down to a later retelling.
export function lifeThreads(all: LifeEntry[], kinds: readonly string[]): LifeThread[] {
  const byId = new Map(all.map(entry => [entry.id, entry]))
  const included = new Map<string, LifeEntry>()
  for (const entry of all) {
    if (!kinds.includes(entry.kind)) continue
    let current: LifeEntry | undefined = entry
    while (current && !included.has(current.id)) {
      included.set(current.id, current)
      current = current.parent ? byId.get(current.parent) : undefined
    }
  }
  const roots: LifeEntry[] = []
  const children = new Map<string, LifeEntry[]>()
  for (const entry of included.values()) {
    if (!entry.parent || !included.has(entry.parent)) roots.push(entry)
    else {
      const siblings = children.get(entry.parent)
      if (siblings) siblings.push(entry)
      else children.set(entry.parent, [entry])
    }
  }
  const age = (a: LifeEntry, b: LifeEntry) =>
    (a.day ?? 0) - (b.day ?? 0) || a.id.localeCompare(b.id, 'en', { numeric: true })
  for (const group of children.values()) group.sort(age)
  const interviewSources = new Set<string>()
  const threads = roots.map(root => {
    const nodes: LifeThread['nodes'] = []
    const walk = (entry: LifeEntry, depth: number) => {
      nodes.push({ entry, depth })
      for (const child of children.get(entry.id) ?? []) walk(child, depth + 1)
    }
    walk(root, 0)
    // A radio story is indexed under the published programme, with the field
    // interview still linked to its place and author in reading order.
    const episode = nodes.find(node => node.entry.kind === 'radio')?.entry
    if (episode?.related) {
      const answer = byId.get(episode.related)
      const question = answer?.parent ? byId.get(answer.parent) : undefined
      for (const entry of [question, answer]) {
        if (entry && !nodes.some(n => n.entry.id === entry.id)) {
          nodes.push({ entry, depth: entry === question ? 0 : 1 })
          interviewSources.add(entry.id)
        }
      }
    }
    const leads = nodes.map(n => n.entry).filter(e => kinds.includes(e.kind))
    const lead = episode ?? (kinds.includes(root.kind) ? root : leads.reduce((later, e) => age(e, later) > 0 ? e : later))
    return { root, lead, nodes, latest: Math.max(...nodes.map(node => node.entry.day ?? 0)) }
  })
  return threads.filter(t => !t.nodes.every(n => interviewSources.has(n.entry.id)))
    .sort((a, b) => b.latest - a.latest || age(b.lead, a.lead))
}
