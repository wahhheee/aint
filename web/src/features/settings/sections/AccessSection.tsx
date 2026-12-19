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
  useSystemInfo,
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
import { native } from '@/platform/bridge'
import { WebServiceGroup } from './WebServiceGroup'
import { useWebService } from './useWebService'
import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

const failure = (e: unknown) => toast.error(errorMessage(e))

function PasswordDialog({ enabled, clear = false }: { enabled: boolean; clear?: boolean }) {
  const { t } = useTranslation()
  const { password } = useAccessActions()
  const [open, setOpen] = useState(false)
  const action = t(clear ? 'access.clear' : enabled ? 'access.editPassword' : 'access.configure')
  const hint = clear
    ? 'access.clearHint'
    : enabled
      ? 'access.changeHint'
      : native
        ? 'access.localSetup'
        : 'access.setupHint'
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant={clear ? 'ghost' : 'outline'} size="sm">
          {action}
        </Button>
      </DialogTrigger>
      <DialogContent className="max-h-[90dvh] overflow-y-auto select-none">
        <DialogHeader>
          <DialogTitle>{action}</DialogTitle>
          <DialogDescription>{t(hint)}</DialogDescription>
        </DialogHeader>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const fields = new FormData(e.currentTarget)
            const current = fields.get('current') ?? ''
            const next = clear ? '' : fields.get('password')
            if (typeof next !== 'string' || typeof current !== 'string') return
            if (!native && !clear && next !== fields.get('repeat')) {
              toast.error(t('access.mismatch'))
              return
            }
            password.mutate(
              { current, password: next },
              {
                onError: failure,
                onSuccess: () => {
                  setOpen(false)
                  toast(t(clear ? 'access.cleared' : 'access.saved'))
                },
              },
            )
          }}
        >
          {!native && enabled && (
            <Label className="grid gap-2">
              {t('access.current')}
              <Input name="current" type="password" autoComplete="current-password" required />
            </Label>
          )}
          {!clear && (
            <Label className="grid gap-2">
              {t('access.newPassword')}
              <Input name="password" type="password" autoComplete="new-password" minLength={8} required />
            </Label>
          )}
          {!native && !clear && (
            <Label className="grid gap-2">
              {t('access.repeat')}
              <Input name="repeat" type="password" autoComplete="new-password" required />
            </Label>
          )}
          <DialogFooter className="border-t border-rule pt-4">
            <DialogClose asChild>
              <Button type="button" variant="outline">
                {t('common.cancel')}
              </Button>
            </DialogClose>
            <Button disabled={password.isPending} variant={clear ? 'destructive' : 'default'}>
              {clear ? action : t('common.save')}
            </Button>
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
  const { logout, revoke, password } = useAccessActions()
  const web = useWebService(native)
  const shared = web.query.data?.lan
  const settings = useSettings()
  const update = useUpdateSettings()
  const info = useSystemInfo()
  const github = useGitHubToken()
  const [listen, setListen] = useState<string | null>(null)
  const address = settings.data?.listen ?? '127.0.0.1'
  const enabled = status.data?.enabled
  async function clearLocal() {
    if (shared) {
      try {
        await web.change.mutateAsync(null)
      } catch {
        return
      }
    }
    password.mutate({ current: '', password: '' }, { onError: failure, onSuccess: () => toast(t('access.cleared')) })
  }

  return (
    <section className="select-none">
      <SectionTitle>{t('settings.sections.access')}</SectionTitle>
      {native && !status.data?.damaged && <WebServiceGroup service={web} protectedAccess={enabled} />}
      <SettingGroup title={t('access.deviceAccess')}>
        <SettingRow
          wide
          icon={LockKeyhole}
          label={t('access.password')}
          hint={
            enabled === undefined ? undefined : status.data?.damaged ? (
              <span className="text-warn">{t('access.damaged')}</span>
            ) : native ? (
              <>
                {t(enabled ? 'access.localPasswordOn' : 'access.localPasswordOff')}
                {enabled && shared && <span className="block text-warn">{t('access.clearLAN')}</span>}
              </>
            ) : (
              t(enabled ? 'access.passwordOn' : 'access.passwordOff')
            )
          }
        >
          {enabled !== undefined ? (
            <>
              <PasswordDialog enabled={enabled} />
              {enabled &&
                (native ? (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={password.isPending || web.change.isPending}
                    onClick={() => void clearLocal()}
                  >
                    {t('access.clear')}
                  </Button>
                ) : (
                  <PasswordDialog enabled clear />
                ))}
            </>
          ) : status.isError ? (
            <Button size="sm" variant="outline" onClick={() => void status.refetch()}>
              {t('common.retry')}
            </Button>
          ) : null}
        </SettingRow>
        {enabled && !status.data?.damaged && (
          <SettingRow wide icon={MonitorSmartphone} label={t('access.devices')}>
            {!native && (
              <Button size="sm" variant="outline" onClick={() => logout.mutate(undefined, { onError: failure })}>
                {t('access.logout')}
              </Button>
            )}
            <Button
              size="sm"
              variant="outline"
              disabled={revoke.isPending}
              onClick={async () => {
                if (await confirmAction(t('access.revokeConfirm')))
                  revoke.mutate(undefined, { onError: failure, onSuccess: () => toast(t('access.revoked')) })
              }}
            >
              {t('access.revoke')}
            </Button>
          </SettingRow>
        )}
      </SettingGroup>
      <SettingGroup title={t('access.networkAndImport')}>
        {!native && info.data && !info.data.sandboxed && (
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
