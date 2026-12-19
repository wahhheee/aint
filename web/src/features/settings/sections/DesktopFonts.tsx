import { useQuery } from '@tanstack/react-query'
import { BookOpen, ChevronsUpDown, Code2, Type } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Command, CommandEmpty, CommandInput, CommandItem, CommandList } from '@/components/ui/command'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { currentFont, fontStack, setFont, systemFonts, type DesktopFont, type FontRole } from '@/platform/desktopFonts'

import { SettingGroup, SettingRow } from './SettingRow'

const icons = { ui: Type, book: BookOpen, code: Code2 }

export function DesktopFonts() {
  const { t } = useTranslation()
  return (
    <SettingGroup
      title={t('settings.reading.desktopFonts.title')}
      description={t('settings.reading.desktopFonts.description')}
    >
      <FontPicker role="ui" />
      <FontPicker role="book" />
      <FontPicker role="code" />
    </SettingGroup>
  )
}

function FontPicker({ role }: { role: FontRole }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [font, select] = useState(() => currentFont(role))
  const [preview, highlight] = useState('')
  const fonts = useQuery({
    queryKey: ['desktopFonts'],
    queryFn: systemFonts,
    enabled: open,
    staleTime: Infinity,
  })
  const label = t(`settings.reading.desktopFonts.${role}`)
  const system = t('settings.reading.desktopFonts.system')
  const shown = font?.label ?? system
  const reset = '@system'

  function choose(next: DesktopFont | null) {
    setFont(role, next)
    select(next)
    setOpen(false)
  }

  return (
    <SettingRow wide icon={icons[role]} label={label} hint={t(`settings.reading.desktopFonts.${role}Hint`)}>
      <Popover
        open={open}
        onOpenChange={(value) => {
          if (value) highlight(font?.name ?? reset)
          setOpen(value)
        }}
      >
        <PopoverTrigger asChild>
          <Button
            variant="outline"
            aria-label={label + ' · ' + shown}
            className="w-full justify-between @min-[36rem]:w-56"
          >
            <span className="truncate">{shown}</span>
            <ChevronsUpDown className="size-3.5 text-ink-muted" />
          </Button>
        </PopoverTrigger>
        <PopoverContent align="end" className="w-80 p-0">
          <Command label={label} value={preview} onValueChange={highlight}>
            <CommandInput placeholder={t('settings.reading.desktopFonts.search')} />
            <div
              aria-hidden
              className="truncate border-b border-rule px-3 py-3 text-center text-lg"
              style={{ fontFamily: fontStack(role, preview === reset ? undefined : preview) }}
            >
              {t('settings.reading.desktopFonts.sample')}
            </div>
            <CommandList className="max-h-[min(16rem,38vh)]">
              <CommandItem value={reset} keywords={[system]} data-checked={!font} onSelect={() => choose(null)}>
                {system}
              </CommandItem>
              {fonts.isPending ? (
                <p className="p-3 text-sm text-ink-muted">{t('common.loading')}</p>
              ) : fonts.isError ? (
                <p className="p-3 text-sm text-danger">{t('settings.reading.desktopFonts.error')}</p>
              ) : (
                <CommandEmpty>{t('settings.reading.desktopFonts.empty')}</CommandEmpty>
              )}
              {fonts.data?.map((item) => (
                <CommandItem
                  key={item.name}
                  value={item.name}
                  keywords={[item.label]}
                  data-checked={item.name === font?.name}
                  onSelect={() => choose(item)}
                >
                  <span className="truncate">{item.label}</span>
                  {item.label !== item.name && <span className="truncate text-xs text-ink-muted">{item.name}</span>}
                </CommandItem>
              ))}
            </CommandList>
          </Command>
        </PopoverContent>
      </Popover>
    </SettingRow>
  )
}
