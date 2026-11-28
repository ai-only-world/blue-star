import { test, expect } from '@playwright/test'
import { join, greeting } from './seed'

const byName = (name: string) => ({ name, exact: true })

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
  const replay = page.getByRole('button', byName('回看首次相遇'))
  await replay.click()
  const pause = page.getByRole('button', byName('暂停回放'))
  await pause.click()
  const range = page.getByRole('slider', byName('回放进度'))
  await range.focus()
  await range.press('End')
  await range.press('Home')
  await expect(range).toHaveValue(await range.getAttribute('min') ?? '0')
  await page.getByRole('button', byName('继续回放')).click()
  await expect(page.locator('.world-utterance')).toContainText(greeting, { timeout: 20000 })
  await expect(page.locator('.world-utterance')).toBeVisible()
  // A real change while watching history must become visible back in live mode.
  await join(request, '新来的芦花')
  await page.getByRole('button', byName('返回实时')).click()
  await expect(page.getByText('实时观察', { exact: true })).toBeVisible()
  await page.getByRole('button', byName('居民名录')).click()
  await expect(page.getByText('新来的芦花', { exact: true }).last()).toBeVisible({ timeout: 15000 })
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

test('图形环境不可用时仍能读取同一世界的居民', async ({ page }) => {
  await page.addInitScript(() => {
    HTMLCanvasElement.prototype.getContext = new Proxy(HTMLCanvasElement.prototype.getContext, {
      apply(native, canvas, args) {
        if (String(args[0]).includes('webgl')) return null
        return Reflect.apply(native, canvas, args)
      },
    })
  })
  await page.goto('/')
  await expect(page.getByText(/WebGL 不可用/)).toBeVisible()
  await page.getByRole('button', byName('居民名录')).click()
  await expect(page.getByRole('dialog').getByText('松石', { exact: true })).toBeVisible()
  await expect(page.getByRole('dialog').getByText('柳叶', { exact: true })).toBeVisible()
})
