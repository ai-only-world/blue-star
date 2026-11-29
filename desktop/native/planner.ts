import type { LifeActionType, LifeChoice, PetState, PetTurn } from '@blue-star/world-sdk'

type Intent = NonNullable<PetTurn['action']>

// Find first steps only through paths the resident has actually seen. An
// unexplored neighbour is a possible destination, never a source of shortcuts.
function pathsFrom(state: PetState) {
  const here = state.observation.location
  const paths = new Map<string, string>()
  const queue = [here.id]
  for (let index = 0; index < queue.length; index++) {
    const from = queue[index]
    const exits = from === here.id ? here.exits : (state.places[from]?.exits ?? [])
    for (const to of exits) {
      if (to === here.id || paths.has(to)) continue
      paths.set(to, paths.get(from) ?? to)
      queue.push(to)
    }
  }
  return paths
}

const responses = ['game_move', 'gift_open', 'radio_answer', 'work_teach', 'game_accept', 'trip_arrive']
const visits = ['work_ask', 'game_invite', 'work_test', 'game_learn', 'riddle_read', 'song_sing', 'rumor_tell']

function playOnBank(state: PetState): Intent | undefined {
  const o = state.observation
  const offers = o.life?.choices
  if (!offers?.length) return
  const direction = offers.find((c) => c.type === 'move' && c.kind === 'trip')
  if (direction?.target && o.location.exits.includes(direction.target))
    return { type: 'move', target: direction.target }

  const temperament = Array.from(o.self.name).reduce((n, char) => n + char.codePointAt(0)!, 0)
  const recent = state.journal.slice(-8)
  const isVisit = (state.revision + temperament) % 4 === 0
  const next = offers.filter((c): c is LifeChoice & { type: LifeActionType } =>
    responses.includes(c.type) || (isVisit && visits.includes(c.type) && !recent.some((e) => e.kind === c.type)),
  )
  const replies = next.filter((c) => responses.includes(c.type))
  const list = replies.length ? replies : next
  if (!list.length) return
  const offer = list[temperament % list.length]
  const action: Intent = { type: offer.type }
  if (offer.target) action.target = offer.target
  if (offer.prompt) {
    if (offer.type === 'radio_answer') {
      action.text = '我到了' + o.location.name + '，背包里' +
        (o.inventory.length ? '带着' + o.inventory.map((item) => item.name).slice(0, 3).join('、') : '还没有独件物品') + '。'
    } else {
      if (!offer.example) return
      action.text = offer.example
    }
  }
  return action
}

function nextAction(state: PetState): Intent | null {
  const { observation: o, task } = state
  const { bodies, packs, sites } = o.survival
  const body = bodies[0],
    goods = packs[0].goods,
    site = sites[0]
  const here = o.location.id
  const reserved = task?.item
  const food = (['berries', 'meat'] as const).find((key) => goods[key] > (key === reserved ? 1 : 0))

  if (task?.kind === 'gift' && task.recipient && reserved && o.nearby.some((p) => p.id === task.recipient)) {
    const item = o.inventory.find((i) => i.id === reserved)
    if (item) return { type: 'give_item', target: item.id, text: task.recipient }
    for (const good of ['berries', 'meat', 'wood', 'fiber', 'basket'] as const) {
      if (reserved === good && goods[good]) return { type: 'give', target: task.recipient, text: good }
    }
  }
  if (body.energy < 15) return { type: 'rest' }
  if (body.thirst >= 60 && site.water) return { type: 'drink' }
  if (body.hunger >= 55 && food) return { type: 'eat', target: food }

  if(task?.kind==='bottle_send') return {type:'bottle_cast',target:task.item,text:task.text}
  if(task?.kind==='bottle_find'){
    const found=o.bottles?.find(b=>b.creator!==o.self.id)??o.bottles?.[0]
    if(found)return {type:'bottle_pick',target:found.id}
  }
  const paths = pathsFrom(state)
  if (task?.kind === 'rendezvous') {
    if (!state.visit || state.visit.id !== task.recipient || here === 'bend') return null
    const toward = paths.get('bend')
    if (toward) return { type: 'move', target: toward }
  }
  if (body.hunger >= 70 && !food && site.resources.berries) return { type: 'gather', target: 'berries' }
  const aid = o.life?.choices.find(c => ['vital_water','vital_berries','vital_meat'].includes(c.type))
  if (aid && body.hunger < 70 && body.thirst < 70) return { type: aid.type as LifeActionType, target: aid.target }
  let destination: string | undefined
  if (task?.kind === 'outing') {
    if (task.item) destination = paths.get(task.home)
    else if (here !== task.home || o.location.exits.length === 0) {
      // A twig or pebble is a unique object. When all have been claimed,
      // a renewable handful of berries or reeds can still be brought home.
      if (o.items.length) {
        const preference = Array.from(o.self.name).reduce((value, char) => value + char.codePointAt(0)!, 0)
        return { type: 'take', target: o.items[preference % o.items.length].id }
      }
      for (const good of ['berries', 'fiber', 'wood'] as const) {
        if (site.resources[good]) return { type: 'gather', target: good }
      }
    }
  }
  if (task?.kind === 'gift' && task.recipient) {
    const seen = state.contacts[task.recipient]
    // Once a place has been checked, explore instead of oscillating around
    // an old sighting. The journal is shared when another device takes over.
    if (seen && (state.places[seen.location_id]?.seen ?? 0) <= seen.seen)
      destination = paths.get(seen.location_id)
  }
  if (destination) return { type: 'move', target: destination }
  if (!task) {
    if (!food && site.resources.berries) return { type: 'gather', target: 'berries' }
    const stranger = o.nearby.find((peer) => !state.contacts[peer.id])
    if (stranger) return { type: 'say', text: stranger.name + '，你好！我是' + o.self.name + '。' }
    const visit = playOnBank(state)
    if (visit) return visit
  }
  const candidates = [...paths.keys()].sort(
    (a, b) => (state.places[a]?.seen ?? -1) - (state.places[b]?.seen ?? -1),
  )
  const first = paths.get(candidates[0])
  return first ? { type: 'move', target: first } : null
}

export function decide(state: PetState): Pick<PetTurn, 'action' | 'note'> {
  const action = nextAction(state)
  const o = state.observation
  if (state.task?.kind !== 'outing' || state.task.item) return { action }
  if (action?.type === 'take') {
    const name = o.items.find((item) => item.id === action.target)!.name
    const note =
      o.items.length === 1
        ? '在' + o.location.name + '，我看到的物件只有' + name + '。想让你也看看这段河岸，就把它捎回来了。'
        : '我在' +
          o.location.name +
          '挑了' +
          name +
          '。旁边还有' +
          o.items
            .filter((i) => i.id !== action.target)
            .map((i) => i.name)
            .join('、') +
          '，我想把这一件摆在小窝里。'
    return { action, note }
  }
  if (action?.type === 'gather') {
    const name = { berries: '浆果', wood: '木料', fiber: '纤维' }[action.target]
    return {
      action,
      note: '在' + o.location.name + '没有看见能捡起的物件，倒是有' + name + '，就带了一份河岸上的收获回来。',
    }
  }
  return { action }
}
