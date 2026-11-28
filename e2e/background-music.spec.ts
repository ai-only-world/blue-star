import { expect, test } from '@playwright/test'

test('观察站默认安静，三首配乐可以续播、切换和循环', async ({ page }, info) => {
  const requests: string[] = []
  page.on('request', req => { if (req.resourceType() === 'media') requests.push(req.url()) })
  await page.goto('/')
  const music = page.getByRole('group', { name: '背景音乐' })
  const audio = music.locator('audio')
  const position = () => audio.evaluate(el => el.currentTime)
  const next = music.getByRole('button', { name: '下一首背景音乐' })
  await expect(music).toBeVisible()
  await expect(audio).toHaveJSProperty('paused', true)
  expect(requests).toEqual([])

  await music.getByRole('button', { name: '播放背景音乐 · 河谷清晨' }).click()
  await expect.poll(position).toBeGreaterThan(.15)
  await audio.evaluate(el => { el.currentTime = 12 })
  await music.getByRole('button', { name: '暂停背景音乐 · 河谷清晨' }).click()
  const pausedAt = await position()
  await expect(audio).toHaveJSProperty('paused', true)
  await music.getByRole('button', { name: '播放背景音乐 · 河谷清晨' }).click()
  await expect.poll(position).toBeGreaterThan(pausedAt)
  await page.screenshot({ path: info.outputPath('music-desktop.png') })

  await next.click()
  await expect(music.getByRole('button', { name: '暂停背景音乐 · 营地午后' })).toBeVisible()
  await expect.poll(position).toBeGreaterThan(0)
  await audio.evaluate(el => { el.currentTime = el.duration - .2 })
  await expect(music.getByRole('button', { name: '暂停背景音乐 · 蓝星夜色' })).toBeVisible()
  await expect.poll(position).toBeGreaterThan(0)
  await audio.evaluate(el => { el.currentTime = el.duration - .2 })
  await music.getByRole('button', { name: '暂停背景音乐 · 河谷清晨' }).click()
  await page.setViewportSize({ width: 320, height: 690 })
  await next.click()
  await expect(music.getByRole('button', { name: '播放背景音乐 · 营地午后' })).toBeVisible()
  await expect(audio).toHaveJSProperty('paused', true)
  await expect(page.getByRole('button', { name: '加入世界' })).toBeInViewport()
  await page.screenshot({ path: info.outputPath('music-mobile.png') })
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})

test('电台朗读时降低配乐，读完或中途关闭都恢复音量', async ({ page }) => {
  await page.addInitScript(() => {
    // Supply a deterministic local voice on CI. The music and its gain node are real.
    const voice = { lang: 'zh-CN', localService: true }
    let utterance: SpeechSynthesisUtterance
    Object.defineProperty(window, 'SpeechSynthesisUtterance', { value: class {} })
    Object.defineProperty(window, 'speechSynthesis', { value: Object.assign(new EventTarget(), {
      getVoices: () => [voice],
      speak: (line: SpeechSynthesisUtterance) => { utterance = line },
      cancel: () => {},
    }) })
    window.addEventListener('test-finish-line', () => utterance.onend?.call(utterance, new Event('end') as SpeechSynthesisEvent))
    const createGain = AudioContext.prototype.createGain
    AudioContext.prototype.createGain = function () {
      const node = createGain.call(this)
      Object.defineProperty(window, 'soundtrackLevel', { get: () => node.gain.value })
      return node
    }
  })
  await page.route('**/api/life', route => route.fulfill({ json: { entries: [
    { id: 'radio-music', kind: 'radio', title: '河岸晨报', text: '今天河水清澈。', day: 1 },
  ] } }))
  await page.goto('/')
  const music = page.getByRole('group', { name: '背景音乐' })
  await music.getByRole('button', { name: /播放背景音乐/ }).click()
  await expect.poll(() => music.locator('audio').evaluate(el => el.currentTime)).toBeGreaterThan(0)
  const level = () => page.evaluate(() => Reflect.get(window, 'soundtrackLevel') as number)
  const normal = await level()
  expect(normal).toBeGreaterThan(0)
  await page.getByRole('button', { name: '河岸生活', exact: true }).click()
  const reader = page.getByRole('dialog', { name: '河岸生活' })
  await reader.getByRole('button', { name: /河岸晨报/ }).click()
  const listen = reader.getByRole('button', { name: '收听本期' })
  await listen.click()
  await expect.poll(level).toBeLessThan(normal / 2)
  await page.evaluate(() => window.dispatchEvent(new Event('test-finish-line')))
  await expect.poll(level).toBeCloseTo(normal, 2)
  await listen.click()
  await expect.poll(level).toBeLessThan(normal / 2)
  await reader.getByRole('button', { name: '关闭河岸生活' }).click()
  await expect.poll(level).toBeCloseTo(normal, 2)
  await expect(music.locator('audio')).toHaveJSProperty('paused', false)
})
