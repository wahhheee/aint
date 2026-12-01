import { Activity, Copy, Monitor, ScrollText, Tag } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { useSystemInfo } from '@/api/queries'
import { Button } from '@/components/ui/button'

import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

export function AboutSection() {
  const { t } = useTranslation()
  const { data } = useSystemInfo()
  if (!data) return null
  const b = data.build
  const entries = [
    {
      icon: Tag,
      label: t('settings.about.version'),
      value: `${b.version}${b.commit ? ` (${b.commit}${b.modified ? '*' : ''})` : ''}`,
    },
    { icon: ScrollText, label: t('settings.about.prompts'), value: data.prompt_version },
    { icon: Monitor, label: t('settings.about.platform'), value: `${b.platform}  ${b.go_version}` },
    {
      icon: Activity,
      label: t('settings.about.trace'),
      value: t(data.trace_llm ? 'settings.about.traceOn' : 'settings.about.traceOff'),
    },
  ]
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(entries.map(({ label, value }) => `${label}：${value}`).join('\n'))
      toast(t('common.copied'))
    } catch {
      toast.error(t('common.copyFailed'))
    }
  }
  return (
    <section>
      <SectionTitle description={t('settings.about.intro')}>{t('settings.sections.about')}</SectionTitle>
      <SettingGroup
        title={t('settings.about.runtime')}
        action={
          <Button variant="outline" size="xs" onClick={copy}>
            <Copy />
            {t('settings.about.copyInfo')}
          </Button>
        }
      >
        {entries.map(({ icon, label, value }) => (
          <SettingRow key={label} wide icon={icon} label={label}>
            <span className="max-w-full font-mono text-[13px] break-all text-ink-muted select-all @min-[36rem]:max-w-80 @min-[36rem]:text-right">
              {value}
            </span>
          </SettingRow>
        ))}
      </SettingGroup>
    </section>
  )
}
