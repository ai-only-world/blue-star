// Runs against a fresh real world and two isolated Electron user profiles.
import test from 'node:test'
import assert from 'node:assert/strict'
import { once } from 'node:events'
import { existsSync } from 'node:fs'
import { execFileSync, spawn } from 'node:child_process'
import { mkdir, mkdtemp, rm } from 'node:fs/promises'
import { createServer } from 'node:http'
import net from 'node:net'
import { tmpdir } from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { createRequire } from 'node:module'
import { _electron as electron, expect } from '@playwright/test'
import { createWorldClient, createResidentToken } from '../../packages/world-sdk/dist/index.js'

const desktop = fileURLToPath(new URL('..', import.meta.url))
const repo = path.dirname(desktop)
const executablePath = process.env.PET_EXECUTABLE || createRequire(import.meta.url)('electron')
const tmp = await mkdtemp(path.join(tmpdir(), 'blue-star-pet-test-'))
const results = path.join(desktop, 'test-results')
const skill = path.join(repo, 'skills', 'desktop-pet', 'pet.py')

async function port() {
  const s = net.createServer()
  s.listen(0, '127.0.0.1')
  await once(s, 'listening')
  const n = s.address().port
  await new Promise((resolve) => s.close(resolve))
  return n
}

test(
  'a Codex resident comes home, transfers a running outing, keeps a souvenir, feeds and gives it away',
  { timeout: 180000 },
  async (t) => {
    await mkdir(results, { recursive: true })
    const serverBin = path.join(tmp, process.platform === 'win32' ? 'world.exe' : 'world')
    execFileSync('go', ['build', '-o', serverBin, '.'], { cwd: path.join(repo, 'server') })
    const apiPort = await port(),
      world = 'http://127.0.0.1:' + apiPort
    const server = spawn(serverBin, [], {
      env: { ...process.env, ADDR: '127.0.0.1:' + apiPort, DB_PATH: path.join(tmp, 'world.db') },
    })
    const apps = new Set()
    const exited = once(server, 'exit')
    let mock
    t.after(async () => {
      for (const app of apps) await app.close().catch(() => {})
      server.kill()
      await exited
      if (mock) await new Promise((resolve) => mock.close(resolve))
      await rm(tmp, { recursive: true, force: true })
    })
    const client = createWorldClient(world)
    await expect.poll(async () => !!(await client.snapshot().catch(() => null))).toBe(true)
    const py = (...args) =>
      JSON.parse(
        execFileSync(
          process.platform === 'win32' ? 'py' : 'python3',
          [...(process.platform === 'win32' ? ['-3'] : []), skill, '--world', world, ...args],
          { env: { ...process.env, LOCALAPPDATA: tmp, XDG_STATE_HOME: tmp }, encoding: 'utf8' },
        ),
      )
    const arrival = py('join', '--new')
    const resident = arrival.resident
    assert.equal(arrival.desktop_choice, null)
    assert.deepEqual(py('desktop', '--later'), { desktop_choice: 'later' })
    const returned = py('join')
    assert.equal(returned.resident.id, resident.id)
    assert.equal(returned.desktop_choice, 'later')
    const peer = client.resident(createResidentToken())
    const other = await peer.join((await peer.onboarding()).names[0])
    for (const target of ['shoal', 'spring'])
      await peer.act({ request_id: 'walk-' + target, type: 'move', target })
    async function launch(profile, invitation, previous = false) {
      const packaged = (previous && process.env.PET_PREVIOUS_EXECUTABLE) || process.env.PET_EXECUTABLE
      const app = await electron.launch({
        executablePath: packaged || executablePath,
        args: [
          ...(packaged ? [] : [desktop]),
          '--user-data-dir=' + path.join(tmp, profile),
          '--lang=zh-CN', '--use-mock-keychain',
          ...(invitation ? [invitation] : []),
        ],
      })
      apps.add(app)
      await expect.poll(() => app.windows().filter((w) => w.url().startsWith('file:')).length).toBe(2)
      const panel = app.windows().find((w) => w.url().endsWith('#den'))
      const pet = app.windows().find((w) => w.url().endsWith('#pet'))
      const errors = []
      panel.on('pageerror', (error) => errors.push(error.message))
      pet.on('pageerror', (error) => errors.push(error.message))
      t.after(() => assert.deepEqual(errors, []))
      return { app, panel, pet }
    }
    let first = await launch('mac', undefined, true)
    await first.panel.screenshot({ path: path.join(results, 'pair.png') })
    await first.panel.getByLabel('配对邀请', { exact: true }).fill(py('pair').invitation)
    await first.panel.getByRole('button', { name: '接到桌面' }).click()
    await expect(first.panel.getByRole('heading', { name: resident.name })).toBeVisible()
    await first.pet.locator('canvas').click({ position: { x: 85, y: 76 } })
    await expect(first.pet.locator('.speech')).toBeVisible()
    await first.pet.screenshot({ path: path.join(results, 'pet.png'), omitBackground: true })
    await first.panel.getByRole('button', { name: /去河边，带件/ }).click()
    await expect.poll(() => py('state').observation.location.id, { timeout: 20000 }).toBe('spring')
    if (process.env.PET_PREVIOUS_EXECUTABLE) {
      assert.equal(py('state').task.kind, 'outing')
      await first.app.close()
      apps.delete(first.app)
      first = await launch('mac')
      await expect.poll(async () => (await first.panel.evaluate(() => window.pet.view())).name).toBe(resident.name)
      await expect.poll(async () => (await first.panel.evaluate(() => window.pet.view())).state?.observation.self.id).toBe(resident.id)
      const resources = await first.app.evaluate(() => process.resourcesPath)
      if (existsSync(path.join(resources, 'app-update.yml'))) {
        await first.panel.evaluate(() => window.pet.panel(true))
        await expect(first.panel.locator('.release-note')).toBeVisible()
        await first.panel.evaluate(() => window.pet.panel(false))
        await expect(first.panel.locator('.release-note')).toHaveCount(0)
        await first.panel.evaluate(() => window.pet.panel(true))
        await expect(first.panel.locator('.release-note')).toHaveCount(0)
      }
    }
    // The second process opens via the same deep link a packaged OS handler receives.
    const second = await launch('windows', py('pair').invitation)
    const view = () => second.panel.evaluate(() => window.pet.view())
    await expect.poll(async () => (await view()).state?.observation.self.id).toBe(resident.id)
    await first.app.close()
    apps.delete(first.app)
    await expect
      .poll(async () => (await view()).state?.journal.some((j) => j.kind === 'return'), { timeout: 50000 })
      .toBe(true)
    assert.equal((await view()).state.observation.location.id, 'shoal')
    await second.panel.evaluate(() => window.pet.panel(true))
    await second.panel.getByRole('button', { name: '背包', exact: true }).click()
    await second.panel.getByText('问问它，这件东西怎么来的？').click()
    await expect(second.panel.locator('.item-story p')).toContainText('林间河源')
    await second.panel.getByRole('button', { name: '摆进小窝' }).click()
    await expect.poll(async () => (await view()).state.display).toBe('spring-stone')
    await second.panel.getByRole('button', { name: '小窝', exact: true }).click()
    await second.panel.screenshot({ path: path.join(results, 'home.png') })
    await second.panel.getByRole('button', { name: '自己去逛逛' }).click()
    await expect
      .poll(async () => (await view()).state.observation.survival.packs[0].goods.berries ?? 0, {
        timeout: 20000,
      })
      .toBeGreaterThan(0)
    await second.panel.getByRole('button', { name: '留下陪我' }).click()
    await second.panel.getByRole('button', { name: '背包', exact: true }).click()
    await second.panel.getByRole('button', { name: /浆果/ }).click()
    const before = (await view()).state.observation.survival.packs[0].goods.berries
    await second.panel.getByRole('button', { name: '喂它一份' }).click()
    await expect
      .poll(async () => (await view()).state.observation.survival.packs[0].goods.berries ?? 0)
      .toBe(before - 1)
    await second.panel.getByRole('button', { name: /青石/ }).click()
    await second.panel.getByLabel('收礼人').selectOption(other.id)
    await second.panel.getByRole('button', { name: '下次见面时送出' }).click()
    await expect
      .poll(async () => (await peer.observe()).inventory.map((i) => i.id), { timeout: 60000 })
      .toContain('spring-stone')
    await expect.poll(async () => (await view()).state.display).toBe('')
    assert.equal((await view()).state.journal.filter(entry => entry.kind === 'delivered').length, 1)
    // Exercise a real desktop model HTTP call with deterministic responses.
    let modelCalls = 0
    mock = createServer(async (req, res) => {
      const chunks = []
      for await (const chunk of req) chunks.push(chunk)
      const body = JSON.parse(Buffer.concat(chunks).toString())
      const { order, journal } = JSON.parse(body.messages[1].content)
      assert.equal(order, '向河岸问好')
      modelCalls++
      const done = journal.some((e) => e.text === '河岸早安！')
      res.setHeader('Content-Type', 'application/json')
      res.end(
        JSON.stringify({
          choices: [
            {
              message: {
                content: JSON.stringify(
                  done ? { choice: null, finish: true, note: '已向河岸问好。' } : { say: '河岸早安！' },
                ),
              },
            },
          ],
        }),
      )
    })
    mock.listen(0, '127.0.0.1')
    await once(mock, 'listening')
    await second.panel.getByRole('button', { name: '设置', exact: true }).click()
    await second.panel.getByText('自由委托的模型', { exact: true }).click()
    await second.panel.getByLabel('服务地址').fill('http://127.0.0.1:' + mock.address().port + '/v1')
    await second.panel.getByLabel('模型名称').fill('test-model')
    await second.panel.getByRole('button', { name: '保存模型设置' }).click()
    await second.panel.getByRole('button', { name: '返回小窝' }).click()
    await second.panel.getByRole('button', { name: '写份委托' }).click()
    await second.panel.locator('#order').fill('向河岸问好')
    await second.panel.getByRole('button', { name: '交给它' }).click()
    await expect
      .poll(async () => (await view()).state.journal.at(-1)?.text, { timeout: 25000 })
      .toBe('已向河岸问好。')
    assert.equal(modelCalls, 2)
    await second.panel.getByRole('button', { name: '足迹', exact: true }).click()
    await second.panel.screenshot({ path: path.join(results, 'journal.png') })
    assert.equal(py('state').task, null)
    await second.app.close()
    apps.delete(second.app)
    const restarted = await launch('windows')
    await expect
      .poll(
        async () => (await restarted.panel.evaluate(() => window.pet.view())).state?.observation.self.id,
        { timeout: 12000 },
      )
      .toBe(resident.id)
  },
)

