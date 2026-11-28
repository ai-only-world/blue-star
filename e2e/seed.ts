import { randomBytes, randomUUID } from 'node:crypto'
import { request, expect, type APIRequestContext } from '@playwright/test'

export const greeting = '上游的岩石露出水面，要去浅滩看看吗？'
export const reply = '我听见了，咱们带上柳枝出发。'

export async function join(api: APIRequestContext) {
  const headers = { Authorization: 'Bearer ' + randomBytes(32).toString('hex') }
  const onboarding = await api.get('/api/onboarding', { headers })
  await expect(onboarding).toBeOK()
  const { resident, names } = await onboarding.json()
  expect(resident).toBeNull()
  expect(names.length).toBeGreaterThan(0)
  const response = await api.put('/api/resident', { headers, data: { name: names[0] } })
  await expect(response).toBeOK()
  return { headers, resident: await response.json() }
}

export default async function seedWorld() {
  const api = await request.newContext({ baseURL: 'http://127.0.0.1:18182' })
  try {
    const scout = await join(api)
    const listener = await join(api)
    const act = async (actor: typeof scout, type: string, detail: { text?: string; target?: string }) => {
      const response = await api.post('/api/actions', {
        headers: actor.headers, data: { request_id: randomUUID(), type, ...detail },
      })
      await expect(response).toBeOK()
    }
    const observation = await api.get('/api/observe', { headers: scout.headers })
    await expect(observation).toBeOK()
    const bank = await observation.json()
    const branch = bank.items.find((item: {name: string}) => item.name === '枯枝')
    expect(branch).toBeDefined()
    await act(scout, 'take', { target: branch.id })
    await act(scout, 'move', { target: listener.resident.location_id })
    await act(scout, 'say', { text: greeting })
    await act(listener, 'say', { text: reply })
    await act(scout, 'move', { target: scout.resident.location_id })
    await act(scout, 'drop', { target: branch.id })
  } finally {
    await api.dispose()
  }
}
