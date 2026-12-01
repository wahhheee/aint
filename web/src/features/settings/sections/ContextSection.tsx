import { BookMarked, Gauge, Layers, MessageSquare, TextCursorInput, Wrench } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { useModels, useSettings, useSystemInfo, useUpdateSettings } from '@/api/queries'
import type { ContextSettings } from '@/api/types'
import { Input } from '@/components/ui/input'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { confirmContextBudget } from '@/lib/confirmContextBudget'
import { formatTokens } from '@/lib/format'

import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

const BUDGETS = [32_000, 64_000, 128_000, 256_000, 512_000]
const limitIcons = { max_calls: MessageSquare, max_tool_calls: Wrench, max_output: TextCursorInput }
const KEEPS = [6_000, 12_000, 24_000, 48_000]

export function ContextSection() {
  const { t } = useTranslation()
  const { data } = useSettings()
  const models = useModels()
  const system = useSystemInfo()
  const update = useUpdateSettings()
  if (!data) return null
  const ctx = data.context
  const lightModel = models.data?.find((m) => m.id === data.models.light)
  const patch = (c: Partial<ContextSettings>) => update.mutate({ context: c })
  const changeTokens = async (key: 'budget' | 'keep_recent', value: string) => {
    if (!value) return
    const next = Number(value)
    if (key === 'budget' && !(await confirmContextBudget(next, ctx.budget))) return
    patch({ [key]: next })
  }

  const tokens = (key: 'budget' | 'keep_recent', values: number[]) => (
    <ToggleGroup
      type="single"
      variant="segmented"
      className="max-w-full data-[variant=segmented]:flex data-[variant=segmented]:flex-wrap"
      aria-label={t(key === 'budget' ? 'settings.context.budget' : 'settings.context.keepRecent')}
      value={String(ctx[key])}
      disabled={update.isPending}
      onValueChange={(v) => void changeTokens(key, v)}
    >
      {/* 当前值不在预设里时（直接改过设置）也显示出来 */}
      {(values.includes(ctx[key]) ? values : [...values, ctx[key]].sort((a, b) => a - b)).map((v) => (
        <ToggleGroupItem key={v} value={String(v)} className="min-w-0 px-1.5 tabular @min-[36rem]:px-2.5">
          {formatTokens(v)}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  )

  return (
    <section>
      <SectionTitle description={t('settings.context.intro')}>{t('settings.sections.context')}</SectionTitle>
      <SettingGroup title={t('settings.context.memory')}>
        <SettingRow wide icon={Gauge} label={t('settings.context.budget')} hint={t('settings.context.budgetHint')}>
          {tokens('budget', BUDGETS)}
        </SettingRow>
        <SettingRow
          wide
          icon={BookMarked}
          label={t('settings.context.keepRecent')}
          hint={t('settings.context.keepRecentHint')}
        >
          {tokens('keep_recent', KEEPS)}
        </SettingRow>
        <SettingRow
          wide
          icon={Layers}
          label={t('settings.context.mode')}
          hint={
            lightModel
              ? t('settings.context.modeHint', { model: lightModel.display_name || lightModel.name })
              : t('settings.context.noLight')
          }
        >
          <ToggleGroup
            type="single"
            variant="segmented"
            aria-label={t('settings.context.mode')}
            value={ctx.mode}
            onValueChange={(v) => v && patch({ mode: v as ContextSettings['mode'] })}
          >
            <ToggleGroupItem value="inline">{t('settings.context.inline')}</ToggleGroupItem>
            <ToggleGroupItem value="separate" disabled={!lightModel && ctx.mode !== 'separate'}>
              {t('settings.context.separate')}
            </ToggleGroupItem>
          </ToggleGroup>
        </SettingRow>
      </SettingGroup>
      <SettingGroup title={t('settings.context.limits')} description={t('playSettings.zeroHint')}>
        {(['max_calls', 'max_tool_calls', 'max_output'] as const).map((k) => (
          <SettingRow key={k} icon={limitIcons[k]} label={t(`playSettings.${k}`)}>
            <Input
              key={`${k}-${ctx[k]}`}
              aria-label={t(`playSettings.${k}`)}
              type="number"
              min={0}
              max={k === 'max_calls' ? 50 : k === 'max_tool_calls' ? 200 : 128000}
              className="w-20 text-right tabular @min-[36rem]:w-28"
              defaultValue={ctx[k] || ''}
              placeholder={system.data?.turn_defaults[k].toString()}
              onBlur={(e) => {
                if (e.currentTarget.validity.valid && Number(e.target.value) !== ctx[k])
                  patch({ [k]: Number(e.target.value) })
              }}
            />
          </SettingRow>
        ))}
      </SettingGroup>
    </section>
  )
}
