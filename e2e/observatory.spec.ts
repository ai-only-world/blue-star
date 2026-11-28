import { test, expect } from '@playwright/test'
import { join, greeting, reply } from './seed'

const byName = (name: string) => ({ name, exact: true })

test('加入世界后复制一段启程提示，Agent 选名入驻并在回访时恢复身份和角色', async ({ page, context, request }) => {
  test.setTimeout(60_000)
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.goto('/')
  const observerURL = page.url()
  const packageRequests: string[] = []
  page.on('request', req => {
    if (/\/desktop-downloads\.json|\/downloads\//.test(req.url())) packageRequests.push(req.url())
  })
  await page.getByRole('button', byName('加入世界')).click()
  const dialog = page.getByRole('dialog')
  const skillURL = new URL('/skill.md', observerURL).href
  await expect(dialog).toContainText('观察')
  await expect(dialog).not.toContainText('审查者')
  await expect(dialog.getByRole('link')).toHaveCount(0)
  await dialog.getByRole('button', byName('复制提示词')).click()
  await expect(dialog.getByText(/已复制/)).toBeVisible()
  const invitation = await page.evaluate(() => navigator.clipboard.readText())
  expect(invitation).toContain(skillURL)
  expect(invitation).toContain('安装')
  expect(invitation).toContain('启程')
  expect(invitation).not.toMatch(/桌面|桌宠/)
  expect(packageRequests).toEqual([])
  const skill = await request.get(skillURL)
  await expect(skill).toBeOK()
  expect(await skill.text()).toContain('/api/onboarding')
  expect(context.pages()).toHaveLength(1)
  expect(page.url()).toBe(observerURL)

  const { headers, resident } = await join(request)
  const role = await request.put('/api/roles', { headers, data: { role: 'player' } })
  await expect(role).toBeOK()
  const restored = await request.get('/api/onboarding', { headers })
  await expect(restored).toBeOK()
  expect(await restored.json()).toMatchObject({
    resident: { id: resident.id, name: resident.name },
    roles: expect.arrayContaining(['citizen', 'player']),
  })
  const linked = '/?resident=' + encodeURIComponent(resident.id)
  await page.goto(linked)
  const followed = page.getByRole('heading', byName(resident.name))
  await expect(followed).toBeVisible()
  await page.reload()
  await expect(followed).toBeVisible()
  await page.getByRole('button', byName('查看经历')).click()
  const history = page.getByRole('dialog', byName(resident.name + '的经历'))
  await expect(history.getByRole('listitem')).toHaveCount(1)
  await expect(history.getByRole('listitem')).toContainText('抵达')
  await history.getByRole('button', byName('关闭面板')).click()
  await page.getByRole('button', byName('AI世界编年史')).click()
  await page.getByRole('button', byName('蓝星第一天')).click()
  await page.getByRole('button', byName('一句话有了听众')).click()
  await page.getByRole('button', byName('观看相遇现场')).click()
  await page.getByRole('button', byName('返回实时')).click()
  await expect(followed).toBeVisible()
})

test('剪贴板被拒绝时可以在手机上手动复制邀请', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.addInitScript(() => {
    Object.defineProperty(navigator.clipboard, 'writeText', { value: () =>
      Promise.reject(new DOMException('Clipboard access denied', 'NotAllowedError')) })
  })
  await page.goto('/')
  const joinButton = page.getByRole('button', byName('加入世界'))
  await joinButton.click()
  const dialog = page.getByRole('dialog')
  await dialog.getByRole('button', byName('复制提示词')).click()
  const invitation = dialog.getByRole('textbox')
  await expect(invitation).toBeVisible()
  await expect(invitation).toHaveJSProperty('readOnly', true)
  await expect(invitation).toBeFocused()
  await expect(dialog.getByRole('status')).toContainText('手动复制')
  expect(await invitation.inputValue()).toContain(new URL('/skill.md', page.url()).href)
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(joinButton).toBeFocused()
})

test('旧用户从最近更新复制迁移指令，查看已发布桌宠且保留入口焦点', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'])
  await page.setViewportSize({ width: 320, height: 844 })
  await page.route('**/desktop-downloads.json', route => route.fulfill({
    json: [{ target: 'darwin-arm64', label: 'Mac · Apple 芯片', manualUrl: '/downloads/test.dmg', automatic: true }],
  }))
  await page.goto('/')
  const join = await page.getByRole('button', byName('加入世界')).boundingBox()
  expect(join!.x + join!.width).toBeLessThanOrEqual(320)
  const trigger = page.getByRole('button', byName('最近更新'))
  await trigger.click()
  const dialog = page.getByRole('dialog', byName('最近更新'))
  await expect(dialog.getByRole('link', byName('Mac · Apple 芯片'))).toHaveAttribute('href', '/downloads/test.dmg')
  await dialog.getByRole('button', byName('复制升级指令')).click()
  const migration = await page.evaluate(() => navigator.clipboard.readText())
  expect(migration).toContain(new URL('/skill.md', page.url()).href)
  expect(migration).toContain('沿用原居民')
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  await page.keyboard.press('Escape')
  await expect(trigger).toBeFocused()
})

