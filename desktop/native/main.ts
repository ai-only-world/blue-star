import {
  app,
  BrowserWindow,
  clipboard,
  dialog,
  ipcMain,
  Menu,
  nativeImage,
  screen,
  shell,
  Tray,
} from 'electron'
import type { Point, Rectangle } from 'electron'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { translate } from '@blue-star/i18n/messages'
import { installedNotice, startUpdates } from './updates'
import { Companion } from './companion'
import type { LifeChoiceAction, PetInstruction } from '@blue-star/world-sdk'
import type { ModelSettings } from '../src/bridge'

let nativeLanguage: 'en' | 'zh-CN' = 'en'
function nativeText(message: string) { return translate(nativeLanguage, message) }

const scheme = 'bluestar-pet'
let incoming = process.argv.find((arg) => arg.startsWith(scheme + '://'))
let pet: BrowserWindow, den: BrowserWindow, tray: Tray, runtime: Companion
let quitting = false
let dragging: { cursor: Point; start: Point } | undefined
let clickThrough = false
let beforeVisit: Point | undefined
let lastKnock = ''
const indexFile = join(__dirname, '../index.html')
const petWidth = 224,
  petHeight = 214

function within(point: Point, area: Rectangle, width: number, height: number) {
  return {
    x: Math.max(area.x, Math.min(area.x + area.width - width, point.x)),
    y: Math.max(area.y, Math.min(area.y + area.height - height, point.y)),
  }
}
function placement() {
  const file = join(app.getPath('userData'), 'position.json')
  if (existsSync(file)) {
    try {
      const p = JSON.parse(readFileSync(file, 'utf8'))
      if (Number.isInteger(p.x) && Number.isInteger(p.y))
        return within(p, screen.getDisplayNearestPoint(p).workArea, petWidth, petHeight)
    } catch {
      /* Old or partial preferences can be replaced by the default position. */
    }
  }
  const a = screen.getPrimaryDisplay().workArea
  return { x: a.x + a.width - petWidth - 40, y: a.y + a.height - petHeight - 24 }
}
function ignore(on: boolean) {
  if (clickThrough === on) return
  clickThrough = on
  pet.setIgnoreMouseEvents(on, on ? { forward: true } : {})
}
function showDen() {
  const b = pet.getBounds(),
    w = den.getBounds()
  const display = screen.getDisplayMatching(b).workArea
  const next = within({ x: b.x - w.width + 48, y: b.y + b.height - w.height }, display, w.width, w.height)
  den.setPosition(next.x, next.y)
  den.show()
  den.focus()
}
async function accept(link: string) {
  try {
    await runtime.pair(link)
    pet.showInactive()
    den.hide()
  } catch (e) {
    showDen()
    await dialog.showMessageBox(den, { type: 'info', message: nativeText(e instanceof Error ? e.message : '配对失败。') })
  }
}
function lockNavigation(window: BrowserWindow) {
  window.webContents.on('will-navigate', (event) => event.preventDefault())
  window.webContents.setWindowOpenHandler(() => ({ action: 'deny' }))
  window.webContents.session.setPermissionRequestHandler((_contents, _permission, respond) => respond(false))
}
// A transparent, ignored macOS window does not always get mouse-enter events
// after another app takes focus. Sample the OS cursor and ask the renderer
// to test the actual sprite alpha. No frame rendering or IPC while idle.
function trackCursor() {
  let previous: Point | undefined
  let bounds = pet.getBounds()
  pet.on('move', () => {
    bounds = pet.getBounds()
    previous = undefined
  })
  const sample = () => {
    if (quitting || pet.isDestroyed()) return
    let near = false
    if (pet.isVisible()) {
      const p = screen.getCursorScreenPoint(),
        x = p.x - bounds.x,
        y = p.y - bounds.y
      near = x >= -90 && y >= -90 && x < bounds.width + 90 && y < bounds.height + 90
      if (x >= 0 && y >= 0 && x < bounds.width && y < bounds.height) {
        if (!previous || previous.x !== x || previous.y !== y) {
          pet.webContents.send('pet:cursor', { x, y })
          previous = { x, y }
        }
      } else if (previous) {
        previous = undefined
        pet.webContents.send('pet:cursor', null)
      }
    }
    setTimeout(sample, near ? 24 : 110).unref()
  }
  sample()
}
function windows() {
  const webPreferences = {
    preload: join(__dirname, 'preload.cjs'),
    contextIsolation: true,
    sandbox: true,
    nodeIntegration: false,
  }
  pet = new BrowserWindow({
    ...placement(),
    width: petWidth,
    height: petHeight,
    frame: false,
    transparent: true,
    backgroundColor: '#00000000',
    hasShadow: false,
    alwaysOnTop: true,
    skipTaskbar: true,
    resizable: false,
    show: false,
    acceptFirstMouse: true,
    webPreferences,
    title: nativeText('蓝星桌宠'),
  })
  pet.setAlwaysOnTop(true, 'floating')
  if (process.platform === 'darwin') pet.setVisibleOnAllWorkspaces(true, { visibleOnFullScreen: false })
  den = new BrowserWindow({
    width: 402,
    height: 592,
    minWidth: 362,
    minHeight: 470,
    show: false,
    backgroundColor: '#f6f0e2',
    webPreferences,
    title: nativeText('蓝星 · 居民手记'),
    autoHideMenuBar: true,
  })
  for (const win of [pet, den]) lockNavigation(win)
  const takeNotice = installedNotice(app.getPath('userData'))
  const showNotice = () => {
    if (!den.isVisible() || den.webContents.isLoadingMainFrame()) return
    const notice = takeNotice()
    if (notice) den.webContents.send('pet:release-note', notice)
  }
  den.on('show', showNotice)
  den.webContents.on('did-finish-load', showNotice)
  den.on('hide', () => den.webContents.send('pet:release-note', null))
  den.on('close', (event) => {
    if (!quitting) {
      event.preventDefault()
      den.hide()
    }
  })
  pet.on('close', (event) => {
    if (!quitting) {
      event.preventDefault()
      pet.hide()
    }
  })
  pet.on('ready-to-show', () => {
    ignore(true)
    pet.showInactive()
    trackCursor()
  })
  den.on('ready-to-show', () => {
    if (!runtime.view.paired && !incoming) showDen()
  })
  void pet.loadFile(indexFile, { hash: 'pet' })
  void den.loadFile(indexFile, { hash: 'den' })
  tray = new Tray(
    nativeImage.createFromPath(join(__dirname, '../icon.png')).resize({ width: 20, height: 20 }),
  )
  updateMenu()
  tray.on('click', showDen)
  screen.on('display-removed', () => {
    const p = placement()
    pet.setPosition(p.x, p.y)
  })
}
function updateMenu() {
  tray.setToolTip(nativeText('蓝星桌宠'))
  tray.setContextMenu(
    Menu.buildFromTemplate([
      { label: nativeText('打开小窝'), click: showDen },
      { label: nativeText('显示 / 收起桌宠'), click: () => (pet.isVisible() ? pet.hide() : pet.showInactive()) },
      { type: 'separator' },
      { label: nativeText('退出蓝星桌宠'), click: () => app.quit() },
    ]),
  )
}
function handlers() {
  ipcMain.handle('pet:view', () => runtime.view)
  ipcMain.handle('pet:pair', (_event, link: string) => runtime.pair(link))
  ipcMain.handle('pet:invite', () => runtime.invite())
  ipcMain.handle('pet:command', (_event, value: PetInstruction) => runtime.command(value))
  ipcMain.handle('pet:life-action', (_event, action: LifeChoiceAction) => runtime.lifeAction(action))
  ipcMain.handle('pet:model', (_event, value: ModelSettings) => runtime.configure(value))
  ipcMain.handle('pet:unlink', () => runtime.unlink())
  ipcMain.handle('pet:bottles', () => runtime.bottles())
  ipcMain.handle('pet:reports', () => runtime.reports())
  ipcMain.handle('pet:complaint', (_event,input) => runtime.complaint(input))
  ipcMain.handle('pet:biography', (_event,id: string) => runtime.biography(id))
  ipcMain.handle('pet:remember', (_event,item) => runtime.remember(item))
  ipcMain.handle('pet:successor', () => runtime.successor())
  ipcMain.handle('pet:record', (_event,kind: 'item'|'event'|'resident',id: string) => shell.openExternal(runtime.recordLink(kind,id)))
  ipcMain.handle('pet:refresh', () => runtime.refresh())
  ipcMain.handle('pet:station', (_event, place?: string) => shell.openExternal(runtime.station(place)))
  ipcMain.handle('pet:copy', (_event, value: string) => clipboard.writeText(value))
  ipcMain.on('pet:language', (event, value) => {
    if (event.sender !== den.webContents || (value !== 'en' && value !== 'zh-CN')) return
    nativeLanguage = value
    updateMenu()
  })
  ipcMain.on('pet:panel', (_event, open: boolean) => (open ? showDen() : den.hide()))
  ipcMain.on('pet:pointer', (event, interactive: boolean) => {
    if (event.sender === pet.webContents && !dragging) ignore(!interactive)
  })
  ipcMain.on('pet:drag', (event, phase: string) => {
    if (event.sender !== pet.webContents) return
    if (phase === 'start') {
      dragging = { cursor: screen.getCursorScreenPoint(), start: pet.getBounds() }
      ignore(false)
      return
    }
    if (!dragging) return
    const p = screen.getCursorScreenPoint()
    const point = within(
      { x: dragging.start.x + p.x - dragging.cursor.x, y: dragging.start.y + p.y - dragging.cursor.y },
      screen.getDisplayNearestPoint(p).workArea,
      petWidth,
      petHeight,
    )
    pet.setPosition(point.x, point.y)
    if (phase === 'end') {
      dragging = undefined
      writeFileSync(join(app.getPath('userData'), 'position.json'), JSON.stringify(point))
    }
  })
}

