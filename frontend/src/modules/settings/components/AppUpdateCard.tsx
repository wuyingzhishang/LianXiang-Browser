import { Download } from 'lucide-react'
import { PROJECT_GITHUB_URL } from '../../../config/links'
import { BrowserOpenURL } from '../../../desktop'
import { Button, Card } from '../../../shared/components'
import { useBackupStore } from '../../../store/backupStore'
import { useAppUpdate } from '../appUpdate'

export function AppUpdateCard() {
  const { desktop, phase, result, checkError, installError, retryAtMs, check, install } = useAppUpdate()
  const importing = useBackupStore(state => state.importInProgress)
  if (!desktop) return null

  const busy = phase !== 'idle'
  const canInstall = result?.updateAvailable && result.canInstall && !checkError
  let status = ''
  if (phase === 'checking') status = '正在检查新版本…'
  else if (phase === 'downloading') status = '正在下载并校验安装包…'
  else if (phase === 'restarting') status = '正在退出应用并安装更新…'
  else if (checkError && result) status = `上次检查时的最新版本为 v${result.latestVersion}，当前版本为 v${result.currentVersion}。`
  else if (result?.updateAvailable) status = `当前 v${result.currentVersion}，可更新至 v${result.latestVersion}。`
  else if (result) status = `当前 v${result.currentVersion}，已是最新版本。`

  return (
    <Card padding="none">
      <section aria-labelledby="app-update-title" className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
        <div className="min-w-0 flex-1 basis-60">
          <h2 id="app-update-title" className="text-sm font-semibold text-[var(--color-text-primary)]">软件更新</h2>
          {status && <p role="status" className="mt-1 text-sm text-[var(--color-text-secondary)]">{status}</p>}
          {canInstall && phase === 'idle' && (
            <p className="mt-1 text-xs text-[var(--color-text-muted)]">
              {importing ? '备份导入完成后即可更新。' : '请先保存工作。下载完成后将关闭应用与运行中的浏览器实例，安装后重新打开应用。'}
            </p>
          )}
          {result?.updateAvailable && !canInstall && result.installUnavailableReason && (
            <p className="mt-1 text-xs text-[var(--color-text-muted)]">{result.installUnavailableReason}</p>
          )}
          {(checkError || installError) && <p role="alert" className="mt-1 break-words text-sm text-[var(--color-error)]">{checkError || installError}</p>}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button size="sm" variant="secondary" disabled={busy || retryAtMs > Date.now()} loading={phase === 'checking'} onClick={() => void check()}>
            检查更新
          </Button>
          {canInstall && (
            <Button size="sm" disabled={busy || importing} loading={phase === 'downloading' || phase === 'restarting'} onClick={() => void install()}>
              {!busy && <Download aria-hidden="true" className="h-4 w-4" />}
              下载并安装
            </Button>
          )}
          {result?.updateAvailable && !canInstall && (
            <Button size="sm" variant="secondary" onClick={() => BrowserOpenURL(`${PROJECT_GITHUB_URL}/releases`)}>查看发布页</Button>
          )}
        </div>
      </section>
    </Card>
  )
}
