import { createHash } from 'node:crypto'
import { createReadStream, existsSync, readFileSync, readdirSync, statSync } from 'node:fs'
import { copyFile, mkdir } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { zipSync } from 'fflate'
import type { Plugin } from 'vite'

const targets = {
  'darwin-arm64': 'Mac · Apple 芯片', 'darwin-x64': 'Mac · Intel',
  'win32-x64': 'Windows · x64', 'win32-arm64': 'Windows · ARM64',
}
const root = fileURLToPath(new URL('../desktop/release/', import.meta.url))
const skillDir = fileURLToPath(new URL('../skills/desktop-pet/', import.meta.url))
const skillFile = 'BlueStarPet-Skill.zip'
interface Release {
  target: string; version: string; installer: string; manual: string; sha256: string
  public: boolean; automatic: boolean; files: string[]
}
interface Download {
  target: string; label: string; url: string; manualUrl?: string; version?: string; automatic?: boolean
}

function skillArchive() {
  const files: Record<string, Uint8Array> = {}
  for (const entry of readdirSync(skillDir, { withFileTypes: true })) {
    if (entry.isFile() && !entry.name.startsWith('.'))
      files['blue-star-desktop-pet/' + entry.name] = readFileSync(join(skillDir, entry.name))
  }
  files['blue-star-desktop-pet/sync.py'] = readFileSync(join(skillDir, '../sync.py'))
  return Buffer.from(zipSync(files, { mtime: new Date(2000, 0, 1) }))
}

async function legacyAvailable(url: string) {
  const [archive, checksum] = await Promise.all([
    fetch(url, { method: 'HEAD', signal: AbortSignal.timeout(12000) }),
    fetch(url + '.sha256', { signal: AbortSignal.timeout(12000) }),
  ])
  return archive.ok && checksum.ok && /^[a-f0-9]{64}$/i.test((await checksum.text()).trim())
}

export function desktopDownloads(base?: string): Plugin {
  const published = base?.replace(/\/+$/, '')
  const prefix = published || '/downloads'
  async function descriptor(target: string): Promise<Release | undefined> {
    const path = target + '/release.json'
    let release: Release
    if (published) {
      const res = await fetch(prefix + '/' + path, { signal: AbortSignal.timeout(12000) })
      if (res.status === 404 || (res.ok && res.headers.get('content-type')?.includes('text/html'))) return
      if (!res.ok) throw new Error('无法读取桌宠发行清单 ' + target + ' (' + res.status + ')')
      release = await res.json() as Release
      if (!release.public) throw new Error('远程发行清单包含开发包 ' + target)
    } else {
      if (!existsSync(join(root, path))) return
      release = JSON.parse(readFileSync(join(root, path), 'utf8'))
    }
    if (release.target !== target || !/^[0-9a-f]{64}$/.test(release.sha256) ||
        !release.files.every(f => /^[\w.-]+$/.test(f) && !f.startsWith('.')) ||
        ![release.installer, release.manual, release.installer + '.sha256'].every(f => release.files.includes(f)))
      throw new Error('桌宠发行清单无效 ' + target)
    return release
  }
  async function catalog(development: boolean) {
    const entries: Download[] = []
    const files: string[] = []
    const releases = await Promise.all(Object.keys(targets).map(descriptor))
    for (const [index, [target, label]] of Object.entries(targets).entries()) {
      const release = releases[index]
      if (release && (development || release.public)) {
        const url = prefix + '/' + target + '/'
        entries.push({ target: target.startsWith('win32') ? target + '-setup' : target, label,
          url: url + release.installer, manualUrl: url + release.manual,
          version: release.version, automatic: release.automatic })
        files.push(...[...release.files, 'release.json'].map(f => target + '/' + f))
      }
      // Old Windows skills only understand portable ZIPs. Keep their target distinct from NSIS.
      const zip = 'BlueStarPet-' + target + '.zip'
      if (!entries.some(e => e.target === target)) {
        const available = published
          ? await legacyAvailable(prefix + '/' + zip)
          : existsSync(join(root, zip)) && existsSync(join(root, zip + '.sha256'))
        if (available) {
          entries.push({ target, label, url: prefix + '/' + zip })
          files.push(zip, zip + '.sha256')
        }
      }
    }
    entries.push({ target: 'Skill', label: 'Codex Skill', url: '/downloads/' + skillFile })
    return { entries, files }
  }
  let buildFiles: string[] = []
  return {
    name: 'desktop-downloads',
    configureServer(server) {
      server.middlewares.use(async (req, res, next) => {
        try {
          if (req.method !== 'GET' && req.method !== 'HEAD') return next()
          const path = req.url?.split('?')[0]
          if (path === '/desktop-downloads.json') {
            res.setHeader('Cache-Control', 'no-cache')
            res.setHeader('Content-Type', 'application/json')
            return res.end(req.method === 'HEAD' ? undefined : JSON.stringify((await catalog(true)).entries))
          }
          if (!path?.startsWith('/downloads/')) return next()
          const file = path.slice('/downloads/'.length)
          if (file === skillFile || file === skillFile + '.sha256') {
            const archive = skillArchive()
            const isZip = file === skillFile
            res.setHeader('Content-Type', isZip ? 'application/zip' : 'text/plain')
            return res.end(req.method === 'HEAD' ? undefined : isZip ? archive : createHash('sha256').update(archive).digest('hex') + '\n')
          }
          const [target, asset] = file.split('/')
          const valid = /^[\w.-]+$/
          if (file.split('/').length === 2 && Object.hasOwn(targets, target) && valid.test(asset) && !asset.startsWith('.')) {
            if (!/^(latest[\w-]*\.yml|BlueStarPet-[\w.-]+|release\.json)$/.test(asset)) return next()
          } else if (!Object.keys(targets).some(t => file === 'BlueStarPet-' + t + '.zip' || file === 'BlueStarPet-' + t + '.zip.sha256')) return next()
          const source = join(root, file)
          if (!existsSync(source) || !statSync(source).isFile()) return next()
          res.setHeader('Content-Length', statSync(source).size)
          res.setHeader('Content-Type', file.endsWith('.zip') ? 'application/zip' : 'application/octet-stream')
          if (req.method === 'HEAD') return res.end()
          const stream = createReadStream(source)
          stream.on('error', err => res.destroy(err))
          res.on('close', () => stream.destroy())
          stream.pipe(res)
        } catch (error) { next(error) }
      })
    },
    async generateBundle() {
      const { entries, files } = await catalog(false)
      buildFiles = files
      this.emitFile({ type: 'asset', fileName: 'desktop-downloads.json', source: JSON.stringify(entries) })
      const archive = skillArchive()
      this.emitFile({ type: 'asset', fileName: 'downloads/' + skillFile, source: archive })
      this.emitFile({ type: 'asset', fileName: 'downloads/' + skillFile + '.sha256', source: createHash('sha256').update(archive).digest('hex') + '\n' })
    },
    async writeBundle({ dir }) {
      if (published || !dir) return
      await Promise.all(buildFiles.map(async file => {
        const dest = join(dir, 'downloads', file)
        await mkdir(dirname(dest), { recursive: true })
        await copyFile(join(root, file), dest)
      }))
    },
  }
}
