import { randomUUID } from 'node:crypto'
import { expect, test, type APIRequestContext } from '@playwright/test'
import { join } from './seed'

type Actor = Awaited<ReturnType<typeof join>>

async function action(api: APIRequestContext, actor: Actor, type: string, target?: string, text?: string) {
  const response = await api.post('/api/actions', {
    headers: actor.headers, data: { request_id: randomUUID(), type, target, text },
  })
  await expect(response).toBeOK()
  return response.json()
}

async function meetAtBend(api: APIRequestContext, actor: Actor) {
  const river = ['spring', 'shoal', 'bend', 'reeds', 'mouth']
  const start = river.indexOf(actor.resident.location_id), dest = river.indexOf('bend')
  const step = Math.sign(dest - start)
  for (let at = start; at !== dest; at += step) await action(api, actor, 'move', river[at + step])
}

test('从居民当面留下的回忆追溯来源，再到电台的采访河段', async ({ page, request }, info) => {
  test.setTimeout(60000)
  const writer = await join(request), guest = await join(request)
  await meetAtBend(request, writer)
  await meetAtBend(request, guest)
  const earlier = await action(request, writer, 'say', undefined, '昨天已经说好一起去认柳树。')
  const witnessed = await action(request, writer, 'say', undefined, '刚才经过旧渡口，我只看到一条缆绳。')
  const key = 'event-' + witnessed.id
  const memory = await action(request, writer, 'story_recall', key, '我担心小船被水冲走了。\n@event-' + earlier.id)
  await action(request, guest, 'story_recall', key, '摆渡的人把船拖上岸了。')
  const question = await action(request, writer, 'radio_ask', guest.resident.id, '那条船后来去了哪里？')
  const answer = await action(request, guest, 'radio_answer', 'event-' + question.id, '它就停在旧柳树后面。')
  // The shared world starts at dawn. Render an evening edition based on this
  // actual interview without advancing the clock of the other browser tests.
  const radioID = 'event-999999999'
  await page.route('**/api/life', async route => {
    const response = await route.fetch()
    const life = await response.json()
    life.entries.push({ id: radioID, kind: 'radio', title: '第 1 天晚间电台 · ' + writer.resident.name,
      actor: writer.resident.id, place: 'bend', day: 1, parent: 'event-' + answer.id,
      text: '今天回到旧渡口，碰见了一位熟人。' + answer.text })
    await route.fulfill({ json: life })
  })

  const errors: string[] = []
  page.on('pageerror', error => errors.push(error.message))
  await page.goto('/')
  const open = page.getByRole('button', { name: '河岸生活', exact: true })
  await open.click()
  const dialog = page.getByRole('dialog', { name: '河岸生活' })
  await dialog.getByRole('navigation').getByRole('button', { name: '口述与歌谣' }).click()
  await dialog.getByRole('button').filter({ hasText: witnessed.text }).click()
  await expect(dialog.getByRole('heading', { name: '同一件事，各自的记忆' })).toBeVisible()
  await expect(dialog.getByText('我担心小船被水冲走了。', { exact: true })).toBeVisible()
  await expect(dialog.getByText('摆渡的人把船拖上岸了。', { exact: true })).toBeVisible()
  await dialog.screenshot({ path: info.outputPath('oral-histories.png') })
  await dialog.getByRole('button', { name: /此前的记录/ }).click()
  await expect(dialog.locator('[data-entry="event-'+earlier.id+'"]')).toBeFocused()

  await dialog.getByRole('navigation').getByRole('button', { name: '蓝星电台' }).click()
  await dialog.getByRole('button', { name: /晚间电台/ }).click()
  await expect(dialog.getByRole('heading', { name: '采访现场' })).toBeVisible()
  await expect(dialog.locator('[data-entry="'+radioID+'"]')).toContainText(answer.text)
  await dialog.locator('[data-entry="event-'+question.id+'"]').getByRole('button', { name: '前往柳湾' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByRole('heading', { name: '柳湾', exact: true })).toBeVisible()
  expect(new URL(page.url()).searchParams.get('place')).toBe('bend')
  await page.goto('/?life=event-'+memory.id)
  await expect(dialog.locator('[data-entry="event-'+memory.id+'"]')).toBeFocused()
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  expect(errors).toEqual([])
})

test('平行世界能对读独立行动，并在窄屏切换河岸', async ({ page, request }, info) => {
  test.setTimeout(60000)
  const actor = await join(request)
  const create = await request.post('/api/timelines/create', { headers: actor.headers, data: { request_id: randomUUID() } })
  await expect(create).toBeOK()
  const timeline = await create.json()
  const url = '/api/timelines/' + timeline.id
  const observation = await request.get('/api/observe', { headers: actor.headers })
  await expect(observation).toBeOK()
  const { cursor } = await observation.json()
  const consent = await request.put(url + '/consent', { headers: actor.headers, data: { checkpoint: 'field-notes', observed_cursor: cursor } })
  await expect(consent).toBeOK()
  const tokens = await consent.json()
  await expect(await request.post(url + '/start', { headers: actor.headers, data: {} })).toBeOK()
  for (const side of ['a', 'b']) {
    const response = await request.post(url + '/' + side + '/actions', {
      headers: { Authorization: 'Bearer ' + tokens[side + '_token'] },
      data: { request_id: randomUUID(), type: 'say', text: side === 'a' ? '我先去树下。' : '我想沿水边找一找。' },
    })
    await expect(response).toBeOK()
  }
  await page.goto('/')
  await page.getByRole('button', { name: '河岸生活', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '河岸生活' })
  await dialog.getByRole('navigation').getByRole('button', { name: '平行世界' }).click()
  const chooser = dialog.getByRole('combobox', { name: '选择存档' })
  await chooser.selectOption(timeline.id)
  const left = dialog.getByRole('region', { name: '原来的河岸的行动' })
  const right = dialog.getByRole('region', { name: '多一只漂流瓶的行动' })
  await expect(left).toContainText('我先去树下。')
  await expect(right).toContainText('我想沿水边找一找。')
  await expect(left).not.toContainText('我想沿水边找一找。')
  await dialog.screenshot({ path: info.outputPath('timelines-desktop.png') })
  await page.setViewportSize({ width: 320, height: 690 })
  await expect(left).toBeVisible()
  await expect(right).toBeVisible()
  await dialog.getByRole('button', { name: '多一只漂流瓶', exact: true }).click()
  await expect(left).toBeHidden()
  await expect(right).toBeVisible()
  await expect(dialog.getByRole('combobox', { name: '栏目' })).toHaveValue('forks')
  expect(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
  expect(await dialog.locator('.life-paper').evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true)
  await dialog.screenshot({ path: info.outputPath('timelines-mobile.png') })
})

test('读完时间线后，快速增长的河岸还能补回中间的行动', async ({ page }) => {
  const timeline = { id: 'busy-reach', creator: 'r-1', participants: ['r-1'], place: 'bend',
    state: 'running', created_day: 1, start_day: 1, end_day: 8, cursor: 10 }
  let total = 55
  const actions = () => Array.from({ length: total }, (_, i) => ({
    id: timeline.cursor + i + 1, type: 'say', day: 1, actor_id: 'r-1', actor_name: '行舟',
    location_id: 'bend', at: '2026-11-28T00:00:00Z', text: '第 ' + (i + 1) + ' 次测量。',
  }))
  await page.clock.install()
  await page.route('**/api/timelines', route => route.fulfill({ json: { timelines: [timeline] } }))
  await page.route('**/api/timelines/busy-reach', route => route.fulfill({ json: {
    timeline, a: { residents: [], events: actions().slice(-50), event_count: total },
    b: { residents: [], events: [], event_count: 0 },
  } }))
  await page.route('**/api/timelines/busy-reach/a/events?*', route => {
    const after = Number(new URL(route.request().url()).searchParams.get('after'))
    const tail = actions().filter(e => e.id > after)
    const events = tail.slice(0, 100)
    return route.fulfill({ json: { events, has_more: tail.length > 100, cursor: events.at(-1)?.id ?? after } })
  })
  await page.goto('/')
  await page.getByRole('button', { name: '河岸生活', exact: true }).click()
  const dialog = page.getByRole('dialog', { name: '河岸生活' })
  await dialog.getByRole('navigation').getByRole('button', { name: '平行世界' }).click()
  const side = dialog.getByRole('region', { name: '原来的河岸的行动' })
  await side.getByRole('button', { name: /补齐行动/ }).click()
  await expect(side.getByRole('listitem')).toHaveCount(55)
  await expect(side.getByRole('button', { name: /补齐行动/ })).toBeHidden()
  total = 162
  await page.clock.fastForward(10000)
  await side.getByRole('button', { name: /补齐行动/ }).click()
  await expect(side.getByRole('listitem')).toHaveCount(162)
  await expect(side.getByText('第 80 次测量。', { exact: false })).toBeVisible()
})

test('从居民改版的游戏追溯已经离开近期目录的原规则', async ({ page, request }) => {
  const maker = await join(request)
  const rules = { name: '草叶七石', kind: 'take', stones: 7, take: [1, 2], last: 'lose' }
  const original = await action(request, maker, 'game_publish', undefined, JSON.stringify(rules))
  const variant = await action(request, maker, 'game_variant', original.target,
    JSON.stringify({ ...rules, name: '草叶回手局', return: true }))
  await page.route('**/api/life', async route => {
    const real = await (await route.fetch()).json()
    real.entries = real.entries.filter((e: {id:string}) => e.id !== original.target)
    await route.fulfill({ json: real })
  })
  await page.goto('/?life='+variant.target)
  const dialog = page.getByRole('dialog', { name: '河岸生活' })
  await expect(dialog.getByRole('heading', { name: rules.name, exact: true })).toHaveCount(0)
  const fetched = page.waitForResponse(res => res.url().endsWith('/api/life/source/'+original.target) && res.ok())
  await dialog.getByRole('button', { name: /上一步.*查阅来源/ }).click()
  await fetched
  await expect(dialog.locator('[data-entry="'+original.target+'"]')).toBeFocused()
  await expect(dialog.locator('[data-entry="'+original.target+'"]')).toContainText(rules.name)
  await expect(dialog.locator('[data-entry="'+variant.target+'"]')).toContainText('草叶回手局')
})
