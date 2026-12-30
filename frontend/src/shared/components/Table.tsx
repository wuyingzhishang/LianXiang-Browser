import { ReactNode, useRef, useState, useLayoutEffect } from 'react'
import clsx from 'clsx'
import { ArrowUp, ArrowDown } from 'lucide-react'

export type SortOrder = 'asc' | 'desc' | undefined

export interface SorterResult {
  column: string
  order: SortOrder
}

export interface TableColumn<T> {
  key: string
  title: ReactNode
  width?: string | number
  align?: 'left' | 'center' | 'right'
  render?: (value: any, record: T, index: number) => ReactNode
  sortable?: boolean // 是否可排序
}

interface TableProps<T> {
  columns: TableColumn<T>[]
  data: T[]
  rowKey: string | ((record: T) => string)
  loading?: boolean
  emptyText?: string
  onRowClick?: (record: T) => void
  className?: string
  tableMinWidth?: string | number
  tableLayout?: 'auto' | 'fixed'
  maxHeight?: string  // 表格最大高度，默认 'calc(100vh - 320px)'
  stickyHeader?: boolean  // 是否固定表头，默认 true
  onSort?: (sorterResult: SorterResult) => void // 排序变化回调
  sortColumn?: string // 当前排序的列
  sortOrder?: SortOrder // 当前排序方式
  resizableColumns?: boolean // 是否允许拖拽调整列宽
  storageKey?: string // 用于 localStorage 持久化的 key，不传则不持久化
}