if (!app.requestSingleInstanceLock()) {
  app.quit()
} else {
  app.on('open-url', (event, url) => {
    event.preventDefault()
    if (runtime) void accept(url)
    else incoming = url
  })
  app.on('second-instance', (_event, argv) => {
    const link = argv.find((arg) => arg.startsWith(scheme + '://'))
    if (runtime) {
      if (link) void accept(link)
      else showDen()
    } else if (link) incoming = link
  })
  app.on('activate', () => {
    if (den) showDen()
  })
  app.on('before-quit', () => {
    quitting = true
    runtime?.stop()
  })
  void app
    .whenReady()
    .then(async () => {
      // The distributed macOS bundle declares the scheme in Info.plist. On
      // Windows the portable app registers its current executable on first run.
      if (app.isPackaged) app.setAsDefaultProtocolClient(scheme)
      else if (process.defaultApp && process.platform === 'win32')
        app.setAsDefaultProtocolClient(scheme, process.execPath, [resolve(process.argv[1])])
      nativeLanguage = /^zh\b/i.test(app.getLocale()) ? 'zh-CN' : 'en'
      runtime = new Companion(join(app.getPath('userData'), 'companion.bin'), (value) => {
        const visit = value.state?.visit
        if (pet && !pet.isDestroyed()) {
          if (visit?.here && !beforeVisit) {
            const b = pet.getBounds()
            beforeVisit = { x: b.x, y: b.y }
            const area = screen.getDisplayMatching(b).workArea
            const guest = visit.guest.id === value.state?.observation.self.id
            pet.setPosition(guest ? area.x + area.width - petWidth : area.x, b.y)
          } else if (!visit?.here && beforeVisit) {
            const pos = within(beforeVisit, screen.getDisplayNearestPoint(beforeVisit).workArea, petWidth, petHeight)
            pet.setPosition(pos.x, pos.y)
            beforeVisit = undefined
          }
          if (visit?.here && visit.phase === 'knocking' && visit.host.id === value.state?.observation.self.id && lastKnock !== visit.id) {
            lastKnock = visit.id
            shell.beep()
          }
        }
        for (const w of [pet, den]) if (w && !w.isDestroyed()) w.webContents.send('pet:update', value)
      })
      handlers()
      windows()
      runtime.start()
      startUpdates()
      if (incoming) {
        const url = incoming
        await accept(url)
        incoming = undefined
      }
    })
    .catch((e) => {
      dialog.showErrorBox(nativeText('无法打开蓝星桌宠'), nativeText(e instanceof Error ? e.message : '初始化失败。'))
      app.quit()
    })
}
