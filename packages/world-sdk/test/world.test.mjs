import test from 'node:test'
import assert from 'node:assert/strict'
import { applyEvents, createWorldClient, WorldAPIError } from '../src/index.ts'

const initial = {
  locations: [], residents: [], items: [{id: 'branch', name: '枯枝', location_id: 'shoal'}],
  events: [], cursor: 0,
}
const base = { actor_id: 'r-1', actor_name: '汀禾', location_id: 'shoal', at: '2026-11-28T00:00:00Z' }
const events = [
  { ...base, id: 1, type: 'join', text: '来到卵石浅滩。' },
  { ...base, id: 2, type: 'take', target: 'branch', item_name: '枯枝', text: '捡起了枯枝。' },
  { ...base, id: 3, type: 'move', location_id: 'bend', target: 'bend', text: '走到了柳湾。' },
  { ...base, id: 4, type: 'say', location_id: 'bend', text: '你好。' },
  { ...base, id: 5, type: 'drop', location_id: 'bend', target: 'branch', item_name: '枯枝', text: '放下了枯枝。' },
]

test('live pages and replay seeking reconstruct the same ownership and resident locations', () => {
  const beforePickup = applyEvents(initial, events.slice(0, 1))
  const held = applyEvents(beforePickup, events.slice(1, 4))
  assert.deepEqual(held.items[0], { id: 'branch', name: '枯枝', owner_id: 'r-1' })
  assert.equal(held.residents[0].location_id, 'bend')
  assert.equal(beforePickup.items[0].location_id, 'shoal')
  const dropped = applyEvents(held, events, 5)
  assert.deepEqual(dropped, applyEvents(initial, events))
  assert.deepEqual(dropped.items[0], { id: 'branch', name: '枯枝', location_id: 'bend' })
  assert.deepEqual(initial.residents, [])
})

test('an empty page may advance the high-water mark and redelivered events are ignored', () => {
  const snapshot = applyEvents(initial, events)
  assert.equal(applyEvents(snapshot, events), snapshot)
  const ahead = applyEvents(snapshot, [], 17)
  assert.equal(ahead.cursor, 17)
  assert.equal(ahead.events, snapshot.events)
})

test('client encodes selected world and identity, exposes server rule errors', async () => {
  const calls = []
  const client = createWorldClient('https://world.example/', async (url, options) => {
    calls.push([url, options])
    return new Response(JSON.stringify({ error: { code: 'conflict', message: '动作冲突' } }), { status: 409 })
  })
  await assert.rejects(client.residentEvents('name/with space'), WorldAPIError)
  assert.equal(calls[0][0], 'https://world.example/api/events?actor_id=name%2Fwith%20space')
  assert.equal(calls[0][1].headers.Authorization, undefined)
  const action = { request_id: 'r1', type: 'say', text: '你好。' }
  await assert.rejects(client.resident('a'.repeat(64)).act(action), err =>
    err instanceof WorldAPIError && err.code === 'conflict' && err.status === 409)
  assert.deepEqual(JSON.parse(calls[1][1].body), action)
  assert.equal(calls[1][1].headers.Authorization, 'Bearer ' + 'a'.repeat(64))
  assert.equal(calls[1][1].redirect, 'error')
})

const survival = (cursor, tick) => ({
  cursor, clock: { day: Math.floor(tick / 24) + 1, hour: tick % 24, tick, day_seconds: 900 },
  bodies: [], packs: [], sites: [], camps: [], tribes: [],
})

test('world updates combine a time checkpoint with exactly its own event prefix', async () => {
  const before = { ...initial, survival: survival(0, 0) }
  const checkpoint = survival(2, 0)
  const client = createWorldClient('', async path => {
    if (path === '/api/survival?after=0&tick=0') return Response.json(checkpoint)
    assert.equal(path, '/api/events?after=0')
    return Response.json({ events: events.slice(0, 3), cursor: 3, has_more: false })
  })
  const live = await client.updateWorld(before)
  assert.deepEqual(live.survival, checkpoint)
  assert.equal(live.cursor, 2)
  assert.equal(live.residents[0].location_id, 'shoal')
  assert.deepEqual(live.events, events.slice(0, 2))
  assert.equal(Object.hasOwn(applyEvents(live, [events[2]]), 'survival'), false)
})

test('idle polling observes an advancing clock without replacing the journal', async () => {
  const before = { ...initial, survival: survival(0, 23) }
  const next = survival(0, 24)
  let calls = 0
  const client = createWorldClient('', async path => {
    assert.equal(path, '/api/survival?after=0&tick=' + (calls === 0 ? 23 : 24))
    return calls++ === 0 ? Response.json(next) : new Response(null, { status: 204 })
  })
  const live = await client.updateWorld(before)
  assert.equal(live.survival.clock.day, 2)
  assert.equal(live.events, before.events)
  assert.equal(await client.updateWorld(live), live)
  assert.equal(calls, 2)
})

test('an inconsistent page triggers a full snapshot before displaying stock or people', async () => {
  const fresh = { ...initial, cursor: 1, survival: survival(1, 0) }
  const client = createWorldClient('', async path => {
    switch (path) {
      case '/api/survival?after=0&tick=0': return Response.json(survival(3, 0))
      case '/api/events?after=0': return Response.json({ events: [], cursor: 0, has_more: false })
      case '/api/world': return Response.json(fresh)
      default: throw new Error(path)
    }
  })
  assert.deepEqual(await client.updateWorld({ ...initial, survival: survival(0, 0) }), fresh)
})
