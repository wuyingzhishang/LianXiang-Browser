import { create } from 'zustand'

export const closeOptions = [
  { id: 'ask', label: '每次询问', description: '关闭时再选择如何处理浏览器。' },
  { id: 'tray', label: '最小化到托盘', description: '应用和浏览器继续运行，点击托盘图标可恢复窗口。' },
  { id: 'app-only', label: '仅退出应用', description: '退出链享，保留正在运行的浏览器。' },
  { id: 'app-and-browser', label: '退出应用与浏览器', description: '直接关闭链享和运行中的浏览器，未保存的内容可能丢失。' },
] as const
export type ClosePreference = typeof closeOptions[number]['id']
export type CloseAction = Exclude<ClosePreference, 'ask'>
const key = 'app-close-action'

export function resolveCloseAction(value: unknown, importing: boolean): ClosePreference {
  if (importing) return 'ask'
  return closeOptions.find(option => option.id === value)?.id ?? 'ask'
}

function readPreference(): ClosePreference {
  try { return resolveCloseAction(localStorage.getItem(key), false) }
  catch { return 'ask' }
}

export const useClosePreference = create(() => ({ action: readPreference(), resetPending: false }))

export function saveClosePreference(action: ClosePreference): boolean {
  try {
    localStorage.setItem(key, action)
  } catch {
    if (action !== 'ask') return false
    // A missing key also means ask. Even read-only storage must not trap this session.
    try { localStorage.removeItem(key) }
    catch {
      useClosePreference.setState({ action: 'ask', resetPending: true })
      return false
    }
  }
  useClosePreference.setState({ action, resetPending: false })
  return true
}

export function resetFailedClosePreference(action: CloseAction): 'unchanged' | 'saved' | 'temporary' {
  // Preserve any different preference chosen while the request was pending.
  if (useClosePreference.getState().action !== action) return 'unchanged'
  return saveClosePreference('ask') ? 'saved' : 'temporary'
}
