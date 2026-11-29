import { itemTitle } from '@blue-star/i18n/world'
import { t } from '@blue-star/i18n'
import type { PetState } from '@blue-star/world-sdk'

const reaches: Record<string, string> = {
  get spring() { return t('林间河源') }, get shoal() { return t('卵石浅滩') }, get bend() { return t('柳湾') }, get reeds() { return t('芦苇岸') }, get mouth() { return t('下游湿地') },
}
export function placeName(id: string) {
  return reaches[id] ?? id
}

export const goods: Record<string, string> = {
  get berries() { return t('浆果') },
  get meat() { return t('猎获食物') },
  get fiber() { return t('纤维') },
  get wood() { return t('木料') },
  get basket() { return t('编篮') },
}
export function itemName(id: string, state: PetState) {
  const item = state.observation.inventory.find(item => item.id === id)
  return item ? itemTitle(item) : goods[id] ?? id
}
export function activity(state: PetState) {
  if (state.observation.survival.bodies[0]?.vital?.status === 'deceased') return t('生平已收入纪念册')
  if (state.observation.survival.bodies[0]?.vital?.status === 'critical') return t('需要食物和饮水')
  if (state.task?.kind === 'rendezvous') return t('正在去柳湾赴约')
  if (state.visit?.phase === 'visiting') return state.visit.guest.id === state.observation.self.id ? t('正在{0}家做客', state.visit.host.name) : t('正在接待{0}', state.visit.guest.name)
  if (state.task?.kind === 'bottle_send') return t('去河岸投瓶')
  if (state.task?.kind === 'bottle_find') return t('沿岸寻找漂流瓶')
  if (state.task?.kind === 'gift') return t('在找收礼的伙伴')
  if (state.task?.kind === 'errand') return t('记着你的委托')
  if (state.task?.kind === 'outing') return state.task.item ? t('带着纪念品回家') : t('去河边寻宝')
  return state.mode === 'roam' ? t('正在河谷漫游') : t('留在你身边')
}
export const coats = [
  { id: 'river', get name() { return t('河栗') } },
  { id: 'amber', get name() { return t('琥珀') } },
  { id: 'mist', get name() { return t('烟灰') } },
] as const
