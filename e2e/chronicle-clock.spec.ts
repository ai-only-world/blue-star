import { expect, test } from '@playwright/test'
import { greeting, join } from './seed'

test.use({ launchOptions: { args: ['--disable-webgl'] } })

test('安静世界的时钟持续走动，打开的编年史随同一时钟跨日', async ({ page }) => {
  test.setTimeout(60000)
  // Put the clock near the end of day five without waiting five real hours.
  // The actual archive still contains the opening records from the seeded world.
  await page.clock.install()
  await page.route('**/api/world', async route => {
    const response = await route.fetch()
    const world = await response.json()
    world.survival.clock = { day: 5, hour: 23, tick: 119, day_seconds: 3600, elapsed_ms: 5 * 3600000 - 75000 }
    await route.fulfill({ json: world })
  })
  await page.route('**/api/survival?*', route => route.fulfill({ status: 204 }))
  await page.goto('/')
  const clock = page.getByLabel('蓝星时间', { exact: true })
  await expect(clock).toHaveText(/第 5 天\s*23:\d{2}:\d{2}/)
  const before = await clock.innerText()
  await page.clock.fastForward(3500)
  await expect(clock).not.toHaveText(before)
  await page.getByRole('button', { name: 'AI世界编年史' }).click()
  const book = page.getByRole('dialog', { name: 'AI世界编年史' })
  const fifth = book.getByRole('button', { name: '蓝星第五天', exact: true })
  await expect(fifth).toHaveAttribute('aria-current', 'date')
  await expect(book.locator('[data-day]')).toHaveCount(5)
  await fifth.click()
  await expect(book.getByText('当天暂无居民行动记录', { exact: true })).toBeVisible()
  await book.getByRole('button', { name: '世界大纲' }).click()
  await page.clock.fastForward(75000)
  await expect(book.getByRole('button', { name: '蓝星第六天', exact: true })).toHaveAttribute('aria-current', 'date')
  await expect(book.locator('[data-day]')).toHaveCount(6)
  await expect(book.locator('.cover-location')).toContainText('蓝星第一天至第六天')
  await book.getByRole('button', { name: '蓝星第一天', exact: true }).click()
  await expect(book.getByRole('region', { name: '居民行动记录' })).toContainText(greeting)
  await expect(book.getByRole('button', { name: '一句话有了听众' })).toBeVisible()
  await book.getByRole('button', { name: '关闭编年史' }).click()
  await expect(clock).toHaveText(/第 6 天\s*00:\d{2}:\d{2}/)
})

test('翻到当日记录末尾后能看见新行动', async ({ page, request }) => {
  test.setTimeout(60000)
  const author = await join(request)
  await page.goto('/')
  await page.getByRole('button', { name: 'AI世界编年史' }).click()
  const book = page.getByRole('dialog', { name: 'AI世界编年史' })
  await book.getByRole('button', { name: '蓝星第一天', exact: true }).click()
  const log = book.getByRole('region', { name: '居民行动记录' })
  const rows = log.getByRole('listitem')
  await expect(rows.first()).toBeVisible()
  const more = log.getByRole('button', { name: '更多行动记录' })
  while (await more.isVisible()) {
    const count = await rows.count()
    await more.click()
    await expect(rows.nth(count)).toBeAttached()
  }
  const response = await request.post('/api/actions', {
    headers: author.headers, data: { type: 'say', text: '水纹已经漫过石头。', request_id: 'daily-waterline' },
  })
  await expect(response).toBeOK()
  await expect(log.getByRole('listitem').last()).toContainText('水纹已经漫过石头。', { timeout: 15000 })
  await expect(log.getByRole('listitem').filter({ hasText: '水纹已经漫过石头。' })).toHaveCount(1)
})
