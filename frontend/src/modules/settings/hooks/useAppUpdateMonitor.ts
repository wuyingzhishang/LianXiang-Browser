import { useEffect } from 'react'
import { Environment, EventsOn } from '../../../desktop'
import { toast } from '../../../shared/components/Toast'
import { useAppUpdate, reportUpdateProgress } from '../appUpdate'

const CHECK_INTERVAL_MS = 60 * 60 * 1000

export function useAppUpdateMonitor() {
  useEffect(() => {
    let mounted = true
    let timer: number | undefined
    let unsubscribe: (() => void) | undefined
    let stopBackoffListener: (() => void) | undefined
    const stopProgress = EventsOn('app:update:progress', reportUpdateProgress)
    let automatic = false
    let notifiedVersion = ''

    const schedule = () => {
      window.clearTimeout(timer)
      const { phase, lastAttemptAt, retryAtMs } = useAppUpdate.getState()
      if (phase !== 'idle' || (!automatic && !retryAtMs)) return
      const due = retryAtMs || (lastAttemptAt && lastAttemptAt + CHECK_INTERVAL_MS)
      timer = window.setTimeout(() => {
        if (Date.now() < due) schedule()
        else if (automatic) void useAppUpdate.getState().check()
        else useAppUpdate.setState({ retryAtMs: 0 })
      }, Math.min(2 ** 31 - 1, Math.max(0, due - Date.now())))
    }
    const onChange = () => {
      schedule()
      const { result, checkError } = useAppUpdate.getState()
      if (!automatic || checkError || !result?.updateAvailable || result.latestVersion === notifiedVersion) return
      notifiedVersion = result.latestVersion
      if (localStorage.getItem('lx.update.skip') === result.latestVersion) return
      if (result.canInstall && localStorage.getItem('lx.update.prefetch') === 'yes') {
        void useAppUpdate.getState().install(true)
      }
      toast.info(`当前版本为 v${result.currentVersion}。`, 8_000, {
        title: `发现新版本 v${result.latestVersion}`,
        source: 'system',
        dedupeKey: `app:update:${result.latestVersion}`,
        action: { type: 'navigate', label: '查看更新', path: '/settings' },
      })
    }
    void Environment().then(info => {
      if (!mounted) return
      automatic = info.platform === 'windows' && info.buildType !== 'dev'
      useAppUpdate.setState({ desktop: true })
      unsubscribe = useAppUpdate.subscribe(onChange)
      stopBackoffListener = EventsOn('app:update:rate-limit', (retryAtMs, checkError) => {
        if (Number.isSafeInteger(retryAtMs) && retryAtMs > Date.now() && typeof checkError === 'string') {
          useAppUpdate.setState({ retryAtMs, checkError, lastAttemptAt: Date.now() })
        }
      })
      schedule()
    }).catch(() => {})
    return () => {
      mounted = false
      unsubscribe?.()
      stopBackoffListener?.()
      stopProgress()
      window.clearTimeout(timer)
    }
  }, [])
}
