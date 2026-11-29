import type { Biography, Item, Resident, BottleBook, Complaint, LifeChoiceAction, ServiceState, PetInstruction, PetState, WorldEvent } from '@blue-star/world-sdk'

export interface ModelSettings {
  url: string
  name: string
  key?: string
}
export interface DesktopView {
  paired: boolean
  state?: PetState
  world?: string
  name?: string
  error?: string
  offline?: boolean
  confirming?: boolean
  lifeReceipt?: WorldEvent
  previous?: Resident[]
  memorial?: Item
  model: { url: string; name: string; hasKey: boolean }
}
export interface PetBridge {
  setLanguage(value: 'en' | 'zh-CN'): void
  releaseNotes(listener: (note: string | null) => void): () => void
  view(): Promise<DesktopView>
  updates(listener: (view: DesktopView) => void): () => void
  pair(link: string): Promise<void>
  invite(): Promise<string>
  command(command: PetInstruction): Promise<void>
  lifeAction(action: LifeChoiceAction): Promise<WorldEvent>
  bottles(): Promise<BottleBook>
  reports(): Promise<Pick<ServiceState,'reports'>>
  complaint(input:Complaint):Promise<void>
  biography(id: string): Promise<Biography>
  remember(item: Item): Promise<void>
  successor(): Promise<void>
  openRecord(kind: 'item' | 'event' | 'resident', id: string): Promise<void>
  refresh(): Promise<void>
  model(config: ModelSettings): Promise<void>
  releaseDevice(): Promise<void>
  openStation(place?: string): Promise<void>
  copy(text: string): Promise<void>
  panel(open: boolean): void
  cursor(listener: (point: { x: number; y: number } | null) => void): () => void
  pointer(interactive: boolean): void
  drag(phase: 'start' | 'move' | 'end'): void
}
declare global {
  interface Window {
    pet: PetBridge
  }
}
