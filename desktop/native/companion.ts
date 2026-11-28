import { existsSync, readFileSync, renameSync, writeFileSync } from 'node:fs'
import { randomUUID } from 'node:crypto'
import { safeStorage } from 'electron'
import { createResidentToken, createWorldClient, WorldAPIError } from '@blue-star/world-sdk'
import type { PetCommand, PetInstruction, PetState, Resident } from '@blue-star/world-sdk'
import type { DesktopView, ModelSettings } from '../src/bridge'
import { decide } from './planner'
import { modelTurn } from './model'
import { pairingLink, readInvitation, serviceURL } from './links'

interface Connection {
  world: string
  station: string
  token: string
  code?: string
  resident?: Resident
  pending?: PetCommand
}
interface Archive {
  connection?: Connection
  model: ModelSettings
}

export class Companion {
  private archive: Archive = { model: { url: '', name: '' } }
  private snapshot?: PetState
  private message = ''
  private offline = false
  private running = false
  private pairing = false
  private stopped = false
  private timer?: ReturnType<typeof setTimeout>

  constructor(
    private file: string,
    private notify: (view: DesktopView) => void,
  ) {
    if (existsSync(file)) {
      // Never overwrite an unreadable identity with a newly generated one.
      this.archive = JSON.parse(safeStorage.decryptString(readFileSync(file)))
    }
  }
  get view(): DesktopView {
    const c = this.archive.connection,
      m = this.archive.model
    return {
      paired: !!c?.resident,
      world: c?.world,
      name: c?.resident?.name,
      state: this.snapshot,
      error: this.message,
      offline: this.offline,
      model: { url: m.url, name: m.name, hasKey: !!m.key },
    }
  }
  private save() {
    if (!safeStorage.isEncryptionAvailable()) throw new Error('系统密钥库未解锁，暂时无法保存桌宠身份。')
    writeFileSync(this.file + '.tmp', safeStorage.encryptString(JSON.stringify(this.archive)), {
      mode: 0o600,
    })
    renameSync(this.file + '.tmp', this.file)
  }
  private api(c: Connection) {
    return createWorldClient(c.world).pet(c.token)
  }
  private credentials() {
    const c = this.archive.connection
    if (!c?.resident) throw new Error('请先连接居民。')
    return c
  }
  private emit() {
    this.notify(this.view)
  }
  private schedule(ms: number) {
    clearTimeout(this.timer)
    if (!this.stopped)
      this.timer = setTimeout(() => {
        void this.tick()
      }, ms)
  }
  start() {
    this.schedule(50)
  }
  stop() {
    this.stopped = true
    clearTimeout(this.timer)
  }

