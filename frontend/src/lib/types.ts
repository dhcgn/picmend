export type Mode = 'restore' | 'colorize'

/** ref:pm:photos.version */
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

/** ref:pm:photos.original, with all its versions. */
export interface Photo {
  id: string
  name: string
  folder: string
  width: number
  height: number
  blackAndWhite: boolean
  stamp: number
  /** ref:pm:photos.best-version */
  pickedId: string
  /** From the saved list, not added just now. */
  restored: boolean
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

/** ref:pm:prompts.scene, also used for ref:pm:prompts.rules */
export interface Scene {
  id: string
  label: string
  hint: string
  text: string
  /** Built-in text, if the user can change it. */
  original?: string
  custom: boolean
}

export interface Job {
  id: number
  photoId: string
  photo: string
  modelId: string
  model: string
  /** ref:pm:runs.job-state */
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
  checkUpdates: boolean
  folder: string
}

export interface Build {
  version: string
  commit: string
  /** Built with changes that are not in the commit. */
  changed: boolean
  date: string
}

export interface Update {
  /** Empty if this build cannot update itself. */
  state: '' | 'idle' | 'checking' | 'current' | 'available' | 'downloading' | 'ready' | 'restarting' | 'failed'
  version: string
  notes: string
  progress: number
  error: string
}

export interface AppState {
  photos: Photo[]
  loading: boolean
  models: Model[]
  scenes: Scene[]
  /** The complete prompts around the scenes, one per mode. */
  rules: Scene[]
  settings: Settings
  spentUsd: number
  run: Run | null
  notice: { id: number; text: string }
  build: Build
  update: Update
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

/** ref:pm:costs.forecast */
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
