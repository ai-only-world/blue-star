import { app } from 'electron'
import { autoUpdater } from 'electron-updater'
import { existsSync, readFileSync, renameSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import notes from '../../releases/notes.json'

const enabled = app.isPackaged && existsSync(join(process.resourcesPath, 'app-update.yml'))

export function startUpdates() {
  if (!enabled) return
  autoUpdater.autoDownload = true
  autoUpdater.autoInstallOnAppQuit = true
  autoUpdater.autoRunAppAfterInstall = false
  let checking = false
  let downloaded = false
  autoUpdater.on('update-downloaded', () => { downloaded = true })
  autoUpdater.on('error', error => {
    downloaded = false
    console.warn('桌宠更新暂缓', error.message)
  })
  async function check() {
    if (checking || downloaded) return
    checking = true
    try {
      const update = await autoUpdater.checkForUpdates()
      await update?.downloadPromise
    } catch {
      // The updater emits the error. The next scheduled check retries.
    } finally {
      checking = false
    }
  }
  void check()
  const timer = setInterval(check, 6 * 60 * 60 * 1000)
  timer.unref()
  app.once('before-quit', () => clearInterval(timer))
}

// An installed build carries its own announcement. A download alone cannot show it.
export function installedNotice(directory: string) {
  if (!enabled) return () => null
  const file = join(directory, 'last-release-note')
  const note = notes.find(n => n.component === 'desktop')
  function remember(release: string) {
    writeFileSync(file + '.tmp', release, { mode: 0o600 })
    renameSync(file + '.tmp', file)
  }
  const hadResidentAtLaunch = existsSync(join(directory, 'companion.bin'))
  if (note && !hadResidentAtLaunch && !existsSync(file)) {
    try { remember(note.release) }
    catch (error) { console.warn('未能保存初始桌宠版本', error) }
  }
  return () => {
    if (!note) return null
    try {
      const seen = existsSync(file) ? readFileSync(file, 'utf8') : undefined
      if (seen === note.release) return null
      const upgrading = seen !== undefined || hadResidentAtLaunch
      remember(note.release)
      return upgrading ? note.summary : null
    } catch (error) {
      console.warn('未能保存桌宠更新提示', error)
      return null
    }
  }
}
