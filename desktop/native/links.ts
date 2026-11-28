export function serviceURL(raw: string): string {
  let url: URL
  try {
    url = new URL(raw)
  } catch {
    throw new Error('地址格式不正确。')
  }
  const local = ['127.0.0.1', '[::1]', 'localhost'].includes(url.hostname)
  if (
    !(url.protocol === 'https:' || (url.protocol === 'http:' && local)) ||
    url.username ||
    url.password ||
    url.search ||
    url.hash
  ) {
    throw new Error('服务地址须为 HTTPS，本机服务也可以使用 HTTP。')
  }
  return url.href.replace(/\/+$/, '')
}
export function pairingLink(world: string, station: string, code: string, resident: string) {
  const url = new URL('bluestar-pet://pair')
  url.searchParams.set('world', world)
  url.searchParams.set('station', station)
  url.searchParams.set('resident', resident)
  url.hash = code
  return url.href
}
export function readInvitation(input: string) {
  let url: URL
  try {
    url = new URL(input.trim())
  } catch {
    throw new Error('请粘贴 Codex 或另一台桌宠提供的完整配对邀请。')
  }
  const code = url.hash.slice(1).toUpperCase()
  if (url.protocol !== 'bluestar-pet:' || url.host !== 'pair' || !/^[A-Z2-7]{26}$/.test(code)) {
    throw new Error('配对邀请格式不正确。')
  }
  const world = serviceURL(url.searchParams.get('world') ?? '')
  const station = serviceURL(url.searchParams.get('station') ?? world)
  return { world, station, code, residentID: url.searchParams.get('resident') }
}
