import { useEffect, useState } from 'react'
import { LockKeyhole } from 'lucide-react'
import { invokeDesktop } from '../../../desktop'
import { Button, Modal, toast } from '../../../shared/components'
import type { BackupExportProgress } from '../progress'

interface Props {
  disabled: boolean
  onActivity: (value: 'none' | 'export' | 'import-merge') => void
  progress: BackupExportProgress | null
}
const field =
  'block mt-1 w-full rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-3 py-2 text-sm'

export function EncryptedBackup({ disabled, onActivity, progress }: Props) {
  const [open, setOpen] = useState(false)
  const [restore, setRestore] = useState(false)
  const [channel, setChannel] = useState('local')
  const [secret, setSecret] = useState('')
  const [repeat, setRepeat] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [listing, setListing] = useState(false)
  const [files, setFiles] = useState<string[]>([])
  const [name, setName] = useState('')
  const [saved, setSaved] = useState<Record<string, string> | null>(null)
  const recovery = restore && channel === 'recovery'
  const remote = restore && !recovery && channel !== 'local'
  useEffect(() => {
    let active = true
    setName('')
    setFiles([])
    setError('')
    setSecret('')
    setRepeat('')
    setListing(open && remote)
    if (open && remote)
      void invokeDesktop('ListEncryptedBackups', channel)
        .then((items) => {
          if (active) setFiles((items ?? []).map((item) => item.Name))
        })
        .catch((e) => {
          if (active) setError(String(e))
        })
        .finally(() => {
          if (active) setListing(false)
        })
    return () => {
      active = false
    }
  }, [channel, restore, open, remote])

  function close() {
    if (busy) return
    setOpen(false)
    setSaved(null)
    setSecret('')
    setRepeat('')
  }
  async function submit() {
    if (busy) return
    if (!restore && secret !== repeat) {
      setError('两次密码不一致')
      return
    }
    setError('')
    setBusy(true)
    onActivity(restore ? 'import-merge' : 'export')
    try {
      if (restore) {
        const message = await invokeDesktop('RestoreEncryptedBackup', channel, name, secret)
        if (message) {
          toast.success(message)
          setOpen(false)
          setSecret('')
        }
      } else {
        const result = await invokeDesktop('ExportEncryptedBackup', channel, secret)
        if (result?.recovery) {
          setSaved(result)
          setSecret('')
          setRepeat('')
        }
      }
    } catch (e) {
      setError(String(e))
    } finally {
      setBusy(false)
      onActivity('none')
    }
  }
  return (
    <>
      <Button size="sm" disabled={disabled} onClick={() => setOpen(true)}>
        <LockKeyhole size={14} />
        加密备份与恢复
      </Button>
      <Modal
        title={saved ? '保存本次备份的恢复密钥' : '加密备份与恢复'}
        open={open}
        closable={!busy && !saved}
        onClose={close}
        footer={
          saved ? (
            <Button onClick={close}>已单独保存密钥</Button>
          ) : (
            <>
              <Button variant="secondary" disabled={busy} onClick={close}>
                取消
              </Button>
              <Button
                loading={busy}
                disabled={(!secret && !recovery) || (!restore && !repeat) || (remote && !name)}
                onClick={() => void submit()}
              >
                {restore ? '验证并预览' : channel === 'local' ? '选择目录并加密' : '加密并上传'}
              </Button>
            </>
          )
        }
      >
        {saved ? (
          <div className="space-y-3 text-sm">
            <p className="break-all">已保存：{saved.name}</p>
            <code className="block break-all select-all rounded-lg bg-[var(--color-bg-muted)] p-3">
              {saved.recovery}
            </code>
            <p>此密钥可以代替密码解密本次备份。关闭后不再显示，请勿与备份文件存放在一起。</p>
          </div>
        ) : (
          <fieldset disabled={busy} className="space-y-3 text-sm text-[var(--color-text-primary)]">
            <div className="flex gap-2">
              {['创建全量备份', '恢复 .lxbak'].map((label, i) => (
                <Button
                  key={label}
                  variant={restore === !!i ? 'primary' : 'secondary'}
                  onClick={() => {
                    if (!i && recovery) setChannel('local')
                    setRestore(!!i)
                  }}
                >
                  {label}
                </Button>
              ))}
            </div>
            <label className="block">
              存储位置
              <select className={field} value={channel} onChange={(e) => setChannel(e.target.value)}>
                <option value="local">本机</option>
                {restore && <option value="recovery">上次更新前的本机恢复点</option>}
                <option value="openlist">OpenList / WebDAV</option>
                <option value="s3">S3</option>
              </select>
            </label>
            {remote && (
              <label className="block">
                已加密的备份
                <select
                  disabled={listing}
                  className={field}
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                >
                  <option value="">
                    {listing ? '正在读取备份列表…' : error || files.length ? '选择一个备份' : '未找到加密备份'}
                  </option>
                  {files.map((file) => (
                    <option key={file}>{file}</option>
                  ))}
                </select>
              </label>
            )}
            {recovery ? (
              <p>使用当前 Windows 账户解锁。仅合并上次更新前的数据库与配置，不恢复浏览器文件或程序版本。</p>
            ) : (
              <label className="block">
                {restore ? '密码或恢复密钥' : '备份密码（至少 12 个字符）'}
                <input
                  type="password"
                  autoComplete="new-password"
                  className={field}
                  value={secret}
                  onChange={(e) => setSecret(e.target.value)}
                />
              </label>
            )}
            {!restore && (
              <label className="block">
                确认密码
                <input
                  type="password"
                  autoComplete="new-password"
                  className={field}
                  value={repeat}
                  onChange={(e) => setRepeat(e.target.value)}
                />
              </label>
            )}
            <p className="text-xs leading-5 text-[var(--color-text-muted)]">
              请先关闭浏览器实例。兼容 ZIP 不加密，定时任务需单独开启整包加密。
            </p>
            {busy && (
              <p role="status">{progress && progress.progress < 100 ? progress.message : '正在处理，请稍候…'}</p>
            )}
            {error && (
              <p role="alert" className="break-all text-[var(--color-error)]">
                {error}
              </p>
            )}
          </fieldset>
        )}
      </Modal>
    </>
  )
}
