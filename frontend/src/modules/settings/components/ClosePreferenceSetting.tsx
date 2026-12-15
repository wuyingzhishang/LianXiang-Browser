import { useEffect, useState } from 'react'
import { Environment } from '../../../desktop'
import { Button, toast } from '../../../shared/components'
import { closeOptions, saveClosePreference, useClosePreference, type ClosePreference } from '../closePreference'

export function ClosePreferenceSetting() {
  const [available, setAvailable] = useState(false)
  const { action, resetPending } = useClosePreference()
  useEffect(() => {
    void Environment().then(info => setAvailable(info.platform === 'windows')).catch(() => {})
  }, [])
  if (!available) return null

  const save = (choice: ClosePreference) => {
    if (!saveClosePreference(choice)) {
      toast.error(choice === 'ask' ? '本次已恢复每次询问，重启后可能失效' : '无法保存关闭偏好')
    }
  }

  return (
    <div className="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-[var(--color-border-default)] pt-4">
      <div className="min-w-0 flex-1 basis-60">
        <label className="text-sm font-semibold" htmlFor="close-preference">关闭主窗口时</label>
        <p id="close-description" className="mt-1 text-xs text-[var(--color-text-secondary)]">
          {resetPending ? '仅本次生效，重启后可能恢复原设置。' : closeOptions.find(option => option.id === action)?.description}
        </p>
      </div>
      <select id="close-preference" aria-describedby="close-description" value={action}
        className="h-10 w-full rounded-lg border border-[var(--color-border-strong)] bg-[var(--color-bg-elevated)] px-3 text-sm sm:w-52"
        onChange={event => {
          const choice = closeOptions.find(option => option.id === event.target.value)
          if (choice) save(choice.id)
        }}>
        {closeOptions.map(option => <option key={option.id} value={option.id}>{option.label}</option>)}
      </select>
      {(action !== 'ask' || resetPending) && (
        <Button type="button" variant="secondary" onClick={() => save('ask')}>
          {resetPending ? '重试保存' : '恢复每次询问'}
        </Button>
      )}
    </div>
  )
}
