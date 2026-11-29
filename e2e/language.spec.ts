import { expect, test } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { join } from './seed'

test.use({ locale: 'en-US' })

test('switches the observatory language and keeps resident speech in its original language', async ({ page, request }) => {
  const { headers } = await join(request)
  const greeting = '正在连接世界服务…'
  await expect(await request.post('/api/actions', {
    headers, data: { request_id: randomUUID(), type: 'say', text: greeting },
  })).toBeOK()
  await page.goto('/?place=shoal')
  await expect(page.locator('html')).toHaveAttribute('lang', 'en')
  await expect(page.getByRole('heading', { name: 'Pebble Shoal' })).toBeVisible()
  await page.getByRole('button', { name: 'Event log', exact: true }).click()
  await expect(page.getByRole('dialog')).toContainText(greeting)
  await expect(page.getByRole('dialog')).toContainText('Arrived at')
  await page.getByRole('button', { name: 'Close panel' }).click()
  await page.getByRole('button', { name: '中文' }).click()
  await expect(page.getByRole('heading', { name: '卵石浅滩' })).toBeVisible()
  await page.setViewportSize({ width: 390, height: 760 })
  await page.reload()
  await expect(page.locator('html')).toHaveAttribute('lang', 'zh-CN')
  await expect(page.getByRole('button', { name: 'English' })).toBeInViewport({ ratio: 1 })
  await page.getByRole('button', { name: 'English' }).click()
  await page.getByRole('button', { name: 'Join world' }).click()
  await expect(page.locator('#invite-message')).toHaveValue(/install the Blue Star World skill/)
})
