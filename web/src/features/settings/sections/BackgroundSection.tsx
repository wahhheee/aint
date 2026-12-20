import { ArrowRight, ChevronDown, NotebookPen, Search } from 'lucide-react'
import { Link } from 'react-router'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { errorMessage } from '@/api/errors'
import { useSettings, useUpdateSettings } from '@/api/queries'
import { confirmAction } from '@/components/common/confirm'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { useLightModel } from '@/features/save/useLightModel'
import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

export function BackgroundSection() {
  const { t } = useTranslation()
  const { data } = useSettings()
  const update = useUpdateSettings()
  const light = useLightModel()
  if (!data) return null
  const patch = (play: Partial<typeof data.play>) =>
    update.mutate({ play }, { onError: (err) => toast.error(errorMessage(err)) })
  return (
    <section>
      <SectionTitle description={t('background.intro')}>{t('settings.sections.background')}</SectionTitle>
      {!light && (
        <div className="mb-5 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rule bg-paper-raised px-4 py-3 text-[13px] text-ink-muted">
          <span>{t('background.noLight')}</span>
          <Button asChild size="xs" variant="outline">
            <Link to="/settings/providers">
              {t('background.chooseModel')}
              <ArrowRight />
            </Link>
          </Button>
        </div>
      )}
      <SettingGroup title={t('background.group')}>
        <SettingRow icon={Search} label={t('background.helpers')} hint={t('background.helperHint')}>
          <Switch
            aria-label={t('background.helpers')}
            checked={data.play.helpers}
            disabled={!light && !data.play.helpers}
            onCheckedChange={(v) =>
              void (async () => {
                if (!v || (await confirmAction(t('background.helperCost')))) patch({ helpers: v })
              })()
            }
          />
        </SettingRow>
        <SettingRow icon={NotebookPen} label={t('background.title')} hint={t('background.titleHint')}>
          <div className="relative">
            <select
              aria-label={t('background.title')}
              className="h-8 appearance-none rounded-lg border border-rule bg-paper-sunken pr-8 pl-3 text-[13px] focus-visible:outline-ring disabled:opacity-50"
              value={data.play.title_on_exit}
              disabled={!light && data.play.title_on_exit === 'off'}
              onChange={(e) => {
                const v = e.target.value as 'off' | 'ask' | 'auto'
                void (async () => {
                  if (v !== 'auto' || (await confirmAction(t('background.titleCost')))) patch({ title_on_exit: v })
                })()
              }}
            >
              {(['off', 'ask', 'auto'] as const).map((v) => (
                <option key={v} value={v} disabled={!light && v !== 'off'}>
                  {t(`background.${v}`)}
                </option>
              ))}
            </select>
            <ChevronDown aria-hidden className="pointer-events-none absolute top-2 right-2 size-4 text-ink-muted" />
          </div>
        </SettingRow>
      </SettingGroup>
    </section>
  )
}
