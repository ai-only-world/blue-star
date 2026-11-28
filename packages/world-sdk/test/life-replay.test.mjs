import test from 'node:test'
import assert from 'node:assert/strict'
import { applyEvents, createWorldClient } from '../src/index.ts'

const initial = { locations: [], residents: [], items: [], events: [], cursor: 0 }
const event = (id, type, target, extra = {}) => ({
  id, type, target, actor_id: 'r-1', actor_name: '汀禾', location_id: 'bend',
  at: '2026-11-28T00:00:00Z', text: '', ...extra,
})

test('workshop, barter and sealed transfers reconstruct the same items when seeking backward', () => {
  const made = event(1, 'work_make', 'raft', { item_name: '平底筏' })
  const sold = event(2, 'shop_serve', 'raft', { item_name: '平底筏', actor_id: 'r-2' })
  const grainOrder = event(3, 'shop_serve', 'order')
  const sealed = event(4, 'gift_add', 'package')
  const opened = event(5, 'gift_open', 'package')
  const copy = event(6, 'work_reproduce', 'copy', { item_name: '二代筏' })
  const dismantled = event(7, 'work_dismantle', 'raft')
  const events = [made, sold, grainOrder, sealed, opened, copy, dismantled]
  const raft = { id: 'raft', name: '平底筏', owner_id: 'r-1' }
  const frames = { 4: [], 5: [raft] }
  const at = n => applyEvents(initial, events.slice(0, n), n, frames).items

  assert.deepEqual(at(7), [{ id: 'copy', name: '二代筏', owner_id: 'r-1' }])
  assert.deepEqual(at(6), [raft, { id: 'copy', name: '二代筏', owner_id: 'r-1' }])
  assert.deepEqual(at(5), [raft])
  assert.deepEqual(at(4), [])
  assert.deepEqual(at(3), [{ ...raft, owner_id: 'r-2' }])
  assert.deepEqual(at(1), [raft])
  assert.deepEqual(initial.items, [])
})

test('live scenes reread public inventory when an event conceals the item transfer', async () => {
  for (const kind of ['gift_add', 'gift_open', 'riddle_hide', 'riddle_solve', 'letter_seal', 'letter_interpret']) {
    const previous = { ...initial, survival: { cursor: 0, clock: { tick: 0 } } }
    const checkpoint = { cursor: 1, clock: { tick: 0 } }
    const delta = event(1, kind, 'opaque-id')
    const settled = { ...initial, cursor: 2, events: [delta, event(2, 'say', '')], survival: { ...checkpoint, cursor: 2 } }
    const calls = []
    const client = createWorldClient('', async path => {
      calls.push(path)
      if (path.startsWith('/api/survival?')) return Response.json(checkpoint)
      if (path.startsWith('/api/events?')) return Response.json({ events: [delta], cursor: 1, has_more: false })
      assert.equal(path, '/api/world')
      return Response.json(settled)
    })
    assert.deepEqual(await client.updateWorld(previous), settled)
    assert.deepEqual(calls, ['/api/survival?after=0&tick=0', '/api/events?after=0', '/api/world'])
  }
})
