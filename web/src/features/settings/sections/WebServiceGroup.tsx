import { Cable, Copy, Globe, Network } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { confirmAction } from '@/components/common/confirm'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { platform } from '@/platform/bridge'

import { SettingGroup, SettingRow } from './SettingRow'
import type { useWebService } from './useWebService'

export function WebServiceGroup({
  service,
  protectedAccess,
}: {
  service: ReturnType<typeof useWebService>
  protectedAccess: boolean | undefined
}) {
  const { t } = useTranslation()
  const { query, change } = service
  const state = query.data
  const [share, setShare] = useState(false)
  const [number, setPort] = useState('')
  const running = !!state?.running
  const locked = running || change.isPending
  const lan = running ? state.lan : share
  const invalid = !!number && (!/^\d{1,5}$/.test(number) || +number < 1 || +number > 65535)

  async function toggle(on: boolean) {
    if (!on) {
      setShare(lan)
      change.mutate(null)
      return
    }
    if (invalid) return
    const allowOpen = lan && !protectedAccess
    if (allowOpen && !(await confirmAction(t('access.web.open')))) return
    change.mutate({ lan, port: +number, allowOpen })
  }

  return (
    <SettingGroup
      title={t('access.web.group')}
      description={
        platform === 'android' ? t('access.web.androidHint') : running ? t('access.web.stopHint') : undefined
      }
    >
      <SettingRow
        icon={Globe}
        label={t(running ? 'access.web.active' : 'access.web.enable')}
        hint={t(!running ? 'access.web.off' : lan ? 'access.web.shared' : 'access.web.local')}
      >
        {query.isError && !state ? (
          <Button size="sm" variant="outline" onClick={() => void query.refetch()}>
            {t('common.retry')}
          </Button>
        ) : (
          <Switch
            aria-label={t('access.web.group')}
            checked={running}
            disabled={change.isPending || !state || (!running && (protectedAccess === undefined || invalid))}
            onCheckedChange={(checked) => void toggle(checked)}
          />
        )}
      </SettingRow>
      <SettingRow icon={Network} label={t('access.web.lan')} hint={t('access.web.lanHint')}>
        <Switch aria-label={t('access.web.lan')} checked={lan} onCheckedChange={setShare} disabled={locked} />
      </SettingRow>
      <SettingRow
        icon={Cable}
        label={t('access.web.port')}
        hint={invalid && !running ? <span className="text-danger">{t('access.web.portError')}</span> : undefined}
      >
        <Input
          className="h-8 w-28 text-center tabular-nums"
          aria-label={t('access.web.port')}
          aria-invalid={invalid}
          inputMode="numeric"
          placeholder={t('access.web.auto')}
          value={running ? state.port : number}
          onChange={(e) => setPort(e.target.value.trim())}
          disabled={locked}
        />
      </SettingRow>
      {running && (
        <div className="grid gap-2 px-4 py-3 text-xs">
          {state.urls.map((url, i) => (
            <div key={url} className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span className="text-ink-muted">{t(i === 0 ? 'access.web.thisDevice' : 'access.web.network')}</span>
              <span className="min-w-0 flex-1 select-text font-mono break-all">{url}</span>
              <Button
                size="icon-sm"
                variant="ghost"
                title={t('access.web.copy')}
                aria-label={t('access.web.copy') + ' ' + url}
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(url)
                    toast(t('common.copied'))
                  } catch {
                    toast.error(t('common.copyFailed'))
                  }
                }}
              >
                <Copy />
              </Button>
            </div>
          ))}
          {lan && state.urls.length === 1 && <p className="text-warn">{t('access.web.noAddress')}</p>}
          {lan && !protectedAccess && (
            <p role="alert" className="leading-5 text-warn">
              {t('access.exposed')}
            </p>
          )}
        </div>
      )}
    </SettingGroup>
  )
}
