import type { LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'

import { cn } from '@/lib/utils'

export function SectionTitle({ children, description }: { children: ReactNode; description?: ReactNode }) {
  return (
    <header className="mb-6">
      <h2 className="title-book text-xl leading-8">{children}</h2>
      {description && <p className="mt-1.5 max-w-prose text-[13px] leading-6 text-ink-muted">{description}</p>}
    </header>
  )
}

export function SettingGroup({
  title,
  description,
  action,
  children,
}: {
  title: string
  description?: string
  action?: ReactNode
  children: ReactNode
}) {
  return (
    <section className="mb-7 last:mb-0">
      <div className="mb-2 flex min-h-7 items-center justify-between gap-3 px-1">
        <h3 className="text-[13px] font-medium text-ink-muted">{title}</h3>
        {action}
      </div>
      <div className="divide-y divide-rule rounded-xl border border-rule bg-paper-raised">{children}</div>
      {description && <p className="mt-2 px-1 text-xs leading-5 text-ink-muted">{description}</p>}
    </section>
  )
}

/** 长控件在较窄的内容列中独占一行，短按钮与开关保持在名称旁。 */
export function SettingRow({
  icon: Icon,
  label,
  hint,
  wide,
  children,
}: {
  icon: LucideIcon
  label: ReactNode
  hint?: ReactNode
  wide?: boolean
  children: ReactNode
}) {
  return (
    <div
      className={cn(
        'grid min-h-16 grid-cols-[2rem_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-3 px-4 py-3.5',
        wide && 'grid-cols-[2rem_minmax(0,1fr)] @min-[36rem]:grid-cols-[2rem_minmax(0,1fr)_auto]',
      )}
    >
      <span aria-hidden className="grid size-8 place-items-center rounded-lg bg-paper-sunken text-ink-muted">
        <Icon className="size-4" strokeWidth={1.75} />
      </span>
      <div className="min-w-0 [overflow-wrap:anywhere]">
        <div className="text-sm font-medium leading-5 text-ink">{label}</div>
        {hint && <div className="mt-1 text-xs leading-5 whitespace-pre-line text-ink-muted">{hint}</div>}
      </div>
      <div
        className={cn(
          'flex min-w-0 flex-wrap items-center gap-2',
          wide && 'col-span-full @min-[22rem]:col-start-2 @min-[36rem]:col-span-1 @min-[36rem]:col-start-3',
        )}
      >
        {children}
      </div>
    </div>
  )
}
