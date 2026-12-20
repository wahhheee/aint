import {
  BookOpen,
  ArrowLeft,
  ChevronRight,
  Cpu,
  HardDrive,
  Info,
  Layers,
  ListChecks,
  Puzzle,
  RefreshCw,
  Shield,
  Wrench,
  type LucideIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { NavLink, useLocation, useNavigate, useParams } from 'react-router'

import { PageHeader } from '@/components/common/PageHeader'
import { useMediaQuery } from '@/lib/useMediaQuery'
import { cn } from '@/lib/utils'
import { native, platform } from '@/platform/bridge'
import { useWindowTitle } from '@/platform/navigation'

import { BackgroundSection } from './sections/BackgroundSection'
import { AboutSection } from './sections/AboutSection'
import { ContextSection } from './sections/ContextSection'
import { DeveloperSection } from './sections/DeveloperSection'
import { ProvidersSection } from './sections/ProvidersSection'
import { ReadingSection } from './sections/ReadingSection'
import { SkillSection } from './sections/SkillSection'
import { StorageSection } from './sections/StorageSection'
import { AccessSection } from './sections/AccessSection'
import { UpdateSection } from './sections/UpdateSection'

const SECTIONS = (
  [
    'providers',
    'background',
    'context',
    'reading',
    'storage',
    'access',
    'skill',
    'developer',
    'update',
    'about',
  ] as const
).filter((s) => (s !== 'skill' || platform === 'windows') && (s !== 'update' || native))
type Section = (typeof SECTIONS)[number]

const ICONS: Record<Section, LucideIcon> = {
  access: Shield,
  providers: Cpu,
  background: ListChecks,
  context: Layers,
  reading: BookOpen,
  storage: HardDrive,
  skill: Puzzle,
  developer: Wrench,
  update: RefreshCw,
  about: Info,
}

export function SettingsPage() {
  const { t } = useTranslation()
  const { section } = useParams()
  const current: Section = SECTIONS.includes(section as Section) ? (section as Section) : 'providers'

  const wide = useMediaQuery('(min-width: 1024px)')
  const state = useLocation().state as { fromSettings?: boolean } | null
  const navigate = useNavigate()
  const listing = !wide && !section
  useWindowTitle(listing ? t('settings.title') : t('settings.title') + '  /  ' + t(`settings.sections.${current}`))

  function back() {
    if (state?.fromSettings) void navigate(-1)
    else void navigate('/settings', { replace: true })
  }

  return (
    <>
      {listing || wide ? (
        <PageHeader title={t('settings.title')} className="lg:mb-10" />
      ) : (
        platform !== 'windows' && (
          <button
            type="button"
            className="mb-3 -ml-3 flex h-11 items-center gap-2 rounded-lg px-3 text-sm text-ink-muted hover:bg-hover"
            onClick={back}
          >
            <ArrowLeft size={19} />
            {t('settings.back')}
          </button>
        )
      )}
      <div className="grid grid-cols-1 gap-8 lg:grid-cols-[184px_minmax(0,680px)] lg:gap-14">
        {(wide || listing) && <SettingsMenu current={wide ? current : undefined} />}
        {!listing && (
          <div className="@container min-w-0">
            {current === 'providers' && <ProvidersSection />}
            {current === 'background' && <BackgroundSection />}
            {current === 'context' && <ContextSection />}
            {current === 'reading' && <ReadingSection />}
            {current === 'storage' && <StorageSection />}
            {current === 'access' && <AccessSection />}
            {current === 'skill' && <SkillSection />}
            {current === 'developer' && <DeveloperSection />}
            {current === 'update' && <UpdateSection />}
            {current === 'about' && <AboutSection />}
          </div>
        )}
      </div>
    </>
  )
}

function SettingsMenu({ current }: { current?: Section }) {
  const { t } = useTranslation()
  return (
    <nav aria-label={t('settings.title')} className="lg:sticky lg:top-10 lg:self-start">
      <ul className="flex flex-col gap-0.5">
        {SECTIONS.map((s) => {
          const Icon = ICONS[s]
          const active = s === current
          const title = t(`settings.sections.${s}`)
          const desc = native && s === 'storage' ? t('settings.transferHint') : t(`settings.hints.${s}`)
          return (
            <li
              key={s}
              className={cn(
                (s === 'storage' || s === (native ? 'update' : 'about')) && 'mt-2 border-t border-rule pt-2',
              )}
            >
              <NavLink
                to={`/settings/${s}`}
                state={!current ? { fromSettings: true } : undefined}
                aria-label={title}
                aria-current={active ? 'page' : undefined}
                className={cn(
                  'group flex items-center gap-3.5 rounded-xl px-2 py-3 text-ink transition-colors hover:bg-hover active:bg-selected lg:h-9 lg:gap-3 lg:rounded-lg lg:px-3 lg:py-0 lg:text-sm',
                  active ? 'bg-selected' : 'lg:text-ink-muted lg:hover:text-ink',
                )}
              >
                <Icon
                  aria-hidden
                  className={cn(
                    'size-5 shrink-0 text-gold lg:size-4',
                    !active && 'lg:text-ink-faint lg:group-hover:text-ink-muted',
                  )}
                  strokeWidth={1.75}
                />
                <span className="flex min-w-0 flex-1 flex-col gap-1">
                  <span>{title}</span>
                  {!current && <span className="text-xs leading-5 text-ink-muted">{desc}</span>}
                </span>
                {!current && <ChevronRight aria-hidden className="size-4 text-ink-faint" />}
              </NavLink>
            </li>
          )
        })}
      </ul>
    </nav>
  )
}
