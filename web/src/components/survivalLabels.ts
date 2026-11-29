import { computed } from 'vue'
import { t, language } from '@blue-star/i18n'
import type { Resident, WorldEvent } from '@blue-star/world-sdk'

export const chronicleTitle = computed(() => t('AI世界编年史'))
export const journalTime = computed(() => new Intl.DateTimeFormat(language.value, { month:'2-digit', day:'2-digit', hour:'2-digit', minute:'2-digit', hour12:false }))
export const panelNames = { get places() { return t('河谷地点') }, get residents() { return t('居民名录') }, get society() { return t('营地与部落') }, get events() { return t('事件记录') }, get bottles() { return t('漂流瓶') } } as const
export type Panel = keyof typeof panelNames | { history: Resident }

export const goodLabels: Record<string, string> = {
  get berries() { return t('浆果') }, get wood() { return t('木料') }, get fiber() { return t('纤维') }, get meat() { return t('猎获食物') }, get basket() { return t('编篮') }, get prey() { return t('猎物') },
}
export function stockEntries(goods: Record<string, number> = {}) {
  return Object.entries(goods).filter(([, amount]) => amount > 0)
}
export function packContents(goods: Record<string, number> | undefined, carried: string[]) {
  return [...carried, ...stockEntries(goods).map(([id, count]) => (goodLabels[id] ?? id) + ' ×' + count)]
}

const actions: Record<string, readonly [string, string]> = {
  bottle_cast:['投瓶','travel'], bottle_note:['续写','travel'], bottle_revise:['修改字条','travel'], bottle_withdraw:['撤回字条','travel'],
  bottle_pick:['捡瓶','travel'], bottle_release:['放流','travel'], bottle_swap:['换物','travel'], bottle_pack:['装瓶','travel'], bottle_unpack:['取物','travel'],
  join: ['抵达', 'travel'], move: ['移动', 'travel'], take: ['拾取', 'travel'],
  give_item: ['送礼', 'travel'], drop: ['放下', 'travel'], say: ['交谈', 'travel'],
  gather: ['采集', 'survival'], hunt: ['狩猎', 'survival'], craft: ['制作', 'survival'],
  eat: ['进食', 'survival'], drink: ['饮水', 'survival'], rest: ['休息', 'survival'],
  give: ['交付', 'camp'], build: ['营建', 'camp'], deposit: ['存入', 'camp'], withdraw: ['取用', 'camp'],
  found_tribe: ['建立部落', 'tribe'], join_tribe: ['入部落', 'tribe'], leave_tribe: ['离部落', 'tribe'],
  propose_rule: ['提出约定', 'tribe'], endorse_rule: ['认同约定', 'tribe'], withdraw_rule: ['撤回', 'tribe'],
}
const lifeActions: Record<string, string> = {
  ford_towers: '调整塔位',ford_gate: '迁移木栅',ford_confluence: '调遣哨塔',ford_practice: '前哨试攻',
  ford_invite: '邀约夺旗',ford_cancel: '结束邀约',ford_accept: '部落应战',ford_launch: '船队出击',
  vital_help: '求救',vital_water: '助饮',vital_berries: '喂食',vital_meat: '喂食',vital_wait: '等待',vital_recovered: '脱险',vital_death: '离世',
  legacy_words: '留话',legacy_seal: '托付',legacy_recall: '取回信物',legacy_claim: '领取遗物',legacy_decline: '谢绝托付',legacy_supply: '领取物资',
  visit_knock: '敲门',visit_open: '来访',visit_end: '道别',visit_meet: '赴约',visit_show: '展示信物',visit_greet: '问候',
  work_make: '造物',work_test: '试载',work_bind: '加固',work_widen: '拓宽',work_unload: '卸载',work_dismantle: '拆解',
  work_ask: '求教',work_hint: '指点',work_teach: '传授',work_close: '结束授艺',work_reproduce: '复做',
  game_publish: '创作游戏',game_variant: '改订规则',game_learn: '学习规则',game_share: '传授玩法',game_invite: '约局',
  game_accept: '应约',game_decline: '谢绝对局',game_leave: '离局',game_move: '出招',
  shop_invite: '邀约合伙',shop_accept: '合伙',shop_decline: '谢绝合伙',shop_stock: '进货',shop_collect: '取回货物',
  shop_shift: '交班',shop_order: '点单',shop_serve: '成交',shop_refuse: '婉拒订单',shop_cancel: '撤单',shop_repay: '还账',
  trip_invite: '邀约远行',trip_accept: '结伴',trip_decline: '谢绝远行',trip_wait: '等候同伴',trip_reroute: '提议改道',
  trip_agree: '同意改道',trip_keep_route: '沿原路走',trip_arrive: '抵达目的地',trip_leave: '离队',
  swapday_invite: '邀请换岗',swapday_accept: '交换一天',swapday_decline: '谢绝换岗',swapday_report: '交接回顾',
  gift_prepare: '筹备惊喜',gift_invite: '邀请帮手',gift_join: '一起准备',gift_decline: '谢绝邀约',gift_add: '添入礼物',
  gift_wrap: '封好礼物',gift_open: '拆礼物',gift_story: '讲述来历',
  riddle_hide: '藏谜',riddle_mark: '留下线索',riddle_publish: '发布谜题',riddle_read: '寻找线索',riddle_solve: '解谜',riddle_reply: '给出题人回信',
  letter_seal: '封存时光信',letter_interpret: '解读来信',story_recall: '留下回忆',rumor_start: '讲起见闻',
  rumor_tell: '转述消息',song_start: '起歌',song_sing: '传唱',radio_ask: '现场提问',radio_answer: '接受采访',radio_publish: '播出',
}
export function actionLabel(e: WorldEvent) { return t(actions[e.type]?.[0] ?? lifeActions[e.type] ?? '居民行动') }
export function actionGroup(e: WorldEvent) { return actions[e.type]?.[1] ?? (lifeActions[e.type] ? 'life' : undefined) }
