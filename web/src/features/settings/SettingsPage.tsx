import {
  BookOpen,
  ChevronDown,
  Cpu,
  HardDrive,
  Info,
  Layers,
  ListChecks,
  Shield,
  Volume2,
  Wrench,
  type LucideIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { NavLink, useParams } from 'react-router'

import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { PageHeader } from '@/components/common/PageHeader'
import { cn } from '@/lib/utils'

import { AudioSection } from './sections/AudioSection'
import { BackgroundSection } from './sections/BackgroundSection'
import { AboutSection } from './sections/AboutSection'
import { ContextSection } from './sections/ContextSection'
import { DeveloperSection } from './sections/DeveloperSection'
import { ProvidersSection } from './sections/ProvidersSection'
import { ReadingSection } from './sections/ReadingSection'
import { StorageSection } from './sections/StorageSection'
import { AccessSection } from './sections/AccessSection'

const SECTIONS = [
  'providers',
  'background',
  'audio',
  'context',
  'reading',
  'storage',
  'access',
  'developer',
  'about',
] as const
type Section = (typeof SECTIONS)[number]

const ICONS: Record<Section, LucideIcon> = {
  access: Shield,
  providers: Cpu,
  background: ListChecks,
  audio: Volume2,
  context: Layers,
  reading: BookOpen,
  storage: HardDrive,
  developer: Wrench,
  about: Info,
}

export function SettingsPage() {
  const { t } = useTranslation()
  const { section } = useParams()
  const current: Section = SECTIONS.includes(section as Section) ? (section as Section) : 'providers'

  const CurrentIcon = ICONS[current]

  return (
    <>
      <PageHeader
        title={t('settings.title')}
        className="mb-6 lg:mb-10"
        actions={
          <div className="lg:hidden">
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="outline"
                  size="sm"
                  aria-label={t('settings.chooseSection', { section: t(`settings.sections.${current}`) })}
                >
                  <CurrentIcon className="text-gold" />
                  {t(`settings.sections.${current}`)}
                  <ChevronDown className="text-ink-muted" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="w-48">
                {SECTIONS.map((s) => {
                  const Icon = ICONS[s]
                  return (
                    <DropdownMenuItem key={s} asChild>
                      <NavLink
                        to={`/settings/${s}`}
                        aria-current={current === s ? 'page' : undefined}
                        className={cn(current === s && 'bg-selected')}
                      >
                        <Icon aria-hidden className={cn(current === s && 'text-gold')} />
                        {t(`settings.sections.${s}`)}
                      </NavLink>
                    </DropdownMenuItem>
                  )
                })}
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        }
      />
      <div className="grid grid-cols-1 gap-8 lg:grid-cols-[184px_minmax(0,680px)] lg:gap-14">
        <nav aria-label={t('settings.title')} className="hidden lg:sticky lg:top-10 lg:block lg:self-start">
          <ul className="flex flex-col gap-0.5">
            {SECTIONS.map((s) => {
              const Icon = ICONS[s]
              const active = s === current
              return (
                <li key={s} className={cn(s === 'storage' && 'mt-2 border-t border-rule pt-2')}>
                  <NavLink
                    to={`/settings/${s}`}
                    aria-current={active ? 'page' : undefined}
                    className={cn(
                      'group flex h-9 items-center gap-3 rounded-lg px-3 text-sm whitespace-nowrap text-ink-muted transition-colors hover:bg-hover hover:text-ink',
                      active && 'bg-selected text-ink',
                    )}
                  >
                    <Icon
                      className={cn(
                        'size-4 shrink-0',
                        active ? 'text-gold' : 'text-ink-faint group-hover:text-ink-muted',
                      )}
                      strokeWidth={1.75}
                    />
                    {t(`settings.sections.${s}`)}
                  </NavLink>
                </li>
              )
            })}
          </ul>
        </nav>
        <div className="@container min-w-0">
          {current === 'providers' && <ProvidersSection />}
          {current === 'audio' && <AudioSection />}
          {current === 'background' && <BackgroundSection />}
          {current === 'context' && <ContextSection />}
          {current === 'reading' && <ReadingSection />}
          {current === 'storage' && <StorageSection />}
          {current === 'access' && <AccessSection />}
          {current === 'developer' && <DeveloperSection />}
          {current === 'about' && <AboutSection />}
        </div>
      </div>
    </>
  )
}
