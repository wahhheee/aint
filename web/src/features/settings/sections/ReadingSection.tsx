import {
  AlignJustify,
  ArrowUpDown,
  BookImage,
  CaseSensitive,
  Columns2,
  Eye,
  IndentIncrease,
  ListChecks,
  Paintbrush,
  Palette,
  Rows3,
  Timer,
  Type,
  Wind,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { useSettings, useUpdateSettings } from '@/api/queries'
import type { ReadingSettings, ThemePreference } from '@/api/types'
import { Slider } from '@/components/ui/slider'
import { Switch } from '@/components/ui/switch'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { useReadingStyle } from '@/features/reader/useReadingStyle'
import { useTheme } from '@/lib/theme'
import { platform } from '@/platform/bridge'

import { DesktopFonts } from './DesktopFonts'

import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

export function ReadingSection() {
  const { t } = useTranslation()
  const { data } = useSettings()
  const update = useUpdateSettings()
  const themePreference = useTheme((s) => s.preference)
  const setThemePreference = useTheme((s) => s.setPreference)
  // 拖动中的临时值：拖动时即时预览，松手后写回后端并清除
  const [drag, setDrag] = useState<Partial<ReadingSettings>>({})
  const local = data ? { ...data.reading, ...drag } : undefined
  const style = useReadingStyle(local)
  if (!data || !local) return null

  const patch = (r: Partial<ReadingSettings>) => update.mutate({ reading: r }, { onSettled: () => setDrag({}) })
  const choice = <K extends keyof ReadingSettings>(
    labelName: string,
    key: K,
    values: readonly ReadingSettings[K][],
    label: (v: ReadingSettings[K]) => string,
  ) => (
    <ToggleGroup
      type="single"
      variant="segmented"
      aria-label={labelName}
      value={String(local[key])}
      onValueChange={(v) => v && patch({ [key]: v })}
    >
      {values.map((v) => (
        <ToggleGroupItem key={String(v)} value={String(v)}>
          {label(v)}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  )
  const slider = (
    key: 'font_size' | 'line_height' | 'max_width',
    min: number,
    max: number,
    step: number,
    unit = '',
  ) => (
    <div className="flex w-full items-center gap-3 @min-[36rem]:w-60">
      <Slider
        className="min-w-0 flex-1"
        min={min}
        max={max}
        step={step}
        value={[local[key]]}
        onValueChange={([v]) => setDrag({ [key]: v })}
        onValueCommit={([v]) => patch({ [key]: v })}
        aria-label={t(
          `settings.reading.${key === 'font_size' ? 'fontSize' : key === 'line_height' ? 'lineHeight' : 'width'}`,
        )}
      />
      <span className="w-12 shrink-0 text-right text-[13px] text-ink-muted tabular">
        {key === 'line_height' ? local[key].toFixed(1) : local[key]}
        {unit && <span className="ml-0.5 text-ink-faint">{unit}</span>}
      </span>
    </div>
  )

  return (
    <section>
      <SectionTitle>{t('settings.sections.reading')}</SectionTitle>

      <SettingGroup title={t('settings.reading.groupAppearance')}>
        <SettingRow wide icon={Palette} label={t('settings.reading.theme')}>
          <ToggleGroup
            type="single"
            variant="segmented"
            aria-label={t('settings.reading.theme')}
            value={themePreference}
            onValueChange={(v) => {
              if (!v) return
              setThemePreference(v as ThemePreference)
              update.mutate({ theme: v as ThemePreference })
            }}
          >
            {(['light', 'dark', 'system'] as const).map((v) => (
              <ToggleGroupItem key={v} value={v}>
                {t(`settings.reading.themes.${v}`)}
              </ToggleGroupItem>
            ))}
          </ToggleGroup>
        </SettingRow>
        <SettingRow icon={Paintbrush} label={t('settings.reading.useWorkTheme')}>
          <Switch
            checked={data.use_work_theme}
            onCheckedChange={(v) => update.mutate({ use_work_theme: v })}
            aria-label={t('settings.reading.useWorkTheme')}
          />
        </SettingRow>
        <SettingRow
          icon={BookImage}
          label={t('settings.reading.preferOriginalCover')}
          hint={t('settings.reading.preferOriginalCoverHint')}
        >
          <Switch
            checked={data.prefer_original_cover}
            onCheckedChange={(v) => update.mutate({ prefer_original_cover: v })}
            aria-label={t('settings.reading.preferOriginalCover')}
          />
        </SettingRow>
      </SettingGroup>

      {platform === 'windows' && <DesktopFonts />}

      <SettingGroup title={t('settings.reading.groupText')}>
        <div
          className="work-root rounded-t-xl bg-paper px-5 py-5 @min-[36rem]:px-8 @min-[36rem]:py-6"
          style={style}
          role="region"
          aria-label={t('settings.reading.preview')}
        >
          <div className="mb-3 flex items-center gap-2 text-xs text-ink-muted">
            <Eye className="size-3.5" aria-hidden />
            {t('settings.reading.preview')}
          </div>
          <div className="prose-book mx-auto max-w-[var(--reading-width)]">
            <p>{t('settings.reading.previewText')}</p>
            <p>
              <span className="mk-say" style={{ '--speaker-color': '#3c8d6e' } as React.CSSProperties}>
                <span className="mk-speaker">{t('settings.reading.previewSpeaker')}</span>
                {t('settings.reading.previewSpeech')}
              </span>
            </p>
            <p className="mb-0!">
              <span className="font-bold text-[#a8770e] dark:text-[#f2c14e]">
                {t('settings.reading.previewEmphasis')}
              </span>
            </p>
          </div>
        </div>

        <SettingRow wide icon={Type} label={t('settings.reading.font')}>
          {choice(t('settings.reading.font'), 'font_family', ['work', 'serif', 'sans'] as const, (v) =>
            t(`settings.reading.fonts.${v}`),
          )}
        </SettingRow>
        <SettingRow wide icon={CaseSensitive} label={t('settings.reading.fontSize')}>
          {slider('font_size', 14, 24, 1, 'px')}
        </SettingRow>
        <SettingRow wide icon={Rows3} label={t('settings.reading.lineHeight')}>
          {slider('line_height', 1.5, 2.4, 0.1)}
        </SettingRow>
        <SettingRow wide icon={Columns2} label={t('settings.reading.width')}>
          {slider('max_width', 32, 52, 1, t('settings.reading.characters'))}
        </SettingRow>
        <SettingRow wide icon={IndentIncrease} label={t('settings.reading.indent')}>
          {choice(t('settings.reading.indent'), 'indent', ['work', 'on', 'off'] as const, (v) =>
            t(`settings.reading.indents.${v}`),
          )}
        </SettingRow>
      </SettingGroup>

      <SettingGroup title={t('settings.reading.groupMotion')}>
        <SettingRow
          icon={ArrowUpDown}
          label={t('reader.turnNavigation')}
          hint={t('settings.reading.turnNavigationHint')}
        >
          <Switch
            aria-label={t('reader.turnNavigation')}
            checked={local.turn_navigation}
            onCheckedChange={(v) => patch({ turn_navigation: v })}
          />
        </SettingRow>
        <SettingRow icon={Timer} label={t('reader.timedChoices')} hint={t('reader.timedSettingHint')}>
          <Switch
            aria-label={t('reader.timedChoices')}
            checked={local.timed_choices}
            onCheckedChange={(v) => patch({ timed_choices: v })}
          />
        </SettingRow>
        <SettingRow wide icon={AlignJustify} label={t('settings.reading.typewriter')}>
          {choice(t('settings.reading.typewriter'), 'typewriter', ['instant', 'normal', 'slow'] as const, (v) =>
            t(`settings.reading.typewriters.${v}`),
          )}
        </SettingRow>
        <SettingRow wide icon={Wind} label={t('settings.reading.motion')}>
          {choice(t('settings.reading.motion'), 'reduce_motion', ['system', 'on', 'off'] as const, (v) =>
            t(`settings.reading.motions.${v}`),
          )}
        </SettingRow>
        <SettingRow icon={ListChecks} label={t('settings.reading.toolHints')}>
          <Switch
            checked={local.tool_hints}
            onCheckedChange={(v) => patch({ tool_hints: v })}
            aria-label={t('settings.reading.toolHints')}
          />
        </SettingRow>
      </SettingGroup>
    </section>
  )
}
