import { BookOpenText, LibraryBig, PanelLeft, PenLine, Settings2, type LucideIcon } from 'lucide-react'
import { useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { NavLink, Outlet, useLocation, useMatch } from 'react-router'

import { useSystemInfo, useWorks } from '@/api/queries'
import { Brand } from '@/components/brand/BrandMark'
import { ThemeSwitch } from '@/components/common/ThemeSwitch'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { coverColor } from '@/features/library/coverColor'
import { cn } from '@/lib/utils'
import { useMediaQuery } from '@/lib/useMediaQuery'
import { platform } from '@/platform/bridge'
import { useWindowSidebar } from '@/platform/navigation'

import './shell.css'

export function ShellLayout() {
  const mainRef = useRef<HTMLElement>(null)
  const narrow = useMediaQuery('(max-width: 959px)')
  const drawer = platform === 'windows' && narrow
  const { pathname } = useLocation()
  useLayoutEffect(() => {
    mainRef.current?.scrollTo({ top: 0 })
  }, [pathname])

  return (
    <div className="shelf-frame">
      <Navigation key={drawer ? pathname : ''} drawer={drawer} />
      <main ref={mainRef} className="shelf-scroll scroll-stable min-h-0 min-w-0 flex-1">
        <div className="shelf-content mx-auto w-full max-w-[1200px]">
          <Outlet />
        </div>
      </main>
    </div>
  )
}

function Navigation({ drawer }: { drawer: boolean }) {
  const { t } = useTranslation()
  const works = useWorks()
  const current = useMatch('/works/:workId')?.params.workId
  const [compact, setCompact] = useState(() => localStorage.getItem('aint.sidebar') === 'compact')
  const [drawerOpen, setDrawerOpen] = useState(false)
  const collapsed = drawer ? !drawerOpen : compact
  const toggle = () => {
    if (drawer) return setDrawerOpen(!drawerOpen)
    localStorage.setItem('aint.sidebar', collapsed ? 'expanded' : 'compact')
    setCompact(!collapsed)
  }
  useWindowSidebar(t(collapsed ? 'nav.expand' : 'nav.collapse'), toggle)
  return (
    <>
      {drawer && drawerOpen && <button aria-label={t('nav.collapse')} className="shelf-scrim" onClick={toggle} />}
      <nav className="shelf-nav" data-compact={collapsed} aria-label={t('nav.main')}>
        <div className="shelf-nav-heading">
          {platform !== 'windows' && (
            <button
              type="button"
              aria-label={collapsed ? t('nav.expand') : t('nav.collapse')}
              aria-expanded={!collapsed}
              title={collapsed ? t('nav.expand') : t('nav.collapse')}
              onClick={toggle}
              className="shelf-nav-toggle"
            >
              <PanelLeft size={17} />
            </button>
          )}
          <div className="shelf-nav-label flex min-w-0 flex-1 items-center justify-between">
            {platform === 'browser' ? (
              <Brand />
            ) : (
              <span className="text-xs font-medium text-ink-muted">{t('nav.libraryGroup')}</span>
            )}
            <FakeModelBadge compact />
          </div>
        </div>
        <NavItem to="/" icon={LibraryBig} label={t('nav.library')} selected={current !== undefined} />
        <NavItem to="/studio" icon={PenLine} label={t('nav.studio')} />
        <div className="shelf-works">
          <h2 className="flex items-center gap-2 px-3 pb-2 text-xs text-ink-muted">
            <BookOpenText size={14} />
            {t('nav.works')}
          </h2>
          <ul className="no-scrollbar min-h-0 flex-1 space-y-0.5 overflow-y-auto pb-3">
            {works.data?.map((w) => (
              <li key={w.id}>
                <NavLink
                  to={`/works/${encodeURIComponent(w.id)}`}
                  title={w.title}
                  className={cn(
                    'flex h-9 items-center gap-3 rounded-md px-3.5 text-[13px] text-ink-muted transition-colors hover:bg-hover hover:text-ink',
                    current === w.id && 'bg-selected text-ink',
                  )}
                >
                  <span
                    aria-hidden
                    className="h-4 w-1 shrink-0 rounded-[1px]"
                    style={{ backgroundColor: coverColor(w.id) }}
                  />
                  <span className="truncate">{w.title}</span>
                </NavLink>
              </li>
            ))}
          </ul>
        </div>
        <div className="shelf-nav-bottom">
          <NavItem to="/settings" icon={Settings2} label={t('nav.settings')} />
          <div className="shelf-nav-label">
            <ThemeSwitch />
          </div>
        </div>
      </nav>
    </>
  )
}

function NavItem({
  to,
  icon: Icon,
  label,
  selected = false,
}: {
  to: string
  icon: LucideIcon
  label: string
  selected?: boolean
}) {
  return (
    <NavLink
      to={to}
      end={to === '/'}
      title={label}
      aria-label={label}
      className={({ isActive }) => cn('shelf-nav-item', (selected || isActive) && 'is-current')}
    >
      <span className="shelf-nav-icon">
        <Icon size={18} strokeWidth={1.8} />
      </span>
      <span className="shelf-nav-label">{label}</span>
    </NavLink>
  )
}

/** 使用内置演示模型时的提示：一粒泥金圆点 + 文字，悬停看说明。 */
function FakeModelBadge({ compact }: { compact?: boolean }) {
  const { t } = useTranslation()
  const { data: info } = useSystemInfo()
  if (!info?.fake_llm) return null
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          tabIndex={0}
          className="inline-flex min-w-0 items-center gap-2 rounded-md text-xs text-ink-muted outline-offset-2"
        >
          <span aria-hidden className="size-1.5 shrink-0 rounded-full bg-gold" />
          <span className={cn('truncate', compact && 'hidden sm:inline')}>{t('app.fakeBadge')}</span>
        </span>
      </TooltipTrigger>
      <TooltipContent className="max-w-64">{t('app.fakeHint')}</TooltipContent>
    </Tooltip>
  )
}
