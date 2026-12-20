import { ArchiveRestore, FileDown, FileUp, FolderOpen, LoaderCircle } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { errorMessage } from '@/api/errors'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { formatBytes, formatDateTime } from '@/lib/format'
import { appRoot, hostAction, tellHost } from '@/platform/bridge'

import { SettingGroup, SettingRow } from './SettingRow'

interface Preview {
  token: string
  legacy?: boolean
  summary: {
    created_at: number
    expanded_bytes: number
    works: number
    saves: number
    drafts: number
    nodes: number
    providers: number
  }
}

type Operation = 'preview' | 'previewFolder' | 'backup' | 'rollback' | 'restore'

type TransferDialog =
  { kind: 'busy'; action: Operation } | { kind: 'confirm'; preview: Preview } | { kind: 'failed'; message: string }

export function TransferGroup() {
  const { t } = useTranslation()
  const [dialog, setDialog] = useState<TransferDialog>()
  const busy = dialog?.kind === 'busy' && dialog.action
  const preview = dialog?.kind === 'confirm' ? dialog.preview : undefined

  const start = async (action: Operation) => {
    if (busy) return
    setDialog({ kind: 'busy', action })
    try {
      const body = await hostAction(action, preview?.token)
      if (!body) {
        setDialog(undefined)
        return
      }
      if (action === 'backup') {
        setDialog(undefined)
        toast.success(t('settings.storage.exported'))
      } else if (action === 'restore') {
        tellHost('saveRoute', '/')
        // 断开旧事件流和查询缓存，重新从恢复后的数据库读取访问状态与设置。
        sessionStorage.setItem('aint.restored', '1')
        window.location.replace(appRoot)
      } else {
        setDialog({ kind: 'confirm', preview: JSON.parse(body) as Preview })
      }
    } catch (error) {
      setDialog({ kind: 'failed', message: errorMessage(error) })
    }
  }
  const cancel = () => {
    if (busy) return
    if (preview) void hostAction('discard', preview.token).catch((e) => toast.error(errorMessage(e)))
    setDialog(undefined)
  }
  return (
    <>
      <SettingGroup title={t('settings.storage.transfer')} description={t('settings.storage.privacy')}>
        <SettingRow icon={FileDown} label={t('settings.storage.backup')} hint={t('settings.storage.backupHint')}>
          <Button disabled={!!busy} size="sm" onClick={() => void start('backup')}>
            {t('settings.storage.export')}
          </Button>
        </SettingRow>
        <SettingRow wide icon={FileUp} label={t('settings.storage.import')} hint={t('settings.storage.importHint')}>
          <Button disabled={!!busy} size="sm" variant="outline" onClick={() => void start('preview')}>
            {t('settings.storage.choose')}
          </Button>
          <Button disabled={!!busy} size="sm" variant="outline" onClick={() => void start('previewFolder')}>
            <FolderOpen />
            {t('settings.storage.chooseFolder')}
          </Button>
        </SettingRow>
        <SettingRow
          icon={ArchiveRestore}
          label={t('settings.storage.rollback')}
          hint={t('settings.storage.rollbackHint')}
        >
          <Button disabled={!!busy} size="sm" variant="outline" onClick={() => void start('rollback')}>
            {t('settings.storage.preview')}
          </Button>
        </SettingRow>
      </SettingGroup>
      {dialog && (
        <Dialog
          open
          onOpenChange={(open) => {
            if (!open) cancel()
          }}
        >
          <DialogContent className="max-h-[90dvh] overflow-y-auto" showCloseButton={!busy}>
            {busy ? (
              <DialogHeader>
                <DialogTitle className="flex items-center gap-2">
                  <LoaderCircle aria-hidden className="size-5 animate-spin text-gold" />
                  {t(
                    busy === 'restore'
                      ? 'settings.storage.restoring'
                      : busy === 'backup'
                        ? 'settings.storage.exporting'
                        : 'settings.storage.previewing',
                  )}
                </DialogTitle>
                <DialogDescription>{t('settings.storage.stay')}</DialogDescription>
              </DialogHeader>
            ) : dialog.kind === 'failed' ? (
              <>
                <DialogHeader>
                  <DialogTitle>{t('settings.storage.transferFailed')}</DialogTitle>
                  <DialogDescription className="wrap-anywhere">{dialog.message}</DialogDescription>
                </DialogHeader>
                <DialogFooter>
                  <Button onClick={cancel}>{t('common.close')}</Button>
                </DialogFooter>
              </>
            ) : (
              preview && (
                <>
                  <DialogHeader>
                    <DialogTitle>{t('settings.storage.confirm')}</DialogTitle>
                    <DialogDescription>
                      {t(preview.legacy ? 'settings.storage.legacy' : 'settings.storage.date', {
                        date: formatDateTime(preview.summary.created_at),
                        size: formatBytes(preview.summary.expanded_bytes),
                      })}
                    </DialogDescription>
                  </DialogHeader>
                  <p className="rounded-xl bg-paper-sunken p-4 leading-6 text-ink">
                    {t('settings.storage.summary', preview.summary)}
                  </p>
                  <p className="text-sm leading-6 text-ink-muted">{t('settings.storage.replaceHint')}</p>
                  <DialogFooter>
                    <Button variant="outline" onClick={cancel}>
                      {t('common.cancel')}
                    </Button>
                    <Button variant="destructive" onClick={() => void start('restore')}>
                      {t('settings.storage.replace')}
                    </Button>
                  </DialogFooter>
                </>
              )
            )}
          </DialogContent>
        </Dialog>
      )}
    </>
  )
}