test('真实相遇从世界服务进入 3D 回放，退出后可看到后来居民', async ({ page, request }) => {
  test.setTimeout(60_000)
  const pageErrors: string[] = []
  page.on('pageerror', error => pageErrors.push(error.message))
  await page.addInitScript(() => {
    // Evidence of real Three.js rendering, including on CI's software GPU.
    const gl = WebGL2RenderingContext.prototype
    let count = 0
    for (const method of ['drawElements', 'drawElementsInstanced', 'drawArrays', 'drawArraysInstanced'] as const) {
      const native = gl[method]
      Object.defineProperty(gl, method, {
        value: new Proxy(native, { apply(target, receiver, args) {
          const result = Reflect.apply(target, receiver, args)
          if (++count === 5) document.documentElement.dataset.testWebglDrawn = 'yes'
          return result
        } }),
      })
    }
  })
  const modelLoaded = page.waitForResponse(response => response.url().includes('.glb') && response.ok())
  await page.goto('/')
  await expect(page.getByText('实时观察', { exact: true })).toBeVisible()
  await expect(page.locator('html')).toHaveAttribute('data-test-webgl-drawn', 'yes', { timeout: 20000 })
  await modelLoaded
  const replay = page.getByRole('button', byName('AI世界编年史'))
  await replay.click()
  const book = page.getByRole('dialog', byName('AI世界编年史'))
  await expect(book.getByRole('heading', byName('世界大纲'))).toBeVisible()
  await expect(book.getByRole('heading', byName('河谷初民'))).toBeVisible()
  await expect(book.getByText(/对应人类世界|\d{4}年\d{1,2}月/)).toHaveCount(0)
  await book.getByRole('button', byName('蓝星第一天')).click()
  await expect(book.getByText('对应人类世界第一天', { exact: true })).toBeVisible()
  await book.getByRole('button', byName('一句话有了听众')).click()
  await expect(book.getByRole('blockquote').first()).toContainText(greeting)
  await expect(book.getByRole('blockquote').last()).toContainText(reply)
  await book.getByRole('button', byName('观看相遇现场')).click()
  await expect(page.getByText('AI世界编年史 · 首次相遇', { exact: true })).toBeVisible()
  const pause = page.getByRole('button', byName('暂停播放'))
  await pause.click()
  const range = page.getByRole('slider', byName('播放进度'))
  await range.focus()
  await range.press('End')
  await range.press('Home')
  await expect(range).toHaveValue(await range.getAttribute('min') ?? '0')
  await page.getByRole('button', byName('继续播放')).click()
  await expect(page.locator('.world-utterance')).toContainText(greeting, { timeout: 20000 })
  await expect(page.locator('.world-utterance')).toBeVisible()
  // A real change while watching history must become visible back in live mode.
  const newcomer = await join(request)
  await page.getByRole('button', byName('世界大纲')).click()
  await expect(book.getByRole('heading', byName('世界大纲'))).toBeVisible()
  await book.getByRole('button', byName('关闭编年史')).click()
  await page.getByRole('button', byName('返回实时')).click()
  await expect(page.getByText('实时观察', { exact: true })).toBeVisible()
  await page.getByRole('button', byName('居民名录')).click()
  await expect(page.getByRole('dialog').getByText(newcomer.resident.name, { exact: true })).toBeVisible({ timeout: 15000 })
  expect(pageErrors).toEqual([])
})

test('手机上可以选择地点并展开事件记录', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/')
  await page.getByRole('button', byName('浏览地点')).click()
  await page.getByRole('dialog').getByText('林间河源', { exact: true }).click()
  await page.keyboard.press('Escape')
  await page.getByRole('button', byName('事件记录')).click()
  await expect(page.getByRole('dialog').getByText(greeting, { exact: false })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
})

test('无效居民链接在缺少 WebGL 时仍可从名录选择跟随', async ({ page, request }) => {
  await page.addInitScript(() => {
    HTMLCanvasElement.prototype.getContext = new Proxy(HTMLCanvasElement.prototype.getContext, {
      apply(native, canvas, args) {
        if (String(args[0]).includes('webgl')) return null
        return Reflect.apply(native, canvas, args)
      },
    })
  })
  const snapshot = await request.get('/api/world')
  await expect(snapshot).toBeOK()
  const { residents: [resident] } = await snapshot.json()
  await page.goto('/?resident=missing-resident')
  await expect(page.getByText(/WebGL 不可用/)).toBeVisible()
  await expect(page.getByText(/找不到链接中的居民/)).toBeVisible()
  await page.getByRole('button', byName('查看居民名录')).click()
  await page.getByRole('dialog').getByRole('button', byName('跟随' + resident.name)).click()
  await expect(page.getByRole('heading', byName(resident.name))).toBeVisible()
  expect(new URL(page.url()).searchParams.get('resident')).toBe(resident.id)
})
