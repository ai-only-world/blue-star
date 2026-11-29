import type { PetState } from '@blue-star/world-sdk'

const reaches: Record<string, string> = {
  spring: '林间河源', shoal: '卵石浅滩', bend: '柳湾', reeds: '芦苇岸', mouth: '下游湿地',
}
export function placeName(id: string) {
  return reaches[id] ?? id
}

export const goods: Record<string, string> = {
  berries: '浆果',
  meat: '猎获食物',
  fiber: '纤维',
  wood: '木料',
  basket: '编篮',
}
export function itemName(id: string, state: PetState) {
  return state.observation.inventory.find((item) => item.id === id)?.name ?? goods[id] ?? id
}
export function activity(state: PetState) {
  if (state.observation.survival.bodies[0]?.vital?.status === 'deceased') return '生平已收入纪念册'
  if (state.observation.survival.bodies[0]?.vital?.status === 'critical') return '需要食物和饮水'
  if (state.task?.kind === 'rendezvous') return '正在去柳湾赴约'
  if (state.visit?.phase === 'visiting') return state.visit.guest.id === state.observation.self.id ? '正在'+state.visit.host.name+'家做客' : '正在接待'+state.visit.guest.name
  if (state.task?.kind === 'bottle_send') return '去河岸投瓶'
  if (state.task?.kind === 'bottle_find') return '沿岸寻找漂流瓶'
  if (state.task?.kind === 'gift') return '在找收礼的伙伴'
  if (state.task?.kind === 'errand') return '记着你的委托'
  if (state.task?.kind === 'outing') return state.task.item ? '带着纪念品回家' : '去河边寻宝'
  return state.mode === 'roam' ? '正在河谷漫游' : '留在你身边'
}
export const coats = [
  { id: 'river', name: '河栗' },
  { id: 'amber', name: '琥珀' },
  { id: 'mist', name: '烟灰' },
] as const