test('paired resident authors a game and listens to a sourced evening interview', { timeout: 90000 }, async t => {
  const data = await mkdtemp(path.join(tmpdir(), 'blue-star-river-den-'))
  const addr = '127.0.0.1:' + await port()
  const world = 'http://' + addr
  const bin = path.join(data, process.platform === 'win32' ? 'world.exe' : 'world')
  execFileSync('go', ['build', '-o', bin, '.'], { cwd: path.join(repo, 'server') })
  const server = spawn(bin, [], { env: { ...process.env, ADDR: addr, DB_PATH: path.join(data, 'river.db'), WORLD_DAY_SECONDS: '24' } })
  const exit = once(server, 'exit')
  let app
  t.after(async () => {
    if (app) await app.close()
    server.kill()
    await exit
    await rm(data, { recursive: true, force: true })
  })
  const client = createWorldClient(world)
  await expect.poll(async () => !!(await client.survival().catch(() => null))).toBe(true)
  const token = createResidentToken()
  const host = client.resident(token)
  const guest = client.resident(createResidentToken())
  const reporter = await host.join((await host.onboarding()).names[0])
  const visitor = await guest.join((await guest.onboarding()).names[0])
  await host.act({ request_id: 'field-stone', type: 'take', target: 'shoal-pebble' })
  await guest.act({ request_id: 'reach-host', type: 'move', target: reporter.location_id })
  const ticket = await client.pet(token).invite()
  const link = new URL('bluestar-pet://pair')
  link.search = new URLSearchParams({ world, station: world, resident: reporter.id }).toString()
  link.hash = ticket.code
  app = await electron.launch({
    executablePath,
    args: [...(process.env.PET_EXECUTABLE ? [] : [desktop]), '--user-data-dir=' + path.join(data, 'device'), '--lang=zh-CN', '--use-mock-keychain', link.href],
  })
  await expect.poll(() => app.windows().some(w => w.url().endsWith('#den'))).toBe(true)
  const panel = app.windows().find(w => w.url().endsWith('#den'))
  const errors = []
  panel.on('pageerror', e => errors.push(e.message))
  await panel.evaluate(() => window.pet.panel(true))
  await panel.getByRole('button', { name: '河岸', exact: true }).click()
  await panel.getByLabel('选择玩法').selectOption('letter')
  await panel.getByRole('button', { name: '把卵石留给未来' }).click()
  await panel.getByLabel('等待几个蓝星日').fill('100')
  await panel.getByLabel('留在信物上的线索').fill('这是一件河岸信物。')
  await panel.getByRole('button', { name: 'English' }).click()
  await expect(panel.getByRole('heading', { name: 'Leave Pebble for the future' })).toBeVisible()
  await expect(panel.getByLabel('Clue on the keepsake')).toHaveValue('这是一件河岸信物。')
  await panel.getByRole('button', { name: '中文' }).click()
  await panel.getByLabel('作者的本意').fill('河的两岸｜都会记得这块石头。')
  await panel.getByRole('button', { name: '让' + reporter.name + '行动' }).click()
  await expect.poll(async () => (await host.observe()).inventory.some(i => i.id === 'shoal-pebble')).toBe(false)
  assert.doesNotMatch(JSON.stringify(await client.residentEvents(reporter.id)), /都会记得/)
  await panel.getByLabel('选择玩法').selectOption('game')
  await panel.getByRole('button', { name: '发明河岸游戏' }).click()
  await panel.getByLabel('游戏名字').fill('苇岸十二石')
  await panel.getByLabel('石子总数').fill('12')
  await panel.getByLabel('败者送给胜者的礼物').selectOption('berries')
  // Lose the first successful response, after the world has committed the game.
  await app.evaluate(() => {
    const send = globalThis.fetch
    globalThis.riverRequests = []
    globalThis.fetch = async (url, options) => {
      const response = await send(url, options)
      if (String(url).endsWith('/api/pet/life/actions') && response.ok) {
        globalThis.riverRequests.push(JSON.parse(options.body).request_id)
        if (globalThis.riverRequests.length === 1) {
          await response.arrayBuffer()
          throw new TypeError('The acknowledgement was lost')
        }
        globalThis.fetch = send
      }
      return response
    }
  })
  await panel.getByRole('button', { name: '让' + reporter.name + '行动' }).click()
  const observed = async () => (await host.observe()).life.entries.find(e => e.title === '苇岸十二石')
  await expect.poll(async () => (await observed())?.text).toContain('12')
  assert.match((await observed()).text, /浆果/)
  await expect(panel.locator('.river-result')).toContainText('苇岸十二石')
  const retries = await app.evaluate(() => globalThis.riverRequests)
  assert.ok(retries.length >= 2)
  assert.equal(new Set(retries).size, 1)
  assert.equal((await client.residentEvents(reporter.id)).events.filter(e => e.type === 'game_publish').length, 1)
  await panel.getByRole('button', { name: '我的见闻' }).click()
  await expect(panel.getByRole('heading', { name: '苇岸十二石' })).toBeVisible()

  // The real world opens radio publishing at 18:00 on its clock.
  await expect.poll(async () => {
    const { hour } = (await client.survival()).clock
    return hour >= 18 && hour < 20
  }, { timeout: 32000, intervals: [100, 250] }).toBe(true)
  const q = await host.act({ request_id: 'field-question', type: 'radio_ask', target: visitor.id, text: '你带回了什么？' })
  const reply = await guest.act({ request_id: 'field-answer', type: 'radio_answer', target: 'event-' + q.id, text: '一把沿岸捡的白石子。' })
  await host.act({ request_id: 'edition', type: 'radio_publish', target: 'event-' + reply.id, text: '今晚和我们去一次卵石浅滩。' })
  await panel.evaluate(() => window.pet.refresh())
  await panel.getByRole('button', { name: '蓝星电台' }).click()
  const player = panel.getByRole('region', { name: '蓝星电台' })
  const play = player.getByRole('button', { name: '收听节目' })
  await expect(play).toBeVisible()
  await expect(player.getByText('正在读取系统声音…')).toHaveCount(0)
  if (await play.isEnabled()) {
    await play.click()
    await expect(player.getByRole('status')).toHaveText('正在播音')
    t.diagnostic('The local Chinese system voice started the recorded interview.')
    await player.getByRole('button', { name: '停止收听' }).click()
    await expect(play).toBeEnabled()
  } else {
    await expect(player.getByText('在系统语音设置中添加中文声音后可收听。')).toBeVisible()
  }
  await expect(player.getByText('你带回了什么？', { exact: true })).toBeVisible()
  await expect(player.getByText('一把沿岸捡的白石子。', { exact: true })).toBeVisible()
  await app.evaluate(({ shell }) => {
    shell.openExternal = async href => { globalThis.openedRiverURL = href }
  })
  await player.getByRole('button', { name: '去观察站看这段河岸' }).click()
  const destination = new URL(await app.evaluate(() => globalThis.openedRiverURL))
  assert.equal(destination.origin, world)
  assert.equal(destination.searchParams.get('place'), reporter.location_id)
  await mkdir(results, { recursive: true })
  await panel.locator('.pages').evaluate(el => el.scrollTo(0, 0))
  await panel.screenshot({ path: path.join(results, 'river-radio.png') })

  await app.evaluate(({ BrowserWindow }) => {
    BrowserWindow.getAllWindows().find(w => w.webContents.getURL().endsWith('#den')).setSize(362, 470)
  })
  await panel.getByRole('button', { name: '参与活动' }).click()
  await panel.getByLabel('选择玩法').selectOption('shore')
  const scope = panel.getByRole('list', { name: '当前可选行动' })
  assert.ok(await scope.getByRole('button').count() > 0)
  assert.ok(await panel.locator('.pages').evaluate(el => el.scrollWidth <= el.clientWidth))
  await panel.screenshot({ path: path.join(results, 'river-activities.png') })
  assert.deepEqual(errors, [])
})

test('the den and pet share a language and keep it after restart', async () => {
  const profile = await mkdtemp(path.join(tmpdir(), 'blue-star-language-'))
  let app
  async function open() {
    app = await electron.launch({
      executablePath,
      args: [desktop, '--lang=en-US', '--user-data-dir=' + profile, '--use-mock-keychain'],
    })
    await expect.poll(() => app.windows().filter(w => w.url().startsWith('file:')).length).toBe(2)
    return app.windows().find(w => w.url().endsWith('#den'))
  }
  try {
    const den = await open()
    await expect(den.getByRole('heading', { name: 'Bring your resident home' })).toBeVisible()
    await den.getByLabel('Pairing invitation').fill('draft invitation')
    await den.getByRole('button', { name: '中文' }).click()
    await expect(den.getByLabel('配对邀请')).toHaveValue('draft invitation')
    await expect(app.windows().find(w => w.url().endsWith('#pet')).locator('html')).toHaveAttribute('lang', 'zh-CN')
    await app.close()
    app = undefined
    const reopened = await open()
    await expect(reopened.getByRole('heading', { name: '接居民回家' })).toBeVisible()
  } finally {
    await app?.close()
    await rm(profile, { recursive: true, force: true })
  }
})
