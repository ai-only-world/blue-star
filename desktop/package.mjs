import { build, Platform, Arch } from 'electron-builder'
import { createHash, randomUUID } from 'node:crypto'
import { createReadStream } from 'node:fs'
import { cp, mkdir, mkdtemp, readFile, readdir, rename, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import path from 'node:path'

const [platform = process.platform, arch = process.arch] = process.argv.slice(2)
if (!['darwin', 'win32'].includes(platform) || !['arm64', 'x64'].includes(arch))
  throw new Error('Build targets: darwin|win32 and arm64|x64')
const mac = platform === 'darwin'
if (mac && process.platform !== 'darwin') throw new Error('Build the Mac distribution on macOS.')
const target = platform + '-' + arch
const base = process.env.PET_UPDATE_BASE_URL
const feed = base ? new URL(base.replace(/\/+$/, '') + '/' + target + '/') : undefined
const local = feed && ['localhost', '127.0.0.1', '[::1]'].includes(feed.hostname)
if (feed && (feed.username || feed.password || feed.search || feed.hash ||
    (feed.protocol !== 'https:' && !(local && feed.protocol === 'http:'))))
  throw new Error('PET_UPDATE_BASE_URL must be a trusted HTTPS release directory (or loopback for testing).')
const publicBuild = Boolean(feed && !local)
if (publicBuild && mac && !(process.env.APPLE_KEYCHAIN_PROFILE || process.env.APPLE_ID || process.env.APPLE_API_KEY))
  throw new Error('Configure Apple notarization for the public Mac release.')
if (publicBuild && !mac && !process.env.PET_WINDOWS_PUBLISHER)
  throw new Error('Set PET_WINDOWS_PUBLISHER to the signer of the public Windows release.')

const pkg = JSON.parse(await readFile('package.json', 'utf8'))
const stem = 'BlueStarPet-' + pkg.version + '-' + target
const destination = path.resolve(process.env.PET_RELEASE_DIR || 'release', target)
const stage = await mkdtemp(path.join(tmpdir(), 'blue-star-package-'))
const appDir = path.join(stage, 'app')
const output = path.join(stage, 'output')
async function publishFile(name, source) {
  const pending = path.join(destination, '.' + randomUUID())
  try {
    await cp(source, pending)
    await rename(pending, path.join(destination, name))
  } finally {
    await rm(pending, { force: true })
  }
}

try {
  await cp('dist', appDir, { recursive: true })
  await writeFile(path.join(appDir, 'package.json'), JSON.stringify({
    name: pkg.name, productName: publicBuild ? '蓝星桌宠' : pkg.productName, description: pkg.description,
    author: 'Blue Star contributors', version: pkg.version, main: 'native/main.cjs',
  }))
  await build({
    projectDir: appDir, publish: 'never',
    targets: (mac ? Platform.MAC : Platform.WINDOWS).createTarget(mac ? ['zip', 'dmg'] : ['nsis'], Arch[arch]),
    config: {
      appId: 'world.bluestar.pet', productName: 'BlueStarPet',
      electronVersion: pkg.devDependencies.electron, electronDist: process.env.ELECTRON_DIST,
      directories: { output }, npmRebuild: false, compression: 'normal',
      artifactName: stem + '.${ext}',
      publish: feed ? { provider: 'generic', url: feed.href } : null,
      forceCodeSigning: publicBuild,
      protocols: [{ name: 'Blue Star resident pairing', schemes: ['bluestar-pet'] }],
      mac: {
        icon: path.resolve('assets/app.icns'), category: 'public.app-category.entertainment',
        identity: publicBuild ? undefined : (process.env.CSC_NAME || '-'), notarize: publicBuild, hardenedRuntime: publicBuild,
        extendInfo: { CFBundleDisplayName: '蓝星桌宠', LSUIElement: true },
      },
      win: {
        icon: path.resolve('assets/app.ico'), executableName: 'BlueStarPet',
        signtoolOptions: publicBuild ? { publisherName: process.env.PET_WINDOWS_PUBLISHER } : undefined,
      },
      nsis: { oneClick: true, perMachine: false, runAfterFinish: false, shortcutName: '蓝星桌宠' },
    },
  })
  const installer = stem + (mac ? '.zip' : '.exe')
  const manual = mac ? stem + '.dmg' : installer
  const artifacts = (await readdir(output)).filter(name => name.startsWith(stem + '.'))
  const hash = createHash('sha256')
  for await (const chunk of createReadStream(path.join(output, installer))) hash.update(chunk)
  const checksum = hash.digest('hex')
  const sidecar = installer + '.sha256'
  await writeFile(path.join(output, sidecar), checksum + '\n')
  artifacts.push(sidecar)
  const channels = feed ? (await readdir(output)).filter(name => /^latest(?:-[\w-]+)?\.yml$/.test(name)) : []
  if (feed && !channels.includes(mac ? 'latest-mac.yml' : 'latest.yml'))
    throw new Error('The builder did not produce the channel metadata for ' + target)
  const release = { target, version: pkg.version, installer, manual, sha256: checksum, automatic: !!feed, public: publicBuild, files: [...artifacts, ...channels] }
  await writeFile(path.join(output, 'release.json'), JSON.stringify(release, null, 2))
  await mkdir(destination, { recursive: true })
  for (const name of [...artifacts, ...channels, 'release.json'])
    await publishFile(name, path.join(output, name))
  console.log('Release ready:', destination)
} finally {
  await rm(stage, { recursive: true, force: true })
}
