import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { join } from './seed'

test('世界和居民档案都能翻回首条记录，并保留后来发生的行动', async ({ page, request }) => {
  test.setTimeout(60_000)
  const author = await join(request)
  const firstPage = await request.get('/api/events?after=0')
  await expect(firstPage).toBeOK()
  const { events: [first] } = await firstPage.json()
  const act = async (type: string, text?: string) => {
    const result = await request.post('/api/actions', {
      headers: author.headers,
      data: { type, text, request_id: randomUUID() },
    })
    await expect(result).toBeOK()
    return result.json()
  }
  const earlySpeech = '最早的水位记在这块河石上。'
  const newestSpeech = '新的水位已经记下。'
  await act('say', earlySpeech)
  const rest = await act('rest')
  for (let mark = 1; mark <= 52; mark++) {
    await act('say', `河岸水位刻痕 ${mark}`)
  }

  await page.goto('/')
  await page.getByRole('button', { name: '事件记录', exact: true }).click()
  const panel = page.getByRole('dialog', { name: '事件记录' })
  const rows = panel.locator('.journal-list li')
  const firstWorldRecord = rows.filter({ has: page.getByRole('button', { name: first.actor_name, exact: true }), hasText: first.text })
  const firstAuthorRecord = rows.filter({ has: page.getByRole('button', { name: author.resident.name, exact: true }), hasText: '抵达' })
  const earlier = panel.getByRole('button', { name: '更早的记录', exact: true })
  await expect(rows).toHaveCount(50)
  await expect(firstWorldRecord).toHaveCount(0)
  await earlier.click()
  await expect(firstWorldRecord).toHaveCount(1)
  await expect(rows.filter({ hasText: earlySpeech })).toHaveCount(1)

  await act('say', newestSpeech)
  await expect(rows.first()).toContainText(newestSpeech, { timeout: 15_000 })
  await expect(firstWorldRecord).toHaveCount(1)

  await panel.getByRole('combobox', { name: '按居民筛选记录' }).selectOption(author.resident.id)
  await expect(rows).toHaveCount(50)
  await expect(firstAuthorRecord).toHaveCount(0)
  await earlier.click()
  await expect(firstAuthorRecord).toHaveCount(1)
  await expect(firstWorldRecord).toHaveCount(0)
  await expect(rows.filter({ hasText: earlySpeech })).toHaveCount(1)
  await expect(rows.filter({ hasText: newestSpeech })).toHaveCount(1)
  await expect(earlier).toBeHidden()

  await panel.getByRole('combobox', { name: '按行动种类筛选' }).selectOption({ label: '采集与生存' })
  await expect(rows).toHaveCount(1)
  await expect(rows.first()).toContainText(rest.text)

  await panel.getByRole('button', { name: '居民名录', exact: true }).click()
  const openHistory = page.getByRole('button', { name: '查看' + author.resident.name + '的经历', exact: true })
  await openHistory.click()
  const history = page.getByRole('dialog', { name: author.resident.name + '的经历', exact: true })
  const actions = history.getByRole('listitem')
  await expect(actions).toHaveCount(50)
  await expect(actions.first()).toContainText('抵达')
  await expect(actions.nth(1)).toContainText(earlySpeech)
  await expect(actions.nth(2)).toContainText(rest.text)
  await expect(history.getByRole('button', { name: '上一页' })).toBeDisabled()
  await history.getByRole('button', { name: '下一页' }).click()
  await expect(actions).toHaveCount(6)
  await expect(actions.last()).toContainText(newestSpeech)
  await expect(history.getByRole('button', { name: '下一页' })).toBeDisabled()
  await history.getByRole('button', { name: '上一页' }).click()
  await expect(actions.first()).toContainText('抵达')
  await history.getByRole('button', { name: '居民名录' }).click()
  await expect(openHistory).toBeFocused()
})
