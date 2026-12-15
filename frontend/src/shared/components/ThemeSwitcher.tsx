import { Check } from 'lucide-react'
import clsx from 'clsx'
import { themeConfigs, useTheme } from '../theme'

export function ThemeSwitcher({ className }: { className?: string }) {
  const { theme, setTheme } = useTheme()
  return (
    <div role="group" aria-label="界面主题" className={clsx('grid grid-cols-3 gap-3 lg:grid-cols-6', className)}>
      {themeConfigs.map(({ id, name, description }) => (
        <button key={id} type="button" aria-pressed={id === theme} title={description} onClick={() => setTheme(id)}
          className={clsx('rounded-xl border p-1.5 transition-colors', id === theme
            ? 'border-[var(--color-accent)] ring-1 ring-[var(--color-accent)]'
            : 'border-[var(--color-border-default)] hover:border-[var(--color-text-muted)]')}>
          <span aria-hidden="true" data-theme={id} className="flex h-14 overflow-hidden rounded-lg border border-[var(--color-border-default)] bg-[var(--color-bg-base)]">
            <span className="w-1/4 space-y-1.5 bg-[var(--color-bg-surface)] px-1.5 pt-2.5">
              <span className="block h-1.5 rounded-full bg-[var(--color-accent)]" />
              <span className="block h-1 rounded-full bg-[var(--color-border-strong)]" />
              <span className="block h-1 rounded-full bg-[var(--color-border-strong)]" />
            </span>
            <span className="flex flex-1 flex-col gap-1.5 p-2">
              <span className="h-1 w-1/2 rounded-full bg-[var(--color-text-secondary)]" />
              <span className="flex-1 rounded border border-[var(--color-border-muted)] bg-[var(--color-bg-surface)]" />
            </span>
          </span>
          <span className="mt-1.5 flex items-center justify-center gap-1 text-xs font-medium">
            {id === theme && <Check aria-hidden="true" size={14} />}{name.replace('主题', '')}
          </span>
        </button>
      ))}
    </div>
  )
}