export function Table<T extends Record<string, any>>({
  columns,
  data,
  rowKey,
  loading = false,
  emptyText = '暂无数据',
  onRowClick,
  className,
  tableMinWidth,
  tableLayout = 'auto',
  maxHeight = 'calc(100vh - 320px)',
  stickyHeader = true,
  onSort,
  sortColumn,
  sortOrder,
  resizableColumns = false,
  storageKey,
}: TableProps<T>) {
  const [columnWidths, setColumnWidths] = useState<Record<string, number>>({})
  const resizeRef = useRef<{ pointerId: number; startX: number; startWidth: number; width?: number } | null>(null)
  const defaultColumnWidth = (column: TableColumn<T>) => {
    if (typeof column.width === 'number' && Number.isFinite(column.width) && column.width > 0) return column.width
    if (typeof column.width === 'string') {
      const parsed = Number.parseFloat(column.width)
      if (Number.isFinite(parsed) && parsed > 0) return parsed
    }
    return 120
  }
  const columnWidth = (column: TableColumn<T>) => {
    const saved = columnWidths[column.key]
    return typeof saved === 'number' && Number.isFinite(saved) && saved > 0 ? saved : defaultColumnWidth(column)
  }
  const tableWidth = resizableColumns
    ? columns.reduce((total, column) => total + columnWidth(column), 0)
    : undefined

  // 首次绘制前恢复列宽，避免重新进入列表时先显示默认布局。
  useLayoutEffect(() => {
    if (!resizableColumns || !storageKey) return
    const next: Record<string, number> = {}
    try {
      const stored = localStorage.getItem(storageKey)
      if (stored) {
        const widths = JSON.parse(stored)
        if (widths && typeof widths === 'object' && !Array.isArray(widths)) {
          Object.entries(widths as Record<string, unknown>).forEach(([key, value]) => {
            const width = typeof value === 'number' ? value : Number(value)
            if (Number.isFinite(width) && width > 0) next[key] = Math.max(48, width)
          })
        }
      }
    } catch (error) {
      console.error('Failed to load column widths from localStorage:', error)
    }
    setColumnWidths(next)
  }, [resizableColumns, storageKey])

  // 只在拖动结束或双击重置时写入，避免初始化覆盖已保存的宽度。
  const saveWidths = (widths: Record<string, number>) => {
    if (!storageKey) return
    try {
      if (Object.keys(widths).length) localStorage.setItem(storageKey, JSON.stringify(widths))
      else localStorage.removeItem(storageKey)
    } catch (error) {
      console.error('Failed to save column widths to localStorage:', error)
    }
  }

  const getRowKey = (record: T, index: number): string => {
    if (typeof rowKey === 'function') {
      return rowKey(record)
    }
    return record[rowKey] ?? index.toString()
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center py-10" style={{ maxHeight }}>
        <div className="flex flex-col items-center gap-3">
          <div className="w-6 h-6 border-2 border-[var(--color-border-default)] border-t-[var(--color-accent)] rounded-full animate-spin" />
          <span className="text-sm text-[var(--color-text-muted)]">加载中...</span>
        </div>
      </div>
    )
  }

  const handleSortClick = (column: TableColumn<T>) => {
    if (!column.sortable || !onSort) return;

    let newOrder: SortOrder;
    if (sortColumn !== column.key) {
      newOrder = 'asc';
    } else {
      newOrder = sortOrder === 'asc' ? 'desc' : sortOrder === 'desc' ? undefined : 'asc';
    }

    onSort({ column: column.key, order: newOrder });
  };

  // 渲染排序图标
  const renderSortIcon = (column: TableColumn<T>) => {
    if (!column.sortable) return null;

    if (sortColumn === column.key) {
      if (sortOrder === 'asc') {
        return <ArrowUp className="w-3.5 h-3.5 ml-1 text-[var(--color-accent)]" />;
      }
      if (sortOrder === 'desc') {
        return <ArrowDown className="w-3.5 h-3.5 ml-1 text-[var(--color-accent)]" />;
      }
    }

    return (
      <span className="text-[var(--color-text-muted)] ml-1 opacity-40 group-hover:opacity-70">
        <ArrowUp className="w-3 h-3" />
      </span>
    );
  };

  return (
    <div
      className={clsx(
        'w-full min-w-0',
        maxHeight === 'none' ? 'overflow-x-auto overflow-y-hidden' : 'overflow-auto',
        className,
      )}
      style={{ maxHeight }}
    >
      <table className="min-w-full" style={{ width: tableWidth, minWidth: tableMinWidth, tableLayout: resizableColumns ? 'fixed' : tableLayout }}>
        <thead className={clsx(stickyHeader && maxHeight !== 'none' && 'sticky top-0 z-10')}>
          <tr>
            {columns.map((col) => (
              <th
                key={col.key}
                className={clsx(
                  'whitespace-nowrap px-4 py-3 text-xs font-semibold text-[var(--color-text-muted)] uppercase tracking-wider bg-[var(--color-bg-muted)]',
                  col.align === 'center' && 'text-center',
                  col.align === 'right' && 'text-right',
                  !col.align && 'text-left',
                  col.sortable && 'cursor-pointer group hover:text-[var(--color-text-primary)]',
                  resizableColumns && 'relative overflow-hidden'
                )}
                style={{ width: resizableColumns ? columnWidth(col) : col.width }}
                onClick={() => col.sortable && handleSortClick(col)}
              >
                <span className="flex items-center">
                  {col.title}
                  {renderSortIcon(col)}
                </span>
                {resizableColumns && (
                  <span
                    aria-label={`调整${typeof col.title === 'string' ? col.title : '此列'}宽度`}
                    title="拖动调整列宽，双击恢复默认宽度"
                    className="absolute inset-y-0 right-0 z-10 w-2 cursor-col-resize touch-none border-r border-[var(--color-border-muted)] hover:bg-[var(--color-accent)]/30"
                    onPointerDown={(event) => {
                      if (event.button !== 0 || !event.isPrimary || resizeRef.current) return
                      event.preventDefault()
                      event.stopPropagation()
                      event.currentTarget.setPointerCapture(event.pointerId)
                      resizeRef.current = { pointerId: event.pointerId, startX: event.clientX, startWidth: columnWidth(col) }
                    }}
                    onPointerMove={(event) => {
                      const resize = resizeRef.current
                      if (!resize || resize.pointerId !== event.pointerId) return
                      const width = Math.max(48, resize.startWidth + event.clientX - resize.startX)
                      resize.width = width
                      setColumnWidths((current) => ({ ...current, [col.key]: width }))
                    }}
                    onLostPointerCapture={(event) => {
                      const resize = resizeRef.current
                      if (!resize || resize.pointerId !== event.pointerId) return
                      resizeRef.current = null
                      if (resize.width != null) saveWidths({ ...columnWidths, [col.key]: resize.width })
                    }}
                    onDoubleClick={() => {
                      const next = { ...columnWidths }
                      delete next[col.key]
                      setColumnWidths(next)
                      saveWidths(next)
                    }}
                    onClick={(event) => event.stopPropagation()}
                  />
                )}
              </th>
            ))}
          </tr>
        </thead>
        <tbody className="divide-y divide-[var(--color-border-muted)] bg-[var(--color-bg-surface)]">
          {data.length === 0 ? (
            <tr>
              <td colSpan={columns.length} className="px-4 py-10 text-center">
                <div className="flex flex-col items-center gap-2">
                  <div className="w-12 h-12 rounded-full bg-[var(--color-bg-muted)] flex items-center justify-center">
                    <svg className="w-6 h-6 text-[var(--color-text-muted)]" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                      <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5} d="M20 13V6a2 2 0 00-2-2H6a2 2 0 00-2 2v7m16 0v5a2 2 0 01-2 2H6a2 2 0 01-2-2v-5m16 0h-2.586a1 1 0 00-.707.293l-2.414 2.414a1 1 0 01-.707.293h-3.172a1 1 0 01-.707-.293l-2.414-2.414A1 1 0 006.586 13H4" />
                    </svg>
                  </div>
                  <span className="text-sm text-[var(--color-text-muted)]">{emptyText}</span>
                </div>
              </td>
            </tr>
          ) : (
            data.map((record, index) => (
              <tr
                key={getRowKey(record, index)}
                className={clsx(
                  'hover:bg-[var(--color-bg-muted)]/50 transition-colors duration-150',
                  onRowClick && 'cursor-pointer'
                )}
                onClick={() => onRowClick?.(record)}
              >
                {columns.map((col) => (
                  <td
                    key={col.key}
                    className={clsx(
                      'px-4 py-3.5 text-sm text-[var(--color-text-secondary)]',
                      col.align === 'center' && 'text-center',
                      col.align === 'right' && 'text-right',
                      resizableColumns && 'overflow-hidden'
                    )}
                  >
                    {col.render
                      ? col.render(record[col.key], record, index)
                      : record[col.key]}
                  </td>
                ))}
              </tr>
            ))
          )}
        </tbody>
      </table>
    </div>
  )
}
