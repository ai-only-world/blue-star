import { createHash } from 'node:crypto'
import { readFileSync, readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import type { Plugin } from 'vite'
import notes from '../releases/notes.json'

const root = new URL('../', import.meta.url)
const bytes = (path: string) => readFileSync(new URL(path, root))
const digest = (data: Buffer | string) => createHash('sha256').update(data).digest('hex')

export function worldSkills(apiBase: string): Plugin {
  const entry = () => bytes('skill.md').toString().replace('  api-base: "/"', () => '  api-base: ' + JSON.stringify(apiBase))
  function manifest() {
    const readFile = (path: string, url: string, data = bytes(url.slice(1))) => ({ path, url, sha256: digest(data) })
    const packages = [[readFile('SKILL.md', '/skill.md', Buffer.from(entry()))]]
    for (const dir of readdirSync(new URL('skills/', root), { withFileTypes: true })) {
      if (!dir.isDirectory() || !/^[a-z][a-z0-9-]*$/.test(dir.name)) continue
      const prefix = '/skills/' + dir.name + '/'
      const files = readdirSync(new URL('.' + prefix, root), { withFileTypes: true })
        .filter(f => f.isFile() && !f.name.startsWith('.'))
        .map(f => f.name).sort().map(name => readFile(name, prefix + name))
      packages.push(files)
    }
    const skills = Object.fromEntries(packages.map(files => {
      const guide = files.find(f => f.path === 'SKILL.md')
      if (!guide) throw new Error('Missing SKILL.md in skill release')
      const name = bytes(guide.url.slice(1)).toString().match(/^name: ([a-z0-9-]+)$/m)?.[1]
      if (!name) throw new Error('Missing skill name: ' + guide.url)
      const version = digest(files.map(f => f.path + '\t' + f.sha256 + '\n').join(''))
      const note = notes.find(n => n.component === name)
      return [name, { version, files, note: note ?? null }]
    }))
    return JSON.stringify({ schema: 1, notes, updater: readFile('sync.py', '/skills/sync.py'), skills })
  }
  return {
    name: 'world-skill-releases',
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const path = req.url?.split('?')[0]
        if ((path !== '/skill.md' && path !== '/skill-releases.json') || !['GET', 'HEAD'].includes(req.method ?? '')) return next()
        res.setHeader('Content-Type', path === '/skill.md' ? 'text/markdown; charset=utf-8' : 'application/json')
        res.setHeader('Cache-Control', 'no-cache')
        res.end(req.method === 'HEAD' ? undefined : path === '/skill.md' ? entry() : manifest())
      })
    },
    generateBundle() {
      this.addWatchFile(fileURLToPath(new URL('skill.md', root)))
      this.emitFile({ type: 'asset', fileName: 'skill.md', source: entry() })
      this.emitFile({ type: 'asset', fileName: 'skill-releases.json', source: manifest() })
    },
  }
}
