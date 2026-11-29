// Exercise the two independently paired desktops, the third resident's Agent,
// and the public observatory against one disposable world.
import test from 'node:test'
import assert from 'node:assert/strict'
import { spawn, execFileSync } from 'node:child_process'
import { once } from 'node:events'
import { mkdir, mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import path from 'node:path'
import net from 'node:net'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'
import { DatabaseSync } from 'node:sqlite'
import { randomUUID } from 'node:crypto'
import { _electron as electron, chromium, expect } from '@playwright/test'
import { createWorldClient, createResidentToken } from '../../packages/world-sdk/dist/index.js'

const desktop = fileURLToPath(new URL('..', import.meta.url))
const repo = path.dirname(desktop)
async function freePort() {
  const socket = net.createServer()
  socket.listen(0, '127.0.0.1')
  await once(socket, 'listening')
  const port = socket.address().port
  await new Promise((resolve) => socket.close(resolve))
  return port
}

test(
  'two households visit, teach, inherit and remember a third generation',
  { timeout: 150000 },
  async (t) => {
    const tmp = await mkdtemp(path.join(tmpdir(), 'blue-star-inheritance-'))
    const results = path.join(desktop, 'test-results')
    await mkdir(results, { recursive: true })
    const world = 'http://127.0.0.1:' + (await freePort())
    const port = await freePort()
    const station = 'http://127.0.0.1:' + port
    const bin = path.join(tmp, process.platform === 'win32' ? 'world.exe' : 'world')
    execFileSync('go', ['build', '-o', bin, '.'], { cwd: path.join(repo, 'server') })
    const db = path.join(tmp, 'world.db')
    const server = spawn(bin, [], {
      env: { ...process.env, ADDR: new URL(world).host, DB_PATH: db, WORLD_DAY_SECONDS: '24' },
    })
    const web = spawn(
      process.execPath,
      ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', String(port), '--strictPort'],
      { cwd: path.join(repo, 'web'), env: { ...process.env, VITE_DEV_API_TARGET: world } },
    )
    const stopped = [once(server, 'exit'), once(web, 'exit')]
    const apps = []
    let browser
    t.after(async () => {
      if (browser) await browser.close()
      await Promise.all(apps.map((app) => app.close().catch(() => {})))
      server.kill()
      web.kill()
      await Promise.all(stopped)
      await rm(tmp, { recursive: true, force: true })
    })
    const client = createWorldClient(world)
    await expect
      .poll(() =>
        client
          .snapshot()
          .then(() => true)
          .catch(() => false),
      )
      .toBe(true)
    async function born() {
      const key = createResidentToken(),
        api = client.resident(key)
      const arrival = await api.onboarding()
      const resident = await api.join(arrival.names[0])
      return {
        key,
        api,
        resident,
        act: (type, target, text) => api.act({ type, target, text, request_id: randomUUID() }),
      }
    }
    const a = await born(),
      b = await born(),
      c = await born()
    for (const actor of [a, b, c])
      for (const material of ['wood', 'fiber']) await actor.act('gather', material)
    await a.act('take', 'shoal-pebble')
    const original = (await a.act('work_make', 'lash', '柳湾浮篮')).target
    await a.act('work_test', original, '0')
    await a.act('move', 'bend')
    await a.act('move', 'shoal')
    await c.act('move', 'bend')
    async function home(actor) {
      const code = await client.pet(actor.key).invite()
      const link = new URL('bluestar-pet://pair')
      link.search = new URLSearchParams({ world, station, resident: actor.resident.id })
      link.hash = code.code
      const app = await electron.launch({
        executablePath: process.env.PET_EXECUTABLE || createRequire(import.meta.url)('electron'),
        args: [
          ...(process.env.PET_EXECUTABLE ? [] : [desktop]),
          '--user-data-dir=' + path.join(tmp, actor.resident.id),
          '--lang=zh-CN', '--use-mock-keychain',
        ],
      })
      apps.push(app)
      await expect.poll(() => app.windows().filter((p) => p.url().startsWith('file:')).length).toBe(2)
      const panel = app.windows().find((w) => w.url().endsWith('#den'))
      const pet = app.windows().find((w) => w.url().endsWith('#pet'))
      const errors = []
      for (const page of [panel, pet]) page.on('pageerror', (e) => errors.push(e.message))
      t.after(() => assert.deepEqual(errors, []))
      await panel.getByLabel('配对邀请', { exact: true }).fill(link.href)
      await panel.getByRole('button', { name: '接到桌面' }).click()
      await expect(panel.getByRole('heading', { name: actor.resident.name, exact: true })).toBeVisible()
      const refresh = () => panel.evaluate(() => window.pet.refresh())
      const choice = async (type, target, text) => {
        await refresh()
        return panel.evaluate((v) => window.pet.lifeAction(v), { type, target, text })
      }
      return { panel, pet, refresh, choice }
    }
    const teacher = await home(a),
      pupil = await home(b)
    async function knock() {
      await teacher.panel.getByLabel('去谁家坐坐？').selectOption(b.resident.id)
      await teacher.panel.getByRole('button', { name: '出发敲门' }).click()
      await expect(teacher.panel.getByText('正在等' + b.resident.name + '开门')).toBeVisible()
      await pupil.refresh()
    }
    await knock()
    await pupil.panel.getByRole('button', { name: '开门', exact: true }).click()
    await expect(pupil.pet.getByRole('button', { name: a.resident.name + '正在做客' })).toBeVisible()
    await teacher.refresh()
    await expect(teacher.pet.getByRole('button', { name: /叫它回来/ })).toBeVisible()
    await pupil.pet.screenshot({
      path: path.join(results, 'visiting-pair.png'),
      omitBackground: true,
      animations: 'disabled',
    })
    await teacher.panel.getByLabel('随身带着的物件').selectOption(original)
    await teacher.panel.getByRole('button', { name: '拿给朋友看' }).click()
    await expect(teacher.panel.getByText('我拿出了「柳湾浮篮」。')).toBeVisible()
    await pupil.refresh()
    await expect(pupil.panel.getByText(a.resident.name + '拿出了「柳湾浮篮」。')).toBeVisible()
    await teacher.panel.getByRole('button', { name: '约在柳湾', exact: true }).click()
    await expect
      .poll(() => a.api.observe().then((o) => o.self.location_id), { timeout: 25000 })
      .toBe('bend')
    await teacher.refresh()
    await pupil.refresh()
    await teacher.panel.getByLabel('随身带着的物件').selectOption('shoal-pebble')
    await teacher.panel.getByRole('button', { name: '当面送给' + b.resident.name }).click()
    await expect
      .poll(() => b.api.observe().then((o) => o.inventory.map((i) => i.id)))
      .toContain('shoal-pebble')
    await pupil.panel.getByRole('button', { name: /一起去工坊学艺/ }).click()
    await expect(pupil.panel.getByLabel('选择玩法')).toHaveValue('work')
    const lesson = (await pupil.choice('work_ask', original)).target
    await teacher.choice('work_teach', lesson)
    await teacher.panel.getByRole('button', { name: '叫它回家', exact: true }).click()
    await expect(teacher.panel.getByRole('button', { name: '出发敲门' })).toBeVisible()
    await pupil.refresh()
    await expect(pupil.pet.locator('.guest-figure')).toHaveCount(0)
    if (process.platform !== 'win32') {
      await knock()
      await expect(pupil.pet.getByRole('button', { name: /在敲门/ })).toBeVisible()
      // Shorten this local invitation, then remove the world connection from
      // both desktops. Neither can receive a server-side dismissal.
      const clock = new DatabaseSync(db)
      clock.exec('PRAGMA busy_timeout=5000')
      clock
        .prepare("UPDATE desktop_visits SET host_until=? WHERE phase='knocking'")
        .run(Date.now() + 2200)
      clock.close()
      await Promise.all([teacher.refresh(), pupil.refresh()])
      server.kill('SIGSTOP')
      try {
        await expect(pupil.pet.getByRole('button', { name: /在敲门/ })).toHaveCount(0)
        await expect(teacher.pet.locator('.river-door')).toHaveCount(0)
      } finally {
        server.kill('SIGCONT')
      }
    }
    const letter = (
      await teacher.choice('legacy_seal', b.resident.id + '/' + original, '愿你记得第一次试水。')
    ).target
    await teacher.choice('legacy_words', undefined, '我记得柳湾那个晴天。')
    // Put this isolated fixture on the brink. Death itself runs exclusively
    // through six decisions on the genuine one-second world-hour clock.
    const fixture = new DatabaseSync(db)
    fixture.exec('PRAGMA busy_timeout=5000')
    fixture.prepare('UPDATE vitals SET hunger=100,thirst=100 WHERE resident_id=?').run(a.resident.id)
    fixture.close()
    let last = -1
    for (let round = 0; round < 6; round++) {
      await expect.poll(() => client.survival().then((s) => s.clock.tick)).toBeGreaterThan(last)
      const event = await teacher.choice('vital_wait')
      assert.equal(event.type, 'vital_wait')
      last = (await client.survival()).clock.tick
    }
    await expect(teacher.panel.getByRole('region', { name: '居民纪念册' })).toBeVisible()
    await teacher.panel.getByLabel('挑一件陈列在桌边').selectOption(original)
    await teacher.panel.getByRole('button', { name: '留在桌边' }).click()
    await expect(teacher.pet.getByRole('button', { name: '柳湾浮篮' })).toBeVisible()
    await pupil.panel.getByRole('button', { name: '小窝', exact: true }).click()
    await pupil.refresh()
    await expect(pupil.panel.getByText('留给你的信物')).toBeVisible()
    await expect(pupil.panel.getByText('请到柳湾领取。', { exact: false })).toBeVisible()
    await pupil.choice('legacy_claim', letter)
    const copy = (await pupil.choice('work_reproduce', lesson, '小满的浮篮')).target
    await pupil.choice('work_test', copy, '0')
    const thirdLesson = (await c.act('work_ask', copy)).target
    await pupil.choice('work_teach', thirdLesson)
    const lastPiece = (await c.act('work_reproduce', thirdLesson, '下游的浮篮')).target
    const lineage = await client.itemHistory(lastPiece)
    assert.deepEqual(
      lineage.lineage.map((g) => g.maker.id),
      [a, b, c].map((actor) => actor.resident.id),
    )
    browser = await chromium.launch()
    const page = await browser.newPage({ locale: 'zh-CN', viewport: { width: 1050, height: 740 } })
    await page.goto(station + '/?resident=' + a.resident.id)
    await expect(page.getByRole('dialog', { name: '河岸档案' })).toContainText('居民纪念册')
    await expect(page.getByRole('dialog', { name: '河岸档案' })).toContainText('我记得柳湾那个晴天。')
    await page.screenshot({ path: path.join(results, 'biography.png') })
    await page.goto(station + '/?item=' + lastPiece)
    await expect(page.getByRole('dialog', { name: '河岸档案' }).locator('.generation')).toHaveCount(3)
    await page.setViewportSize({ width: 390, height: 760 })
    await page.screenshot({ path: path.join(results, 'lineage-mobile.png') })
    await teacher.panel.getByRole('button', { name: '让一位新居民启程' }).click()
    await expect
      .poll(async () => {
        const id = await teacher.panel.evaluate(
          async () => (await window.pet.view()).state?.observation.self.id,
        )
        return Boolean(id && id !== a.resident.id)
      })
      .toBe(true)
    await expect(
      teacher.panel.getByRole('button', { name: '翻阅' + a.resident.name + '的纪念册 ↗' }),
    ).toBeVisible()
  },
)
