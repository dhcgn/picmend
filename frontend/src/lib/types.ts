export type Mode = 'restore' | 'colorize'

export interface Version {
  id: string
  name: string
  label: string
  kind: 'restored' | 'colorized'
  modelId: string
  details: boolean
  canDetails: boolean
  seconds: number
  costUsd: number
  prompt: string
  width: number
  height: number
  stamp: number
}

export interface Photo {
  id: string
  name: string
  folder: string
  width: number
  height: number
  blackAndWhite: boolean
  stamp: number
  pickedId: string
  versions: Version[] | null
}

export interface Model {
  id: string
  label: string
  provider: 'replicate' | 'openai'
  priceUsd: number
  seconds: number
  restores: boolean
  colorizes: boolean
  default: boolean
  takesPrompt: boolean
  hint: string
  hasKey: boolean
}

export interface Scene {
  id: string
  label: string
  hint: string
  text: string
  custom: boolean
}

export interface Job {
  id: number
  photoId: string
  photo: string
  modelId: string
  model: string
  status: 'queued' | 'running' | 'done' | 'failed' | 'skipped' | 'stopped'
  progress: number
  seconds: number
  costUsd: number
  error: string
  notes: string
}

export interface Run {
  active: boolean
  jobs: Job[]
  progress: number
  secondsLeft: number
  costUsd: number
}

export interface Settings {
  hasReplicateKey: boolean
  hasOpenAiKey: boolean
  runLimitUsd: number
  monthLimitUsd: number
  parallel: number
  folder: string
}

export interface AppState {
  photos: Photo[]
  models: Model[]
  scenes: Scene[]
  settings: Settings
  spentUsd: number
  run: Run | null
  notice: { id: number; text: string }
}

export interface Order {
  photoIds: string[]
  modelIds: string[]
  mode: Mode
  sceneId: string
  note: string
  details: boolean
  usePicked: boolean
  again: boolean
}

export interface Plan {
  jobs: number
  skipped: number
  costUsd: number
  unknown: string[] | null
  seconds: number
  warnings: string[] | null
  blocked: string
  prompt: string
}

/** Zoom and position, the same for all pictures: x and y are 0 to 1 inside the photo. */
export interface View {
  zoom: number
  x: number
  y: number
}
