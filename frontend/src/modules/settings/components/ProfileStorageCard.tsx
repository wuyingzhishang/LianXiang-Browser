import { useState } from 'react'
import { getDesktopApp } from '../../../desktop'
import { Button, Card, toast } from '../../../shared/components'

interface Usage {
  id: string
  name: string
  total: number
  cache: number
  running: boolean
  error?: string
}

function size(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(1)} KiB`
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MiB`
  return `${(bytes / 1024 ** 3).toFixed(2)} GiB`
}

export function ProfileStorageCard() {
  const [rows, setRows] = useState<Usage[] | null>(null)
  const [busy, setBusy] = useState(false)
  async function scan(clearId?: string) {
    setBusy(true)
    try {
      const app = getDesktopApp()
      if (!app?.ProfileStorageList) throw new Error('存储管理尚未就绪')
      if (clearId) {
        const removed = await app.ProfileStorageClear(clearId)
        toast.success(`已清理 ${size(removed)}`)
      }
      setRows(await app.ProfileStorageList())
    } catch (error) {
      setRows(null)
      toast.error(String(error))
    } finally {
      setBusy(false)
    }
  }
  return <Card title="实例存储">
    <Button onClick={() => scan()} loading={busy}>扫描占用空间</Button>
    {rows?.length === 0 && <p>暂无实例</p>}
    {rows && rows.length > 0 && <table className="mt-3 w-full text-left text-sm">
      <thead><tr><th>实例</th><th>总占用</th><th>其中可清理缓存</th><th>操作</th></tr></thead>
      <tbody>{rows.map(row => <tr key={row.id}>
        <td>{row.name}{row.error && <p>{row.error}</p>}</td>
        <td>{size(row.total)}</td><td>{size(row.cache)}</td>
        <td><Button size="sm" variant="secondary" disabled={busy || !!row.error || row.running || !row.cache} onClick={() => scan(row.id)}>{row.running ? '运行中' : '清理缓存'}</Button></td>
      </tr>)}</tbody>
    </table>}
  </Card>
}
