import { ArrowDownToLine, ChevronRight, CircleCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { useUpdateStatus } from '@/platform/update'

export function UpdateNotice() {
  const { t } = useTranslation()
  const { data } = useUpdateStatus()
  if (!data?.target) return null
  const Icon = data.ready ? CircleCheck : ArrowDownToLine
  return (
    <Link
      to="/settings/update"
      className="mb-6 flex items-center gap-3 rounded-xl border border-gold/25 bg-gold/5 px-4 py-3 text-sm transition-colors hover:bg-gold/10 active:bg-gold/15"
    >
      <Icon className="size-4 shrink-0 text-gold" aria-hidden />
      <span className="min-w-0 flex-1 font-medium wrap-anywhere">
        {t(data.ready ? 'settings.update.noticeReady' : 'settings.update.available', { version: data.target.version })}
      </span>
      <span className="flex shrink-0 items-center gap-1 text-xs text-gold">
        {t('settings.update.view')}
        <ChevronRight className="size-4" aria-hidden />
      </span>
    </Link>
  )
}
