import { create } from 'zustand'
import { invokeDesktop } from '../../desktop/index.ts'
import type { DesktopBindings } from '../../desktop/types'

export type SyncPreview = Awaited<ReturnType<DesktopBindings['SyncDesktop']>>

interface RunningSync {
  active: boolean
  status: string
  start: (channel: string, key: string, ids: string[]) => void
  stop: () => void
}

// The key stays in this session's callback, never persisted to WebView storage.
let timer: number | undefined
let generation = 0
export function automaticChoices(rows: SyncPreview['Rows'], selected: Set<string>) {
  const choices: Record<string, string> = {}
  for (const row of rows) {
    if (!selected.has(row.ID)) continue
    if (row.Action === 'upload') choices[row.ID] = 'local'
    if (row.Action === 'download') choices[row.ID] = Object.keys(row.Versions)[0]
  }
  return choices
}
export const useSessionSync = create<RunningSync>((set, get) => ({
  active: false,
  status: '',
  stop() {
    generation++
    window.clearTimeout(timer)
    set({ active: false, status: '' })
  },
  start(channel, key, ids) {
    get().stop()
    const current = generation
    const selected = new Set(ids)
    const run = async () => {
      try {
        const plan = await invokeDesktop('SyncDesktop', channel, key, '', {})
        if (current !== generation) return
        const choices = automaticChoices(plan.Rows, selected)
        if (Object.keys(choices).length) await invokeDesktop('SyncDesktop', channel, key, plan.Token, choices)
        if (current !== generation) return
        const conflicts = plan.Rows.filter((r) => selected.has(r.ID) && r.Action === 'conflict').length
        set({ status: `${new Date().toLocaleTimeString()} · ${ids.length} 个实例，${conflicts} 个冲突待处理` })
      } catch (e) {
        if (current === generation) set({ status: `同步未完成，稍后重试：${String(e)}` })
      } finally {
        if (current === generation) timer = window.setTimeout(run, 60_000)
      }
    }
    set({ active: true, status: `${ids.length} 个实例，每分钟检查一次，退出应用后停止` })
    timer = window.setTimeout(run, 60_000)
  },
}))
