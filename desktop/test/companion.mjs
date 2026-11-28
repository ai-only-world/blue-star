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
          '--use-mock-keychain',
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
