import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { join } from './seed'

test('观察站呈现当地产生的营地、部落和居民约定', async ({ page, request }) => {
  const founder = await join(request)
  const observation = await request.get('/api/observe', { headers: founder.headers })
  await expect(observation).toBeOK()
  const { location } = await observation.json()
  const tribe = '河边种子社'
  const agreement = '谁取走最后一份浆果，谁在河岸留下消息。'
  const act = async (type: string, fields: { target?: string; text?: string } = {}) => {
    const response = await request.post('/api/actions', {
      headers: founder.headers,
      data: { type, ...fields, request_id: randomUUID() },
    })
    await expect(response).toBeOK()
  }

  for (let contribution = 0; contribution < 3; contribution++) {
    await act('gather', { target: 'wood' })
    await act('build')
  }
  await act('gather', { target: 'berries' })
  await act('deposit', { target: 'berries' })
  await act('found_tribe', { text: tribe })
  await act('propose_rule', { text: agreement })

  await page.goto('/')
  await expect(page.getByLabel('蓝星时间', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: '营地与部落', exact: true }).click()
  const panel = page.getByRole('dialog', { name: '营地与部落' })
  const camp = panel.getByRole('article').filter({ has: page.getByRole('heading', { name: location.name + '营地' }) })
  await expect(camp.getByRole('meter', { name: '营地营建进度' })).toHaveAttribute('value', '3')
  await expect(camp.getByRole('listitem').filter({ hasText: '浆果' }).first()).toHaveText(/浆果\s*1/)
  await expect(panel.getByRole('heading', { name: tribe, exact: true })).toBeVisible()
  await expect(panel.getByText(agreement, { exact: true })).toBeVisible()

  await page.keyboard.press('Escape')
  await page.setViewportSize({width:390,height:844})
  await page.getByRole('button', { name: 'AI世界编年史' }).click()
  const book = page.getByRole('dialog', { name: 'AI世界编年史' })
  await book.getByRole('button', { name:'蓝星第一天', exact:true }).click()
  await book.getByRole('button', { name:'河边有了营地', exact:true }).click()
  await expect(book.getByRole('listitem')).toHaveCount(3)
  await expect(book.getByRole('listitem').last()).toContainText('营地已建成')
  await book.getByRole('button', { name:/下一章.*部落的第一条约定/ }).click()
  await expect(book.getByRole('article')).toContainText(agreement)
  await expect(book.getByRole('article')).toContainText(tribe)
  await book.getByRole('button', { name:'世界大纲', exact:true }).click()
  await book.getByRole('button', { name:'蓝星第一天', exact:true }).click()
  await book.getByRole('button', { name:'一句话有了听众', exact:true }).click()
  await book.getByRole('button', { name:'观看相遇现场', exact:true }).click()
  await expect(page.getByLabel('蓝星时间', { exact: true })).toBeHidden()
  await expect(page.getByRole('button', { name: '营地与部落', exact: true })).toBeHidden()
  await page.getByRole('button', { name: '返回实时' }).click()
  await expect(page.getByLabel('蓝星时间', { exact: true })).toBeVisible()
})
