import { ArchiveRestore, FileDown, FileUp, FolderOpen, LoaderCircle, LockKeyhole } from 'lucide-react'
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
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { formatBytes, formatDateTime } from '@/lib/format'
import { appRoot, hostAction, tellHost } from '@/platform/bridge'

import { SettingGroup, SettingRow } from './SettingRow'

interface Preview {
  token: string
  legacy?: boolean
  locked?: boolean
  key_count: number
  summary: {
    invalid_keys?: boolean
    created_at: number
    expanded_bytes: number
    works: number
    saves: number
    drafts: number
    nodes: number
    providers: number
  }
}

type Operation = 'preview' | 'previewFolder' | 'backup' | 'backupEncrypted' | 'unlock' | 'rollback' | 'restore'

type TransferDialog =
  | { kind: 'busy'; action: Operation }
  | { kind: 'password'; token?: string; error?: string }
  | { kind: 'confirm'; preview: Preview }
  | { kind: 'failed'; message: string }

export function TransferGroup() {
  const { t } = useTranslation()
  const [dialog, setDialog] = useState<TransferDialog>()
  const [includeKeys, setIncludeKeys] = useState(false)
  const busy = dialog?.kind === 'busy' && dialog.action
  const preview = dialog?.kind === 'confirm' ? dialog.preview : undefined

  const start = async (action: Operation, value = '') => {
    if (busy) return
    setDialog({ kind: 'busy', action })
    try {
      const body = await hostAction(action, value)
      if (!body) {
        setDialog(undefined)
        return
      }
      if (action === 'backup' || action === 'backupEncrypted') {
        setDialog(undefined)
        toast.success(t('settings.storage.exported'))
      } else if (action === 'restore') {
        tellHost('saveRoute', '/')
        // 断开旧事件流和查询缓存，重新从恢复后的数据库读取访问状态与设置。
        sessionStorage.setItem('aint.restored', '1')
        window.location.replace(appRoot)
      } else {
        const result = JSON.parse(body) as Preview
        setIncludeKeys(!result.legacy && result.key_count > 0)
        setDialog(result.locked ? { kind: 'password', token: result.token } : { kind: 'confirm', preview: result })
      }
    } catch (error) {
      if (action === 'unlock' && dialog?.kind === 'password') {
        setDialog({ kind: 'password', token: dialog.token, error: errorMessage(error) })
      } else {
        setDialog({ kind: 'failed', message: errorMessage(error) })
      }
    }
  }
  const cancel = () => {
    if (busy) return
    const token = dialog?.kind === 'password' ? dialog.token : preview?.token
    if (token) void hostAction('discard', token).catch((e) => toast.error(errorMessage(e)))
    setDialog(undefined)
  }
  return (
    <>
      <SettingGroup title={t('settings.storage.transfer')} description={t('settings.storage.privacy')}>
        <SettingRow wide icon={FileDown} label={t('settings.storage.backup')} hint={t('settings.storage.backupHint')}>
          <Button disabled={!!busy} size="sm" onClick={() => void start('backup')}>
            {t('settings.storage.export')}
          </Button>
          <Button
            disabled={!!busy}
            size="sm"
            variant="outline"
            onClick={() => {
              setIncludeKeys(true)
              setDialog({ kind: 'password' })
            }}
          >
            <LockKeyhole />
            {t('settings.storage.encrypt')}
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
                      : busy === 'unlock'
                        ? 'settings.storage.unlocking'
                        : busy === 'backup' || busy === 'backupEncrypted'
                          ? 'settings.storage.exporting'
                          : 'settings.storage.previewing',
                  )}
                </DialogTitle>
                <DialogDescription>{t('settings.storage.stay')}</DialogDescription>
              </DialogHeader>
            ) : dialog.kind === 'password' ? (
              <BackupPassword
                unlock={!!dialog.token}
                error={dialog.error}
                includeKeys={includeKeys}
                setIncludeKeys={setIncludeKeys}
                cancel={cancel}
                submit={(password) => {
                  if (dialog.token) void start('unlock', JSON.stringify({ token: dialog.token, password }))
                  else void start('backupEncrypted', JSON.stringify({ password, include_keys: includeKeys }))
                }}
              />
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
                  {preview.key_count > 0 && (
                    <Label className="flex items-center justify-between gap-3">
                      {t('settings.storage.importKeys', { count: preview.key_count })}
                      <Switch checked={includeKeys} onCheckedChange={setIncludeKeys} />
                    </Label>
                  )}
                  {preview.summary.invalid_keys && (
                    <p className="text-sm text-danger">{t('settings.storage.invalidKeys')}</p>
                  )}
                  {preview.summary.providers > 0 && (!includeKeys || preview.key_count < preview.summary.providers) && (
                    <p className="text-sm text-ink-muted">
                      {t(includeKeys ? 'settings.storage.partialKeys' : 'settings.storage.noKeys')}
                    </p>
                  )}
                  <p className="text-sm leading-6 text-ink-muted">{t('settings.storage.replaceHint')}</p>
                  <DialogFooter>
                    <Button variant="outline" onClick={cancel}>
                      {t('common.cancel')}
                    </Button>
                    <Button
                      variant="destructive"
                      onClick={() =>
                        void start('restore', JSON.stringify({ token: preview.token, include_keys: includeKeys }))
                      }
                    >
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

// 密码只随本次请求传给本机核心。切换到等待状态时表单即销毁。
function BackupPassword({
  unlock,
  error,
  includeKeys,
  setIncludeKeys,
  cancel,
  submit,
}: {
  unlock: boolean
  error?: string
  includeKeys: boolean
  setIncludeKeys: (value: boolean) => void
  cancel: () => void
  submit: (password: string) => void
}) {
  const { t } = useTranslation()
  const [warning, setWarning] = useState(error)
  const title = t(unlock ? 'settings.storage.unlock' : 'settings.storage.encrypt')
  return (
    <>
      <DialogHeader>
        <DialogTitle>{title}</DialogTitle>
        <DialogDescription>
          {t(unlock ? 'settings.storage.unlockHint' : 'settings.storage.encryptHint')}
        </DialogDescription>
      </DialogHeader>
      <form
        className="grid gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          const fields = new FormData(e.currentTarget)
          const password = fields.get('password')
          if (typeof password !== 'string') return
          if (!unlock) {
            if (
              !password.trim() ||
              Array.from(password).length < 8 ||
              new TextEncoder().encode(password).length > 1024
            ) {
              setWarning(t('settings.storage.passwordHint'))
              return
            }
            if (password !== fields.get('repeat')) {
              setWarning(t('access.mismatch'))
              return
            }
          }
          submit(password)
        }}
      >
        <Label className="grid gap-2">
          {t('settings.storage.password')}
          <Input
            name="password"
            type="password"
            autoComplete={unlock ? 'current-password' : 'new-password'}
            required
            autoFocus
          />
        </Label>
        {!unlock && (
          <>
            <p className="-mt-2 text-xs text-ink-muted">{t('settings.storage.passwordHint')}</p>
            <Label className="grid gap-2">
              {t('settings.storage.repeat')}
              <Input name="repeat" type="password" autoComplete="new-password" required />
            </Label>
            <Label className="flex items-center justify-between gap-3">
              {t('settings.storage.includeKeys')}
              <Switch checked={includeKeys} onCheckedChange={setIncludeKeys} />
            </Label>
            <p className="-mt-2 text-xs leading-5 text-ink-muted">{t('settings.storage.keyHint')}</p>
          </>
        )}
        {warning && (
          <p role="alert" className="text-sm text-danger">
            {warning}
          </p>
        )}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={cancel}>
            {t('common.cancel')}
          </Button>
          <Button type="submit">{title}</Button>
        </DialogFooter>
      </form>
    </>
  )
}
