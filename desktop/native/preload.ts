import { contextBridge, ipcRenderer } from 'electron'
import type { PetBridge } from '../src/bridge'

const api: PetBridge = {
  setLanguage: value => ipcRenderer.send('pet:language', value),
  releaseNotes(listener) {
    const notify = (_event: unknown, note: string | null) => listener(note)
    ipcRenderer.on('pet:release-note', notify)
    return () => { ipcRenderer.removeListener('pet:release-note', notify) }
  },
  view: () => ipcRenderer.invoke('pet:view'),
  updates(listener) {
    const notify = (_event: unknown, value: Parameters<typeof listener>[0]) => listener(value)
    ipcRenderer.on('pet:update', notify)
    return () => {
      ipcRenderer.removeListener('pet:update', notify)
    }
  },
  pair: (link) => ipcRenderer.invoke('pet:pair', link),
  invite: () => ipcRenderer.invoke('pet:invite'),
  command: (value) => ipcRenderer.invoke('pet:command', value),
  lifeAction: (action) => ipcRenderer.invoke('pet:life-action', action),
  bottles: () => ipcRenderer.invoke('pet:bottles'),
  reports: () => ipcRenderer.invoke('pet:reports'),
  complaint: input => ipcRenderer.invoke('pet:complaint',input),
  biography: id => ipcRenderer.invoke('pet:biography', id),
  remember: item => ipcRenderer.invoke('pet:remember', item),
  successor: () => ipcRenderer.invoke('pet:successor'),
  openRecord: (kind,id) => ipcRenderer.invoke('pet:record',kind,id),
  refresh: () => ipcRenderer.invoke('pet:refresh'),
  model: (value) => ipcRenderer.invoke('pet:model', value),
  releaseDevice: () => ipcRenderer.invoke('pet:unlink'),
  openStation: (place) => ipcRenderer.invoke('pet:station', place),
  copy: (value) => ipcRenderer.invoke('pet:copy', value),
  panel: (open) => ipcRenderer.send('pet:panel', open),
  cursor(listener) {
    const notify = (_event: unknown, point: Parameters<typeof listener>[0]) => listener(point)
    ipcRenderer.on('pet:cursor', notify)
    return () => {
      ipcRenderer.removeListener('pet:cursor', notify)
    }
  },
  pointer: (interactive) => ipcRenderer.send('pet:pointer', interactive),
  drag: (phase) => ipcRenderer.send('pet:drag', phase),
}
contextBridge.exposeInMainWorld('pet', api)
