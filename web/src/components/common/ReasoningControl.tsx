import { useTranslation } from 'react-i18next'

import type { Reasoning } from '@/api/types'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'

interface Props {
  label: string
  value: Reasoning
  onChange: (level: Reasoning) => void
  variant?: 'outline' | 'segmented'
  disabled?: boolean
}

export function ReasoningControl({ label, value, onChange, disabled, variant = 'outline' }: Props) {
  const { t } = useTranslation()
  return (
    <ToggleGroup
      type="single"
      variant={variant}
      size="sm"
      aria-label={label}
      value={value}
      disabled={disabled}
      onValueChange={(v) => v && onChange(v as Reasoning)}
    >
      {(['off', 'low', 'medium', 'high'] as const).map((level) => (
        <ToggleGroupItem key={level} value={level}>
          {t(`reasoning.${level}`)}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  )
}
