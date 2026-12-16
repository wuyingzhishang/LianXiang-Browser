import { useEffect, useState } from 'react'
import { RefreshCw } from 'lucide-react'
import { EventsOn, invokeDesktop } from '../../../desktop'
import { Button, Modal } from '../../../shared/components'
import { resolveActionErrorMessage } from '../utils/actionErrors'

interface LocalChromeImportModalProps {
  open: boolean
  busy: boolean
  onBusyChange: (busy: boolean) => void
  onClose: () => void
  onBack: () => void
  onImported: (count: number) => void
}

const scan = () => invokeDesktop('BrowserLocalChromeScan')
const options = [
  ['bookmarks', '书签'], ['history', '历史和下载记录'], ['settings', '常用浏览器设置'],
  ['extensions', '扩展及其数据'], ['storage', '网站本地存储'],
] as const

function formatSize(bytes: number) {
  if (bytes < 0) return '大小未知'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MB`
  return `${(bytes / 1024 ** 3).toFixed(2)} GB`
}

function toggle(items: string[], key: string) {
  return items.includes(key) ? items.filter(item => item !== key) : [...items, key]
}

export function LocalChromeImportModal({ open, busy, onBusyChange, onBack, onClose, onImported }: LocalChromeImportModalProps) {
  const [profiles, setProfiles] = useState<Awaited<ReturnType<typeof scan>>>([])
  const [directories, setDirectories] = useState<string[]>([])
  const [categories, setCategories] = useState<string[]>(options.map(([key]) => key))
  const [scanId, setScanId] = useState(0)
  const [scanning, setScanning] = useState(true)
  const [error, setError] = useState('')
  const [progress, setProgress] = useState('')

  useEffect(() => {
    if (!open) return
    let active = true
    setScanning(true)
    setError('')
    setProfiles([])
    setDirectories([])
    void scan().then(items => {
      if (!active) return
      setProfiles(items)
      if (items.length === 1) setDirectories([items[0].directory])
    }).catch(err => {
      if (active) setError(resolveActionErrorMessage(err, '扫描 Chrome 失败'))
    }).finally(() => { if (active) setScanning(false) })
    return () => { active = false }
  }, [open, scanId])

  const importSelected = async () => {
    if (busy || scanning || !directories.length || !categories.length) return
    setError('')
    setProgress('正在检查 Chrome 目录…')
    onBusyChange(true)
    let off: (() => void) | undefined
    try {
      off = EventsOn('chrome-local:progress', ({ index, name, files }) => {
        setProgress(`正在导入 ${index}/${directories.length} · ${name}，已复制 ${files} 个文件`)
      })
      const count = await invokeDesktop('BrowserLocalChromeImport', directories, categories)
      onImported(count)
    } catch (err) {
      setError(resolveActionErrorMessage(err, '导入 Chrome 数据失败'))
    } finally {
      onBusyChange(false)
      off?.()
    }
  }

  return (
    <Modal open={open} title="从本机 Chrome 导入" width="600px" onClose={onClose} closable={!busy}
      footer={<>
        <Button variant="secondary" onClick={onBack} disabled={busy}>返回</Button>
        <Button onClick={importSelected} loading={busy} disabled={scanning || !directories.length || !categories.length}>
          {busy ? '正在导入' : directories.length ? `导入 ${directories.length} 个配置` : '开始导入'}
        </Button>
      </>}
    >
      <div className="space-y-4 text-sm text-[var(--color-text-primary)]">
        <div className="flex items-center justify-between gap-2">
          <h4 className="font-semibold">用户配置{profiles.length > 0 && `（${directories.length}/${profiles.length}）`}</h4>
          <div className="flex items-center gap-1">
            {profiles.length > 1 && <Button size="sm" variant="ghost" disabled={busy}
              onClick={() => setDirectories(directories.length === profiles.length ? [] : profiles.map(p => p.directory))}>
              {directories.length === profiles.length ? '取消全选' : '全选'}
            </Button>}
            <Button size="sm" variant="ghost" disabled={busy || scanning} onClick={() => setScanId(n => n + 1)}>
              <RefreshCw aria-hidden className="h-3.5 w-3.5" />重新扫描
            </Button>
          </div>
        </div>
        {scanning ? <p role="status">正在查找本机 Chrome 用户配置并统计大小…</p> : !profiles.length ? (
          !error && <p className="text-[var(--color-text-secondary)]">未找到用户配置。请确认已在当前系统用户下使用过 Google Chrome 正式版，再重新扫描。</p>
        ) : <>
          <div className="max-h-48 divide-y divide-[var(--color-border-default)] overflow-y-auto rounded-lg border border-[var(--color-border-default)]">
            {profiles.map(({ directory, name, sizeBytes }) => (
              <label key={directory} className="flex cursor-pointer items-center gap-3 px-3 py-2.5 hover:bg-[var(--color-bg-muted)]">
                <input type="checkbox" className="h-4 w-4 shrink-0 accent-[var(--color-accent)]" disabled={busy}
                  checked={directories.includes(directory)} onChange={() => setDirectories(prev => toggle(prev, directory))} />
                <span className="flex-1 truncate font-medium" title={name}>{name}</span>
                {directory !== name && <span className="text-xs text-[var(--color-text-secondary)]">{directory}</span>}
                <span title="全部可选内容的估算大小" className="w-20 text-right text-xs tabular-nums text-[var(--color-text-secondary)]">{formatSize(sizeBytes)}</span>
              </label>
            ))}
          </div>
          <fieldset disabled={busy}>
            <legend className="mb-2 font-semibold">迁移内容</legend>
            <div className="grid grid-cols-2 gap-x-3 gap-y-2">
              {options.map(([key, label]) => (
                <label className="flex cursor-pointer items-center gap-2" key={key}>
                  <input type="checkbox" className="h-4 w-4 accent-[var(--color-accent)]" checked={categories.includes(key)}
                    onChange={() => setCategories(prev => toggle(prev, key))} />{label}
                </label>
              ))}
            </div>
          </fieldset>
          <p className="rounded-lg bg-[var(--color-bg-muted)] px-3 py-2 text-xs leading-5 text-[var(--color-text-secondary)]">
            请先完全退出 Chrome。每个配置会复制为独立的直连实例，不修改原数据。不会导入密码和 Cookie，网站可能需要重新登录，部分扩展需重新启用。
          </p>
        </>}
        {busy && <p role="status" className="break-all text-[var(--color-accent)]">{progress}</p>}
        {error && <p role="alert" className="break-all text-[var(--color-error)]">{error}</p>}
      </div>
    </Modal>
  )
}
