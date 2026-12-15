import { useState } from 'react'
import { Download } from 'lucide-react'
import { PROJECT_GITHUB_URL } from '../../../config/links'
import { BrowserOpenURL } from '../../../desktop'
import { Button, Card, Modal } from '../../../shared/components'
import { useBackupStore } from '../../../store/backupStore'
import { useAppUpdate } from '../appUpdate'

export function AppUpdateCard() {
  const [confirmVersion, setConfirmVersion] = useState('')
  const { desktop, phase, progress, result, checkError, installError, retryAtMs, check, install } = useAppUpdate()
  const importing = useBackupStore(state => state.importInProgress)
  if (!desktop) return null

  const busy = phase !== 'idle'
  const canInstall = result?.updateAvailable && result.canInstall && !checkError
  let status = ''
  if (phase === 'checking') status = '正在检查新版本…'
  else if (phase === 'downloading') status = progress === 100 ? '校验通过，正在准备安装…' : `正在下载安装包 · ${progress}%`
  else if (phase === 'restarting') status = '正在退出应用并安装更新…'
  else if (checkError && result) status = `上次检查时的最新版本为 v${result.latestVersion}，当前版本为 v${result.currentVersion}。`
  else if (result?.updateAvailable) status = `当前 v${result.currentVersion}，可更新至 v${result.latestVersion}。`
  else if (result) status = `当前 v${result.currentVersion}，已是最新版本。`

  const size = result && result.installerSize > 0 ? `（${(result.installerSize / 1048576).toFixed(1)} MB）` : ''
  return (
    <Card padding="none">
      <section aria-labelledby="app-update-title" className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
        <div className="min-w-0 flex-1 basis-60">
          <h2 id="app-update-title" className="text-sm font-semibold text-[var(--color-text-primary)]">软件更新</h2>
          {status && <p role="status" className="mt-1 text-sm text-[var(--color-text-secondary)]">{status}</p>}
          {phase === 'downloading' && (
            <progress className="mt-2 block h-1.5 w-full accent-[var(--color-accent)]" aria-label="安装包下载进度" value={progress} max={100} />
          )}
          {canInstall && phase === 'idle' && (
            <p className="mt-1 text-xs text-[var(--color-text-muted)]">
              {importing ? '备份导入完成后即可更新。' : '安装前将校验文件大小和 SHA-256。'}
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
            <Button size="sm" disabled={busy || importing} loading={phase === 'downloading' || phase === 'restarting'} onClick={() => setConfirmVersion(result.latestVersion)}>
              {!busy && <Download aria-hidden="true" className="h-4 w-4" />}
              下载并安装{size}
            </Button>
          )}
          {(checkError || result?.updateAvailable) && phase === 'idle' && (
            <Button size="sm" variant="secondary" onClick={() => BrowserOpenURL(`${PROJECT_GITHUB_URL}/releases`)}>查看发布页</Button>
          )}
        </div>
      </section>
      <Modal open={!!confirmVersion} onClose={() => setConfirmVersion('')} title="安装更新" width="420px"
        footer={<>
          <Button variant="secondary" onClick={() => setConfirmVersion('')}>取消</Button>
          <Button disabled={busy || importing || !canInstall || confirmVersion !== result?.latestVersion}
            onClick={() => { setConfirmVersion(''); void install() }}>下载并安装</Button>
        </>}>
        <p className="text-sm leading-6 text-[var(--color-text-secondary)]">
          即将下载 v{confirmVersion}{size}。校验通过后将关闭应用和所有正在运行的浏览器实例，安装完成后重新打开应用。请先保存工作。
        </p>
        {importing && <p role="alert">请等待备份导入完成。</p>}
        {(!canInstall || confirmVersion !== result?.latestVersion) && <p role="alert">更新信息已变化，请取消后重新检查。</p>}
      </Modal>
    </Card>
  )
}
