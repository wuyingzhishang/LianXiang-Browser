import { lazy, Suspense, useEffect, useState } from 'react'
import { ArrowLeft } from 'lucide-react'
import { EventsOn, invokeDesktop } from '../../desktop'
import { Button, Card } from '../../shared/components'
import { useSessionSync, type SyncPreview } from './sessionSync'

const QRCode = lazy(() => import('react-qr-code'))
const field =
  'min-w-0 rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-surface)] px-3 py-2 text-sm'
const labels: Record<string, string> = {
  upload: '待上传',
  download: '远端已更新',
  same: '一致',
  add: '可新建直连实例',
  proxy: '缺少本地代理环境，不导入',
  conflict: '请选择保留版本',
  removed: '本地已删除，不恢复',
  missing: '远端缺失',
}
const modes = { openlist: 'OpenList / WebDAV', s3: 'S3', send: '局域网发送', receive: '局域网接收' }
type Mode = keyof typeof modes

async function decodeQR(file: File) {
  if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type) || file.size > 8 * 1024 * 1024)
    throw Error('请选择小于 8 MB 的二维码图片')
  const { default: jsQR } = await import('jsqr')
  const bitmap = await createImageBitmap(file)
  const canvas = document.createElement('canvas')
  const scale = Math.min(1, 1800 / Math.max(bitmap.width, bitmap.height))
  canvas.width = bitmap.width * scale
  canvas.height = bitmap.height * scale
  const ctx = canvas.getContext('2d')!
  ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
  bitmap.close()
  const code = jsQR(ctx.getImageData(0, 0, canvas.width, canvas.height).data, canvas.width, canvas.height)
  if (!code?.data.startsWith('LXLAN1|')) throw Error('未识别到链享局域网二维码')
  return code.data
}

