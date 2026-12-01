import { AudioLines, Music2, Volume2, VolumeX } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { errorMessage } from '@/api/errors'
import { useSettings, useUpdateSettings } from '@/api/queries'
import { Slider } from '@/components/ui/slider'
import { Switch } from '@/components/ui/switch'

import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

const volumeIcons = { master: Volume2, bgm: Music2, sfx: AudioLines }

function VolumeRow({ channel, volume }: { channel: keyof typeof volumeIcons; volume: number }) {
  const { t } = useTranslation()
  const update = useUpdateSettings()
  const [draft, setDraft] = useState<number | null>(null)
  const percent = draft ?? Math.round(volume * 100)
  const label = t(`audio.${channel}`)
  return (
    <SettingRow wide icon={volumeIcons[channel]} label={label}>
      <div className="flex w-full items-center gap-3 @min-[36rem]:w-60">
        <Slider
          className="min-w-0 flex-1"
          aria-label={label}
          aria-valuetext={`${percent}%`}
          min={0}
          max={100}
          step={5}
          value={[percent]}
          onValueChange={([v]) => setDraft(v)}
          onValueCommit={([v]) =>
            update.mutate(
              { audio: { [channel]: v / 100 } },
              {
                onError: (err) => toast.error(errorMessage(err)),
                onSettled: () => setDraft((current) => (current === v ? null : current)),
              },
            )
          }
        />
        <span className="w-11 shrink-0 text-right text-[13px] text-ink-muted tabular">{percent}%</span>
      </div>
    </SettingRow>
  )
}

export function AudioSection() {
  const { t } = useTranslation()
  const { data } = useSettings()
  const update = useUpdateSettings()
  if (!data) return null
  return (
    <section>
      <SectionTitle description={t('audio.intro')}>{t('settings.sections.audio')}</SectionTitle>
      <SettingGroup title={t('audio.playback')}>
        <SettingRow icon={VolumeX} label={t('audio.muted')}>
          <Switch
            aria-label={t('audio.muted')}
            checked={data.audio.muted}
            onCheckedChange={(muted) => update.mutate({ audio: { muted } })}
          />
        </SettingRow>
        <VolumeRow channel="master" volume={data.audio.master} />
      </SettingGroup>
      <SettingGroup title={t('audio.mix')}>
        <VolumeRow channel="bgm" volume={data.audio.bgm} />
        <VolumeRow channel="sfx" volume={data.audio.sfx} />
      </SettingGroup>
    </section>
  )
}
