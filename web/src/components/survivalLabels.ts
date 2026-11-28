import type { Resident, WorldEvent } from '@blue-star/world-sdk'

export const chronicleTitle = 'AI世界编年史'
export const journalTime = new Intl.DateTimeFormat('zh-CN', { month:'2-digit', day:'2-digit', hour:'2-digit', minute:'2-digit', hour12:false })
export const panelNames = { places: '河谷地点', residents: '居民名录', society: '营地与部落', events: '事件记录', bottles: '漂流瓶' } as const
export type Panel = keyof typeof panelNames | { history: Resident }

export const goodLabels: Record<string, string> = {
  berries: '浆果', wood: '木料', fiber: '纤维', meat: '猎获食物', basket: '编篮', prey: '猎物',
}
export function stockEntries(goods: Record<string, number> = {}) {
  return Object.entries(goods).filter(([, amount]) => amount > 0)
}
export function packContents(goods: Record<string, number> | undefined, carried: string[]) {
  return [...carried, ...stockEntries(goods).map(([id, count]) => (goodLabels[id] ?? id) + ' ×' + count)]
}

const actions = {
  bottle_cast:['投瓶','travel'], bottle_note:['续写','travel'], bottle_revise:['修改字条','travel'], bottle_withdraw:['撤回字条','travel'],
  bottle_pick:['捡瓶','travel'], bottle_release:['放流','travel'], bottle_swap:['换物','travel'], bottle_pack:['装瓶','travel'], bottle_unpack:['取物','travel'],
  join: ['抵达', 'travel'], move: ['移动', 'travel'], take: ['拾取', 'travel'],
  give_item: ['送礼', 'travel'], drop: ['放下', 'travel'], say: ['交谈', 'travel'],
  gather: ['采集', 'survival'], hunt: ['狩猎', 'survival'], craft: ['制作', 'survival'],
  eat: ['进食', 'survival'], drink: ['饮水', 'survival'], rest: ['休息', 'survival'],
  give: ['交付', 'camp'], build: ['营建', 'camp'], deposit: ['存入', 'camp'], withdraw: ['取用', 'camp'],
  found_tribe: ['建立部落', 'tribe'], join_tribe: ['入部落', 'tribe'], leave_tribe: ['离部落', 'tribe'],
  propose_rule: ['提出约定', 'tribe'], endorse_rule: ['认同约定', 'tribe'], withdraw_rule: ['撤回', 'tribe'],
} as const
export function actionLabel(e: WorldEvent) { return actions[e.type]?.[0] ?? e.type }
export function actionGroup(e: WorldEvent) { return actions[e.type]?.[1] }
