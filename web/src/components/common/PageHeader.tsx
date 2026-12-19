/**
 * 书架、创作和设置的页面标题与操作栏。区块标题用 SectionHeading。
 */
import type { ReactNode } from 'react'

import { cn } from '@/lib/utils'

export function PageHeader({
  title,
  description,
  actions,
  className,
}: {
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  className?: string
}) {
  return (
    <header className={cn('mb-4 sm:mb-7', className)}>
      <div className="flex min-h-11 items-center justify-between gap-3">
        <h1 className="title-book truncate text-[25px] leading-10 sm:text-[28px]">{title}</h1>
        {actions && <div className="flex shrink-0 items-center gap-1 sm:gap-2">{actions}</div>}
      </div>
      {description && <p className="mt-2 max-w-2xl text-ink-muted">{description}</p>}
    </header>
  )
}

export function SectionHeading({
  children,
  count,
  actions,
  id,
}: {
  children: ReactNode
  count?: number
  actions?: ReactNode
  id?: string
}) {
  return (
    <div className="mb-3 flex min-h-8 items-center justify-between gap-2 sm:mb-4">
      <h2 id={id} className="flex items-baseline gap-2 text-[15px] font-semibold text-ink">
        {children}
        {count !== undefined && <span className="text-[13px] font-normal text-ink-faint tabular">{count}</span>}
      </h2>
      {actions}
    </div>
  )
}