  private async redeem(c: Connection) {
    if (!c.code) return
    const resident = await this.api(c).pair(c.code, AbortSignal.timeout(10000))
    c.resident = resident
    delete c.code
    this.save()
  }
  async pair(input: string) {
    const invite = readInvitation(input)
    if (this.pairing) throw new Error('正在连接这份邀请。')
    const current = this.archive.connection
    if (current?.resident && current.world === invite.world && current.resident.id === invite.residentID)
      return
    if (this.archive.connection?.resident)
      throw new Error('已连接居民。要连接另一位，请先在设置中解除本机配对。')
    this.pairing = true
    try {
      const prior = this.archive.connection
      const c =
        prior?.code === invite.code && prior.world === invite.world
          ? prior
          : { ...invite, token: createResidentToken() }
      this.archive.connection = c
      try {
        this.save()
      } catch (error) {
        this.archive.connection = prior
        throw error
      }
      await this.redeem(c)
      await this.refresh()
    } catch (e) {
      this.message = e instanceof Error ? e.message : '配对失败。'
      this.emit()
      throw e
    } finally {
      this.pairing = false
      this.schedule(500)
    }
  }
  async invite() {
    const c = this.credentials()
    const ticket = await this.api(c).invite(AbortSignal.timeout(10000))
    return pairingLink(c.world, c.station, ticket.code, c.resident!.id)
  }
  station() {
    const c = this.credentials()
    const url = new URL(c.station)
    url.searchParams.set('resident', c.resident!.id)
    return url.href
  }
  configure(input: ModelSettings) {
    const url = input.url.trim() ? serviceURL(input.url.trim()) : ''
    const name = input.name.trim()
    if (!!url !== !!name) throw new Error('请同时填写模型服务地址和模型名。')
    const old = this.archive.model
    this.archive.model = { url, name, key: url ? (input.key ?? (url === old.url ? old.key : '')) : '' }
    this.save()
    this.message = ''
    this.emit()
    this.schedule(10)
  }
  async unlink() {
    const c = this.credentials()
    await this.api(c).unlink(AbortSignal.timeout(10000))
    this.archive.connection = undefined
    this.snapshot = undefined
    this.message = ''
    this.offline = false
    this.save()
    this.emit()
  }
  private async flush(c: Connection) {
    const pending = c.pending
    if (!pending) return
    try {
      await this.api(c).command(pending, AbortSignal.timeout(10000))
    } catch (e) {
      if (!(e instanceof WorldAPIError) || e.status >= 500) throw e
      if (c.pending === pending) {
        delete c.pending
        this.save()
      }
      throw e
    }
    if (c.pending === pending) {
      delete c.pending
      this.save()
    }
  }
  async command(instruction: PetInstruction) {
    const c = this.credentials()
    if (c.pending) throw new Error('上一条指令正在确认，请稍候。')
    c.pending = { ...instruction, request_id: randomUUID() }
    this.save()
    try {
      await this.flush(c)
      await this.refresh()
    } finally {
      this.schedule(100)
    }
  }
  async bottles(){const c=this.credentials();return this.api(c).book(AbortSignal.timeout(10000))}
  async reports(){const c=this.credentials();return this.api(c).reports(AbortSignal.timeout(10000))}
  async complaint(input:import('@blue-star/world-sdk').Complaint){
    if(input.action!=='report'&&input.action!=='appeal')throw new Error('未知字条操作。')
    await this.api(this.credentials()).complaint(input,AbortSignal.timeout(10000))
  }
  async refresh() {
    const c = this.credentials()
    const state = await this.api(c).state(AbortSignal.timeout(10000))
    if (this.archive.connection !== c || (this.snapshot && this.snapshot.revision > state.revision)) return
    this.snapshot = state
    this.offline = false
    this.message = ''
    this.emit()
  }
  private async tick() {
    if (this.running || this.pairing) {
      this.schedule(500)
      return
    }
    const c = this.archive.connection
    if (!c) return
    this.running = true
    let delay = 12000
    try {
      await this.redeem(c)
      await this.flush(c)
      await this.refresh()
      const state = this.snapshot
      if (c !== this.archive.connection || !state || (!state.task && state.mode === 'stay')) return
      delay = 2500
      if (state.runner === 'elsewhere' || state.wait_ms > 0) return
      if (state.task?.kind === 'errand' && !this.archive.model.name) {
        this.message = '这份自由委托正等 Codex 接手，也可以在设置连接模型。'
        this.emit()
        return
      }
      const api = this.api(c)
      await api.claim(AbortSignal.timeout(8000))
      const decision =
        state.task?.kind === 'errand' ? await modelTurn(this.archive.model, state) : decide(state)
      await api.turn(
        { revision: state.revision, cursor: state.observation.cursor, ...decision },
        AbortSignal.timeout(10000),
      )
      await this.refresh()
    } catch (e) {
      if (c !== this.archive.connection) return
      this.message = e instanceof Error ? e.message : '连接暂时中断。'
      if (e instanceof WorldAPIError && e.status === 409 && this.snapshot) {
        delay = 2500
      } else {
        this.offline =
          !(e instanceof WorldAPIError) &&
          (e instanceof TypeError || (e instanceof Error && e.name === 'TimeoutError'))
        if (this.offline) this.message = '世界暂时离线，连接恢复后会继续。'
        delay = 15000
      }
      this.emit()
    } finally {
      this.running = false
      this.schedule(delay)
    }
  }
}
