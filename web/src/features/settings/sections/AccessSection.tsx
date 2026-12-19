import { KeyRound, LockKeyhole, MonitorSmartphone, Network } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { errorMessage } from '@/api/errors'
import {
  useAccessActions,
  useAccessStatus,
  useGitHubToken,
  useSetGitHubToken,
  useSettings,
  useUpdateSettings,
} from '@/api/queries'
import { confirmAction } from '@/components/common/confirm'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { native, platform } from '@/platform/bridge'

import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

const failure = (e: unknown) => toast.error(errorMessage(e))

function PasswordControl({ enabled }: { enabled: boolean }) {
  const { t } = useTranslation()
  const { password } = useAccessActions()
  const [open, setOpen] = useState(false)
  const [current, setCurrent] = useState('')
  const action = t(enabled ? 'access.editPassword' : 'access.configure')
  const changeOpen = (next: boolean) => {
    if (!next) setCurrent('')
    setOpen(next)
  }
  const save = (next: string) =>
    password.mutate({ current, password: next }, { onError: failure, onSuccess: () => changeOpen(false) })
  return (
    <Dialog open={open} onOpenChange={changeOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm">
          {action}
        </Button>
      </DialogTrigger>
      <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{action}</DialogTitle>
          <DialogDescription>
            {t(enabled ? 'access.changeHint' : native ? 'access.localSetup' : 'access.setupHint')}
          </DialogDescription>
        </DialogHeader>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const fields = new FormData(e.currentTarget)
            const next = fields.get('password')
            if (typeof next !== 'string') return
            if (next !== fields.get('repeat')) {
              toast.error(t('access.mismatch'))
              return
            }
            save(next)
          }}
        >
          {enabled && (
            <Label className="grid gap-2">
              {t('access.current')}
              <Input
                type="password"
                autoComplete="current-password"
                required
                value={current}
                onChange={(e) => setCurrent(e.target.value)}
              />
            </Label>
          )}
          <Label className="grid gap-2">
            {t('access.newPassword')}
            <Input name="password" type="password" autoComplete="new-password" minLength={8} required />
          </Label>
          <Label className="grid gap-2">
            {t('access.repeat')}
            <Input name="repeat" type="password" autoComplete="new-password" required />
          </Label>
          {(native || enabled) && (
            <p className="text-xs leading-5 text-ink-muted">
              {t(
                platform === 'android'
                  ? 'access.androidRecovery'
                  : native
                    ? 'access.windowsRecovery'
                    : 'access.recovery',
              )}
            </p>
          )}
          <DialogFooter className="border-t border-rule pt-4">
            {enabled && (
              <Button
                type="button"
                variant="ghost"
                className="sm:mr-auto"
                disabled={password.isPending || !current}
                onClick={async () => {
                  if (await confirmAction(t(native ? 'access.clearLocal' : 'access.clearConfirm'))) save('')
                }}
              >
                {t('access.clear')}
              </Button>
            )}
            <DialogClose asChild>
              <Button type="button" variant="outline">
                {t('common.cancel')}
              </Button>
            </DialogClose>
            <Button disabled={password.isPending}>{t('common.save')}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function GitHubTokenControl({ configured }: { configured: boolean }) {
  const { t } = useTranslation()
  const mutation = useSetGitHubToken()
  const [open, setOpen] = useState(false)
  const save = (token: string) =>
    mutation.mutate(token, {
      onError: failure,
      onSuccess: () => {
        setOpen(false)
        toast(t(token ? 'access.tokenSaved' : 'access.tokenRemoved'))
      },
    })
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm">
          {t(configured ? 'access.manageToken' : 'access.addToken')}
        </Button>
      </DialogTrigger>
      <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t(configured ? 'access.manageToken' : 'access.addToken')}</DialogTitle>
          <DialogDescription>{t('access.githubHint')}</DialogDescription>
        </DialogHeader>
        <form
          className="grid gap-5"
          onSubmit={(e) => {
            e.preventDefault()
            const token = new FormData(e.currentTarget).get('token')
            if (typeof token === 'string') save(token)
          }}
        >
          <Label className="grid gap-2">
            {t(configured ? 'access.replacementToken' : 'access.github')}
            <Input name="token" type="password" autoComplete="off" required />
          </Label>
          <DialogFooter className="border-t border-rule pt-4">
            {configured && (
              <Button
                type="button"
                variant="ghost"
                className="sm:mr-auto"
                disabled={mutation.isPending}
                onClick={() => save('')}
              >
                {t('access.removeToken')}
              </Button>
            )}
            <DialogClose asChild>
              <Button type="button" variant="outline">
                {t('common.cancel')}
              </Button>
            </DialogClose>
            <Button disabled={mutation.isPending}>{t('common.save')}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function AccessSection() {
  const { t } = useTranslation()
  const status = useAccessStatus()
  const { logout, revoke } = useAccessActions()
  const settings = useSettings()
  const update = useUpdateSettings()
  const github = useGitHubToken()
  const [listen, setListen] = useState<string | null>(null)
  const address = settings.data?.listen ?? '127.0.0.1'
  return (
    <section>
      <SectionTitle>{t('settings.sections.access')}</SectionTitle>
      <SettingGroup title={t('access.deviceAccess')}>
        <SettingRow
          icon={LockKeyhole}
          label={t('access.password')}
          hint={
            native
              ? t(status.data?.enabled ? 'access.localPasswordOn' : 'access.localPasswordOff')
              : t(status.data?.enabled ? 'access.passwordOn' : 'access.passwordOff')
          }
        >
          <PasswordControl enabled={!!status.data?.enabled} />
        </SettingRow>
        {status.data?.enabled && (
          <SettingRow wide icon={MonitorSmartphone} label={t(native ? 'access.lockHint' : 'access.devices')}>
            <Button size="sm" variant="outline" onClick={() => logout.mutate(undefined, { onError: failure })}>
              {t(native ? 'access.lockNow' : 'access.logout')}
            </Button>
            {platform !== 'android' && (
              <Button
                size="sm"
                variant="outline"
                onClick={async () => {
                  if (await confirmAction(t('access.revokeConfirm'))) revoke.mutate(undefined, { onError: failure })
                }}
              >
                {t('access.revoke')}
              </Button>
            )}
          </SettingRow>
        )}
      </SettingGroup>
      <SettingGroup title={t('access.networkAndImport')}>
        {!native && (
          <SettingRow wide icon={Network} label={t('access.listen')} hint={t('access.listenHint')}>
            <form
              className="flex w-full max-w-56 items-center gap-2"
              onSubmit={(e) => {
                e.preventDefault()
                if (listen === null || listen === address) return
                update.mutate(
                  { listen },
                  {
                    onError: failure,
                    onSuccess: () => {
                      setListen(null)
                      toast(t('access.restart'))
                    },
                  },
                )
              }}
            >
              <Input
                className="h-8 font-mono sm:w-36"
                aria-label={t('access.listen')}
                value={listen ?? address}
                disabled={update.isPending}
                onChange={(e) => setListen(e.target.value)}
              />
              <Button variant="outline" size="sm" disabled={update.isPending || listen === null || listen === address}>
                {t('common.save')}
              </Button>
            </form>
          </SettingRow>
        )}
        <SettingRow
          icon={KeyRound}
          label={t('access.github')}
          hint={github.data ? t(github.data.configured ? 'access.configured' : 'access.noToken') : undefined}
        >
          {github.data && <GitHubTokenControl configured={github.data.configured} />}
          {github.isError && (
            <Button variant="outline" size="sm" onClick={() => void github.refetch()}>
              {t('common.retry')}
            </Button>
          )}
        </SettingRow>
      </SettingGroup>
    </section>
  )
}
