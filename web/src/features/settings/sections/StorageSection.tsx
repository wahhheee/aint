import { Copy, Folder, FolderOpen, ScrollText, Trash2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { useCollectStorage, useSystemInfo } from '@/api/queries'
import { errorMessage } from '@/api/errors'
import { formatBytes } from '@/lib/format'
import { Button } from '@/components/ui/button'
import { hostAction, native, platform } from '@/platform/bridge'
import { TransferGroup } from './TransferGroup'

import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

/** 数据目录与未使用内容的清理。 */
export function StorageSection() {
  const { t } = useTranslation()
  const { data } = useSystemInfo()
  const collect = useCollectStorage()
  if (!data) return null
  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      toast(t('common.copied'))
    } catch {
      toast.error(t('common.copyFailed'))
    }
  }
  const path = (p: string) => <span className="font-mono break-all">{p}</span>
  return (
    <section>
      <SectionTitle description={t(native ? 'settings.storage.intro' : 'settings.storage.dataDirHint')}>
        {t('settings.sections.storage')}
      </SectionTitle>
      {native && <TransferGroup />}
      {platform !== 'android' && (
        <SettingGroup title={t('settings.storage.folders')}>
          <SettingRow icon={Folder} label={t('settings.storage.dataDir')} hint={path(data.data_dir)}>
            {platform === 'windows' && (
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t('settings.storage.openDir')}
                onClick={() => void hostAction('openData').catch((e) => toast.error(errorMessage(e)))}
              >
                <FolderOpen />
              </Button>
            )}
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('settings.storage.copyData')}
              onClick={() => copy(data.data_dir)}
            >
              <Copy />
            </Button>
          </SettingRow>
          <SettingRow icon={ScrollText} label={t('settings.storage.logDir')} hint={path(data.log_dir)}>
            {platform === 'windows' && (
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t('settings.storage.openDir')}
                onClick={() => void hostAction('openLogs').catch((e) => toast.error(errorMessage(e)))}
              >
                <FolderOpen />
              </Button>
            )}
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('settings.storage.copyLog')}
              onClick={() => copy(data.log_dir)}
            >
              <Copy />
            </Button>
          </SettingRow>
        </SettingGroup>
      )}
      <SettingGroup title={t('settings.storage.maintenance')}>
        <SettingRow icon={Trash2} label={t('settings.storage.cleanup')} hint={t('distribution.cleanupHint')}>
          <Button
            variant="outline"
            size="sm"
            disabled={collect.isPending}
            onClick={() =>
              collect.mutate(undefined, {
                onSuccess: (result) =>
                  toast(t('distribution.cleanupDone', { count: result.blobs, size: formatBytes(result.bytes) })),
                onError: (e) => toast.error(errorMessage(e)),
              })
            }
          >
            {t('settings.storage.cleanupAction')}
          </Button>
        </SettingRow>
      </SettingGroup>
    </section>
  )
}
