import { useEffect, useState } from 'react'
import { ChevronRight, Chrome, FolderInput, PackageOpen } from 'lucide-react'

import { Button, FormItem, Input, Modal } from '../../../shared/components'
import { LocalChromeImportModal } from './LocalChromeImportModal'

interface BrowserImportModalProps {
  open: boolean
  busy: boolean
  onClose: () => void
  onImportChrome: (profileName: string) => void
  onImportPackage: () => void
  onBusyChange: (busy: boolean) => void
  onLocalImported: (count: number) => void
}

export function BrowserImportModal({
  open, busy, onClose, onImportChrome, onImportPackage, onBusyChange, onLocalImported,
}: BrowserImportModalProps) {
  const [step, setStep] = useState<'source' | 'local' | 'directory'>('source')
  const [profileName, setProfileName] = useState('')

  useEffect(() => {
    if (!open) {
      setStep('source')
      setProfileName('')
    }
  }, [open])

  if (step === 'local') {
    return (
      <LocalChromeImportModal
        open={open} busy={busy} onBusyChange={onBusyChange} onClose={onClose}
        onBack={() => setStep('source')} onImported={onLocalImported}
      />
    )
  }

  const sources = [
    { icon: Chrome, name: '从本机 Chrome 导入', hint: '自动查找日常使用的用户配置，每个配置生成一个独立实例。', action: () => setStep('local') },
    { icon: FolderInput, name: 'Chrome 多开目录', hint: '手动选择整个用户数据目录，复制为一个实例。', action: () => setStep('directory') },
    { icon: PackageOpen, name: '链享实例包', hint: '选择从链享浏览器导出的 ZIP 文件。', action: onImportPackage },
  ]

  return (
    <Modal
      open={open} onClose={onClose} title={step === 'source' ? '导入实例' : '导入 Chrome 多开目录'}
      width="580px" closable={!busy}
      footer={step === 'directory' && <>
        <Button variant="secondary" disabled={busy} onClick={() => setStep('source')}>返回</Button>
        <Button onClick={() => onImportChrome(profileName.trim())} loading={busy}>选择目录并导入</Button>
      </>}
    >
      {step === 'source' ? (
        <div className="divide-y divide-[var(--color-border-default)]">
          {sources.map(({ icon: Icon, name, hint, action }) => (
            <button
              type="button" key={name} onClick={action} disabled={busy}
              className="flex w-full items-center gap-4 rounded-lg px-3 py-4 text-left hover:bg-[var(--color-bg-muted)] focus-visible:outline-[var(--color-accent)]"
            >
              <Icon aria-hidden className="h-5 w-5 shrink-0 text-[var(--color-accent)]" />
              <span className="flex-1">
                <span className="block text-sm font-semibold text-[var(--color-text-primary)]">{name}</span>
                <span className="mt-1 block text-sm text-[var(--color-text-secondary)]">{hint}</span>
              </span>
              <ChevronRight aria-hidden className="h-4 w-4 shrink-0 text-[var(--color-text-muted)]" />
            </button>
          ))}
        </div>
      ) : (
        <div className="space-y-4">
          <p className="text-sm leading-6 text-[var(--color-text-secondary)]">
            请先退出使用该目录的 Chrome，再选择由 <code>--user-data-dir</code> 指定的根目录。目录中应包含 Local State 和 Default 或 Profile 子目录。
          </p>
          <FormItem label="新实例名称" hint="留空时按目录名生成">
            <Input value={profileName} onChange={event => setProfileName(event.target.value)}
              placeholder="例如：本地 Chrome 5" maxLength={80} disabled={busy} />
          </FormItem>
        </div>
      )}
    </Modal>
  )
}
