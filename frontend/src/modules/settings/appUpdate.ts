import { create } from 'zustand'
import { invokeDesktop } from '../../desktop/index.ts'

interface UpdateResult {
  currentVersion: string
  latestVersion: string
  updateAvailable: boolean
  canInstall: boolean
  notes: string
  portable: boolean
  installerSize: number
  installUnavailableReason: string
}

interface AppUpdateState {
  desktop: boolean
  phase: 'idle' | 'checking' | 'downloading' | 'restarting'
  progress: number
  result: UpdateResult | null
  checkError: string
  installError: string
  lastAttemptAt: number
  retryAtMs: number
  check: () => Promise<UpdateResult | null>
  cachedVersion: string
  install: (cacheOnly?: boolean) => Promise<void>
}

function errorMessage(error: unknown, fallback: string) {
  if (error instanceof Error) return error.message || fallback
  return typeof error === 'string' && error.trim() ? error : fallback
}

export const useAppUpdate = create<AppUpdateState>((set, get) => ({
  cachedVersion: '',
  desktop: false,
  phase: 'idle',
  progress: 0,
  result: null,
  checkError: '',
  installError: '',
  lastAttemptAt: 0,
  retryAtMs: 0,
  async check() {
    if (get().phase !== 'idle' || Date.now() < get().retryAtMs) return null
    set({ phase: 'checking', installError: '' })
    let retryAtMs = 0
    try {
      const data = await invokeDesktop('CheckForUpdates')
      if (!data?.ok) {
        if (Number.isSafeInteger(data?.retryAtMs) && data.retryAtMs > Date.now()) retryAtMs = data.retryAtMs
        throw new Error(data?.error || '检查更新失败，请稍后重试')
      }
      const result: UpdateResult = {
        currentVersion: data.currentVersion,
        latestVersion: data.latestVersion,
        updateAvailable: data.updateAvailable === true,
        canInstall: data.canInstall === true,
        notes: typeof data.notes === 'string' ? data.notes : '',
        portable: data.portable === true,
        installerSize: Number.isSafeInteger(data.installerSize) ? data.installerSize : 0,
        installUnavailableReason: data.installUnavailableReason || '',
      }
      set({ phase: 'idle', result, checkError: '', lastAttemptAt: Date.now(), retryAtMs: 0 })
      return result
    } catch (error) {
      set({ phase: 'idle', checkError: errorMessage(error, '检查更新失败，请稍后重试'), lastAttemptAt: Date.now(), retryAtMs })
      return null
    }
  },
  async install(cacheOnly = false) {
    const { phase, result, checkError } = get()
    if (phase !== 'idle' || checkError || !result?.updateAvailable || !result.canInstall || !result.latestVersion) return
    set({ phase: 'downloading', progress: 0, installError: '' })
    try {
      if (cacheOnly) {
        await invokeDesktop('CacheVerifiedUpdate', result.latestVersion)
        set({ phase: 'idle', cachedVersion: result.latestVersion })
        return
      }
      await invokeDesktop('DownloadAndInstallUpdate', result.latestVersion)
      set({ phase: 'restarting' })
    } catch (error) {
      set({ phase: 'idle', installError: errorMessage(error, '更新失败，请重新检查更新') })
    }
  },
}))

export function reportUpdateProgress(percent: number) {
  const { phase, progress } = useAppUpdate.getState()
  if (phase === 'downloading' && Number.isInteger(percent) && percent > progress && percent <= 100) {
    useAppUpdate.setState({ progress: percent })
  }
}
