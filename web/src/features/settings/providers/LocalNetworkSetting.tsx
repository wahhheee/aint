import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Network } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { errorMessage } from '@/api/errors'
import { Button } from '@/components/ui/button'
import { hostAction } from '@/platform/bridge'
import { SettingGroup, SettingRow } from '../sections/SettingRow'

const permission = ['localNetwork'] as const

/** 读取状态不会弹出授权对话框，也不会启动监听器。旧版系统不需要显示授权入口。 */
export function LocalNetworkSetting() {
  const { t } = useTranslation()
  const client = useQueryClient()
  const status = useQuery({
    queryKey: permission,
    queryFn: () => hostAction('localNetwork'),
    refetchOnWindowFocus: true,
    retry: false,
  })
  const grant = useMutation({
    mutationFn: () => hostAction('localNetwork', 'request'),
    onSuccess: (value) => client.setQueryData(permission, value),
    onError: (error) => toast.error(errorMessage(error)),
  })
  if (!status.data || status.data === 'implicit') return null

  return (
    <SettingGroup title={t('settings.providers.network')}>
      <SettingRow icon={Network} wide label={t('settings.providers.nearby')} hint={t('settings.providers.nearbyHint')}>
        {status.data === 'granted' ? (
          <span className="text-xs text-ok">{t('settings.providers.allowed')}</span>
        ) : (
          <Button variant="outline" size="sm" disabled={grant.isPending} onClick={() => grant.mutate()}>
            {t('settings.providers.allow')}
          </Button>
        )}
      </SettingRow>
    </SettingGroup>
  )
}
