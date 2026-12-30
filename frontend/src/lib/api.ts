import type { AppState, Order, Plan, Scene } from './types'

async function call<T>(path: string, body?: unknown): Promise<T> {
  const res = await fetch(`/api/${path}`, body === undefined ? undefined : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  const data = await res.json()
  if (!res.ok) throw new Error(data.error ?? 'Something went wrong.')
  return data as T
}

export interface SettingsChange {
  replicateKey?: string
  openAiKey?: string
  runLimitUsd?: number
  monthLimitUsd?: number
  parallel?: number
  checkUpdates?: boolean
  prices?: Record<string, number>
  scenes?: Scene[]
  prompts?: Record<string, string>
}

/** The answer as text, so that an unchanged state does not redraw anything. */
export const stateText = async () => (await fetch('/api/state')).text()
export const parseState = (text: string) => JSON.parse(text) as AppState

export const plan = (o: Order) => call<Plan>('plan', o)
export const run = (o: Order) => call<void>('run', o)
export const stop = () => call<void>('stop', {})
export const add = (folder: boolean) => call<void>('add', { folder })
export const remove = (ids: string[]) => call<void>('remove', { ids })
export const clear = () => call<void>('clear', {})
export const pick = (photoId: string, versionId: string) => call<void>('pick', { photoId, versionId })
export const makeDetails = (photoId: string, versionId: string) => call<void>('details', { photoId, versionId })
export const show = (versionId: string) => call<void>('show', { photoId: '', versionId })
export const refresh = (photoId: string) => call<void>('refresh', { photoId, versionId: '' })
/** Asks the provider whether it accepts the key. An empty key tests the saved one. Free, saves nothing. */
export const checkKey = (provider: 'replicate' | 'openai', key: string) => call<void>('check', { provider, key })
export const screenshot = () => call<{ path: string }>('screenshot', {})
/** Opens a page of Replicate or OpenAI in the user's browser. */
export const openPage = (url: string) => call<void>('open', { url })
/** Looks for a new version, or installs the one that was found and restarts PicMend. */
export const update = (install: boolean) => call<void>('update', { install })
export const settings = (c: SettingsChange) => call<void>('settings', c)

export const imageUrl = (p: { id: string; stamp: number }, side?: number) =>
  `/api/image/${p.id}?t=${p.stamp}${side ? `&side=${side}` : ''}`