export function DesktopSync({ onBack }: { onBack: () => void }) {
  const [mode, setMode] = useState<Mode>('openlist')
  const [secret, setSecret] = useState('')
  const [show, setShow] = useState(false)
  const [addresses, setAddresses] = useState<string[]>([])
  const [address, setAddress] = useState('')
  const [profiles, setProfiles] = useState<{ profileName: string; profileId: string }[]>([])
  const [selected, setSelected] = useState<string[]>([])
  const [code, setCode] = useState('')
  const [plan, setPlan] = useState<SyncPreview | null>(null)
  const [choices, setChoices] = useState<Record<string, string>>({})
  const [busy, setBusy] = useState(false)
  const [auto, setAuto] = useState(false)
  const [error, setError] = useState('')
  const [confirmed, setConfirmed] = useState(false)
  const [newKey, setNewKey] = useState(false)
  const [message, setMessage] = useState('')
  const session = useSessionSync()
  const cloud = mode === 'openlist' || mode === 's3'
  const ids = Object.keys(choices).filter((id) => choices[id])
  useEffect(() => {
    const off = EventsOn('sync:lan:closed', () => {
      setCode('')
      setMessage('共享已关闭。')
    })
    return () => {
      off()
      void invokeDesktop('StopLANShare').catch(() => {})
    }
  }, [])
  useEffect(() => {
    if (mode !== 'send') return
    let active = true
    void Promise.all([invokeDesktop('LANAddresses'), invokeDesktop('BrowserProfileList')])
      .then(([ips, items]) => {
        if (!active) return
        setAddresses(ips || [])
        setAddress(ips?.[0] || '')
        setProfiles(items.map(({ profileName, profileId }) => ({ profileName, profileId })))
      })
      .catch((e) => setError(String(e)))
    return () => {
      active = false
    }
  }, [mode])
  const run = async (fn: () => Promise<void>) => {
    if (busy) return
    setBusy(true)
    setError('')
    setMessage('')
    try {
      await fn()
    } catch (e) {
      setError(String(e))
    } finally {
      setBusy(false)
    }
  }
  function reset() {
    setNewKey(false)
    setSecret('')
    setShow(false)
    setAuto(false)
    setPlan(null)
    setChoices({})
    setSelected([])
    setError('')
    setMessage('')
  }
  async function preview() {
    const next = cloud
      ? await invokeDesktop('SyncDesktop', mode, secret, '', {})
      : await invokeDesktop('ReceiveLANShare', secret)
    setChoices({})
    setPlan(next)
    if (!cloud) setSecret('')
  }
  async function apply() {
    if (!plan || !ids.length) return
    if (cloud) {
      const result = await invokeDesktop('SyncDesktop', mode, secret, plan.Token, choices)
      if (auto) session.start(mode, secret, ids)
      setMessage(`已处理 ${result.Updated} 项变更。`)
    } else {
      await invokeDesktop('AcceptLANShare', plan.Token, ids)
      setMessage(`已接收 ${ids.length} 个实例的配置。`)
    }
    setPlan(null)
    setChoices({})
    setNewKey(false)
    setSecret('')
    setShow(false)
    setAuto(false)
  }
  return (
    <div className="mx-auto max-w-4xl space-y-4 text-sm text-[var(--color-text-primary)]">
      <div className="flex items-center gap-3">
        <Button variant="ghost" disabled={busy} onClick={onBack}>
          <ArrowLeft size={16} />
          备份与同步
        </Button>
        <h2 className="font-semibold">多端同步</h2>
      </div>
      {session.active && (
        <div className="flex items-center justify-between gap-3">
          <span role="status">自动同步中 · {session.status}</span>
          <Button variant="secondary" onClick={session.stop}>
            停止自动同步
          </Button>
        </div>
      )}
      <Card>
        <div className="space-y-4">
          <p className="text-[var(--color-text-secondary)]">
            仅同步实例名称、标签和关键词。保留本机代理与登录状态，不传浏览数据，不同步删除。
          </p>
          {!plan && !code && (
            <div className="flex flex-wrap gap-2">
              {(Object.keys(modes) as Mode[]).map((m) => (
                <Button
                  key={m}
                  disabled={busy}
                  variant={m === mode ? 'primary' : 'secondary'}
                  onClick={() => {
                    reset()
                    setMode(m)
                  }}
                >
                  {modes[m]}
                </Button>
              ))}
            </div>
          )}
          {plan ? (
            <>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <strong>
                  {modes[mode]} · {plan.Rows.length} 项
                </strong>
                {cloud && <span>本机标识 {plan.Device.slice(0, 8)}</span>}
                {cloud && (
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={busy}
                    onClick={() =>
                      setChoices(
                        Object.fromEntries(
                          plan.Rows.flatMap((r) => {
                            if (r.Action === 'upload') return [[r.ID, 'local']]
                            if (r.Action === 'download' || r.Action === 'same')
                              return [[r.ID, Object.keys(r.Versions)[0]]]
                            return []
                          }),
                        ),
                      )
                    }
                  >
                    选择无冲突的已有实例
                  </Button>
                )}
              </div>
              <div className="max-h-[44vh] divide-y divide-[var(--color-border-default)] overflow-auto">
                {plan.Rows.map((row) => (
                  <div className="grid gap-2 py-3 sm:grid-cols-2" key={row.ID}>
                    <div className="min-w-0 break-words">
                      <div>{row.Local || Object.values(row.Versions)[0]}</div>
                      <span className="text-xs text-[var(--color-text-muted)]">
                        {labels[row.Action]} · {row.ID.slice(0, 8)}
                      </span>
                    </div>
                    {!['proxy', 'removed', 'missing'].includes(row.Action) && (
                      <select
                        disabled={busy}
                        aria-label={`同步选择 ${row.ID}`}
                        className={field}
                        value={choices[row.ID] || ''}
                        onChange={(e) => setChoices({ ...choices, [row.ID]: e.target.value })}
                      >
                        <option value="">跳过</option>
                        {cloud && row.Local && row.Action !== 'same' && (
                          <option value="local">使用本机版本并上传</option>
                        )}
                        {Object.entries(row.Versions).map(([rev, label]) => (
                          <option key={rev} value={rev}>
                            {row.Action === 'same' ? '加入同步' : row.Local ? '使用远端版本' : '新建直连实例'}：
                            {label} ({rev.slice(0, 6)})
                          </option>
                        ))}
                      </select>
                    )}
                  </div>
                ))}
              </div>
              {cloud && !!plan.History?.length && (
                <details>
                  <summary className="cursor-pointer">加密变更历史</summary>
                  <div className="max-h-36 overflow-auto">
                    {plan.History.map((item, i) => (
                      <p key={i} className="py-1 text-xs">
                        {item}
                      </p>
                    ))}
                  </div>
                </details>
              )}
              {cloud && (
                <label className="flex gap-2">
                  <input
                    type="checkbox"
                    disabled={busy}
                    checked={auto}
                    onChange={(e) => setAuto(e.target.checked)}
                  />
                  本次运行每分钟同步选中实例，跳过冲突和新增实例{session.active ? '（替换当前任务）' : ''}
                </label>
              )}
              <div className="flex justify-end gap-2">
                <Button
                  disabled={busy}
                  variant="secondary"
                  onClick={() => {
                    setPlan(null)
                    setError('')
                  }}
                >
                  返回
                </Button>
                <Button disabled={!ids.length} loading={busy} onClick={() => void run(apply)}>
                  应用选择（{ids.length}）
                </Button>
              </div>
            </>
          ) : mode === 'send' ? (
            code ? (
              <div className="space-y-3">
                <p>请在另一台电脑导入二维码图片或粘贴同步串。仅限一次，3 分钟有效，请勿公开。</p>
                <div className="mx-auto w-fit bg-white p-4">
                  <Suspense fallback="生成中…">
                    <QRCode size={188} value={code} />
                  </Suspense>
                </div>
                <code className="block select-all break-all">{code}</code>
                <Button
                  variant="secondary"
                  onClick={() =>
                    void run(async () => {
                      await invokeDesktop('StopLANShare')
                      setCode('')
                    })
                  }
                >
                  停止共享
                </Button>
              </div>
            ) : (
              <>
                <label className="flex items-center gap-3">
                  本机局域网地址
                  <select className={field} value={address} onChange={(e) => setAddress(e.target.value)}>
                    {!addresses.length && <option value="">未找到可用地址</option>}
                    {addresses.map((ip) => (
                      <option key={ip}>{ip}</option>
                    ))}
                  </select>
                </label>
                <div className="max-h-[42vh] overflow-auto">
                  {profiles.map((p) => (
                    <label key={p.profileId} className="flex gap-2 py-2">
                      <input
                        type="checkbox"
                        checked={selected.includes(p.profileId)}
                        onChange={(e) =>
                          setSelected(
                            e.target.checked
                              ? [...selected, p.profileId]
                              : selected.filter((id) => id !== p.profileId),
                          )
                        }
                      />
                      {p.profileName}
                    </label>
                  ))}
                </div>
                <Button
                  disabled={!address || !selected.length}
                  loading={busy}
                  onClick={() =>
                    void run(async () => setCode(await invokeDesktop('StartLANShare', address, selected)))
                  }
                >
                  生成一次性二维码
                </Button>
              </>
            )
          ) : (
            <>
              <p>
                {cloud
                  ? '两台电脑需配置相同的云端目录和同步密钥。请自行保存密钥，持有者可以读取和修改同步数据。'
                  : '请先在另一台电脑开启局域网发送。'}
              </p>
              <div className="flex flex-wrap items-center gap-2">
                <input
                  className={`${field} flex-1 basis-60`}
                  placeholder={cloud ? '粘贴 LXS1 同步密钥' : '粘贴 LXLAN1 同步串'}
                  type={show ? 'text' : 'password'}
                  autoComplete="off"
                  disabled={busy}
                  value={secret}
                  onChange={(e) => {
                    setSecret(e.target.value)
                    setNewKey(false)
                  }}
                />
                <Button variant="ghost" onClick={() => setShow(!show)}>
                  {show ? '隐藏' : '显示'}
                </Button>
                {cloud ? (
                  <Button
                    variant="secondary"
                    disabled={busy || !!secret}
                    onClick={() =>
                      void run(async () => {
                        setSecret(await invokeDesktop('NewSyncKey'))
                        setShow(true)
                        setNewKey(true)
                        setConfirmed(false)
                      })
                    }
                  >
                    生成新密钥
                  </Button>
                ) : (
                  <input
                    aria-label="读取二维码图片"
                    type="file"
                    accept="image/png,image/jpeg,image/webp"
                    disabled={busy}
                    onChange={(e) => {
                      const file = e.target.files?.[0]
                      if (file) void run(async () => setSecret(await decodeQR(file)))
                      e.target.value = ''
                    }}
                  />
                )}
              </div>
              {cloud && newKey && (
                <label className="flex gap-2">
                  <input type="checkbox" checked={confirmed} onChange={(e) => setConfirmed(e.target.checked)} />
                  我已在安全位置保存新密钥；关闭或完成后无法再次查看
                </label>
              )}
              <Button
                disabled={!secret.trim() || (newKey && !confirmed)}
                loading={busy}
                onClick={() => void run(preview)}
              >
                {cloud ? '预览同步差异' : '请求接收并预览'}
              </Button>
            </>
          )}
          {error && (
            <p role="alert" className="break-words text-[var(--color-error)]">
              {error}
            </p>
          )}
          {message && <p role="status">{message}</p>}
        </div>
      </Card>
    </div>
  )
}
