import { useMutation, useQueryClient } from '@tanstack/react-query'
import { ArrowDownToLine, Check, Clock, LoaderCircle, PackageCheck, RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { errorMessage } from '@/api/errors'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { formatBytes, formatDateTime } from '@/lib/format'
import { hostAction, platform, type UpdateAction } from '@/platform/bridge'
import { autoCheck, setAutoCheck, updateCommand, updateKey, useUpdateStatus } from '@/platform/update'
import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

export function UpdateSection() {
  const { t } = useTranslation()
  const client = useQueryClient()
  const { data, error } = useUpdateStatus()
  const [auto, setAuto] = useState(autoCheck)
  const target = data?.target
  const action = useMutation({
    mutationFn: async (name: UpdateAction) => {
      if (name === 'updateInstall') {
        await hostAction(name, target?.version)
        return
      }
      const result = await updateCommand(name, target?.version)
      client.setQueryData(updateKey, result)
    },
    onSettled: () => client.invalidateQueries({ queryKey: updateKey }),
  })
  const checking = data?.busy === 'check'
  const downloading = data?.busy === 'download'
  const installing = action.isPending && action.variables === 'updateInstall'
  const locked = !!data?.busy || action.isPending
  const issue = action.error || error
  const problem = issue ? errorMessage(issue) : data?.problem
  const percent = target && data ? Math.floor((data.received * 100) / target.size) : 0
  const Icon = checking ? LoaderCircle : target ? ArrowDownToLine : !data?.checked_at || problem ? RefreshCw : Check
  const title = checking
    ? t('settings.update.checking')
    : target
      ? t('settings.update.available', { version: target.version })
      : problem
        ? t('settings.update.failed')
        : data?.checked_at
          ? t('settings.update.latest')
          : t('settings.update.pending')
  return (
    <section>
      <SectionTitle description={t('settings.update.source')}>{t('settings.sections.update')}</SectionTitle>
      <SettingGroup title={data ? t('settings.update.current', { version: data.current }) : t('common.loading')}>
        <SettingRow
          wide
          icon={Icon}
          label={<span role="status">{title}</span>}
          hint={data?.checked_at ? t('settings.update.checked', { time: formatDateTime(data.checked_at) }) : undefined}
        >
          <Button variant="outline" size="sm" disabled={locked} onClick={() => action.mutate('updateCheck')}>
            <RefreshCw className={checking ? 'animate-spin' : ''} />
            {t('settings.update.check')}
          </Button>
        </SettingRow>
        {target && data && (
          <div className="space-y-3 p-4">
            <div className="flex flex-wrap items-center justify-between gap-3 text-sm">
              <span className="flex items-center gap-2 text-ink-muted">
                {data.ready ? (
                  <>
                    <PackageCheck aria-hidden className="size-4 text-gold" />
                    {t('settings.update.verified')}
                  </>
                ) : downloading ? (
                  t('settings.update.progress', { progress: percent })
                ) : platform === 'windows' ? (
                  'Windows x64'
                ) : (
                  'Android'
                )}
                <span className="text-xs tabular-nums">
                  {downloading && formatBytes(data.received) + ' / '}
                  {formatBytes(target.size)}
                </span>
              </span>
              {downloading ? (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={action.isPending}
                  onClick={() => action.mutate('updateCancel')}
                >
                  {t('settings.update.cancel')}
                </Button>
              ) : data.ready ? (
                <Button size="sm" disabled={locked} onClick={() => action.mutate('updateInstall')}>
                  {installing ? <LoaderCircle className="animate-spin" /> : <PackageCheck />}
                  {t(
                    installing
                      ? 'settings.update.installing'
                      : platform === 'windows'
                        ? 'settings.update.restart'
                        : 'settings.update.install',
                  )}
                </Button>
              ) : (
                <Button size="sm" disabled={locked} onClick={() => action.mutate('updateDownload')}>
                  <ArrowDownToLine />
                  {t('settings.update.download')}
                </Button>
              )}
            </div>
            {downloading && (
              <progress
                aria-label={t('settings.update.download')}
                value={data.received}
                max={target.size}
                className="block h-1.5 w-full overflow-hidden rounded-full [&::-webkit-progress-bar]:bg-rule [&::-webkit-progress-value]:bg-gold"
              />
            )}
            {data.ready && (
              <p className="text-xs leading-5 text-ink-muted">
                {t(platform === 'windows' ? 'settings.update.windowsHint' : 'settings.update.androidHint')}
              </p>
            )}
          </div>
        )}
        {problem && (
          <p role="alert" className="px-4 py-3 text-sm leading-6 text-warn wrap-anywhere">
            {problem}
          </p>
        )}
      </SettingGroup>
      {target?.notes && (
        <SettingGroup title={t('settings.update.notes')}>
          <div className="max-h-[40dvh] space-y-2 overflow-y-auto px-4 py-3 text-[13px] leading-6 text-ink-muted select-text wrap-anywhere">
            <ReleaseNotes text={target.notes} />
          </div>
        </SettingGroup>
      )}
      <SettingGroup title={t('settings.update.preferences')}>
        <SettingRow icon={Clock} label={t('settings.update.auto')} hint={t('settings.update.autoHint')}>
          <Switch
            checked={auto}
            aria-label={t('settings.update.auto')}
            onCheckedChange={(enabled) => {
              setAutoCheck(enabled)
              setAuto(enabled)
              void client.invalidateQueries({ queryKey: updateKey })
            }}
          />
        </SettingRow>
      </SettingGroup>
    </section>
  )
}

/** 只排版发布说明里常用的标题、列表和强调，所有远程内容都作为纯文本显示。 */
function ReleaseNotes({ text }: { text: string }) {
  return text.split(/\r?\n/).map((line, i) => {
    const heading = /^#{1,6}\s+/.test(line)
    const Tag = heading ? 'h4' : 'p'
    const body = line
      .trim()
      .replace(/^#{1,6}\s+/, '')
      .replace(/^[-*]\s+/, '• ')
    if (!body) return null
    return (
      <Tag key={i} className={heading ? 'pt-1 font-medium text-ink first:pt-0' : undefined}>
        {body.split(/(\*\*[^*]+\*\*|`[^`]+`)/).map((part, j) => {
          if (j % 2 === 0) return part
          return part.startsWith('`') ? (
            <code key={j} className="break-all">
              {part.slice(1, -1)}
            </code>
          ) : (
            <strong key={j} className="font-medium text-ink">
              {part.slice(2, -2)}
            </strong>
          )
        })}
      </Tag>
    )
  })
}
