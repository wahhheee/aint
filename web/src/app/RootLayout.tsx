import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { toast } from 'sonner'
import { useTranslation } from 'react-i18next'
import { Outlet, useLocation } from 'react-router'

import { qk } from '@/api/queries'
import { openEventStream } from '@/api/sse'
import { releaseTrialWorkspace } from '@/features/editor/trialWorkspace'
import { ConfirmHost } from '@/components/common/ConfirmDialog'
import { useHostNavigation } from '@/platform/navigation'

/** 根布局：订阅全局事件流（作品重载、存档标题生成），据此刷新相关数据；挂载全局的确认框。 */
export function RootLayout() {
  useHostNavigation()
  const { pathname } = useLocation()
  useEffect(() => releaseTrialWorkspace(pathname), [pathname])
  const qc = useQueryClient()
  const { t } = useTranslation()
  useEffect(() => {
    if (sessionStorage.getItem('aint.restored')) {
      sessionStorage.removeItem('aint.restored')
      toast.success(t('settings.storage.restored'))
    }
  }, [t])
  useEffect(
    () =>
      openEventStream('/events', {
        onEvent: (ev) => {
          switch (ev.type) {
            case 'work.reloaded':
              window.dispatchEvent(new CustomEvent('aint:draft-change', { detail: ev.data.work_id }))
              void qc.invalidateQueries({ queryKey: qk.work(ev.data.work_id) })
              void qc.invalidateQueries({ queryKey: qk.works })
              void qc.invalidateQueries({ queryKey: ['saves'] })
              break
            case 'save.title_failed':
              toast.error(t('background.titleFailed'))
              break
            case 'save.titled':
              void qc.invalidateQueries({ queryKey: qk.works })
              void qc.invalidateQueries({ queryKey: qk.recentSaves })
              void qc.invalidateQueries({ queryKey: qk.save(ev.data.save_id) })
              break
          }
        },
      }),
    [qc, t],
  )
  return (
    <>
      <Outlet />
      <ConfirmHost />
    </>
  )
}
