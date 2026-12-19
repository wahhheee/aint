import { useEffect, useEffectEvent } from 'react'
import { useLocation, useNavigate } from 'react-router'

import { native, platform, tellHost } from './bridge'

function topOverlay() {
  return document.querySelector(
    '[role="dialog"][data-state="open"], [role="alertdialog"], [role="menu"][data-state="open"], [role="listbox"][data-state="open"], [data-slot="popover-content"][data-state="open"]',
  )
}

function closeDrawer() {
  const scrim = document.querySelector<HTMLButtonElement>('.shelf-scrim, .tree-scrim')
  scrim?.click()
  return !!scrim
}

/** 阅读和编辑共用路由拦截器。先让最上层浮层处理退出，避免系统返回跳过保存提示。 */
function dismissOverlay() {
  const overlay = topOverlay()
  if (!overlay) return closeDrawer()
  const target = document.activeElement ?? overlay
  target.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
  return true
}

export function useHostNavigation() {
  const { pathname } = useLocation()
  const navigate = useNavigate()
  useEffect(() => {
    if (!native) return
    if (platform === 'android') tellHost('saveRoute', pathname)
    const back = () => {
      if (dismissOverlay()) return
      if (pathname === '/' && platform === 'android') {
        tellHost('minimize')
      } else if (((window.history.state as { idx?: number } | null)?.idx ?? 0) > 0) {
        void navigate(-1)
      } else if (pathname !== '/') {
        void navigate(pathname.startsWith('/edit/') ? '/studio' : '/', { replace: true })
      }
    }
    const command = (e: Event) => {
      if ((e as CustomEvent<string>).detail === 'back') {
        e.preventDefault()
        back()
      } else if ((e as CustomEvent<string>).detail === 'forward') {
        e.preventDefault()
        if (!dismissOverlay()) void navigate(1)
      }
    }
    const key = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.isComposing || e.repeat || e.shiftKey || e.metaKey) return
      if (e.key === 'Escape' && !topOverlay() && closeDrawer()) {
        e.preventDefault()
        return
      }
      if (e.altKey && e.key === 'ArrowLeft') {
        e.preventDefault()
        back()
        return
      }
      if (document.querySelector('[role="dialog"], [role="alertdialog"], [role="menu"]')) return
      if (e.altKey && e.key === 'ArrowRight') {
        e.preventDefault()
        void navigate(1)
      } else if (e.ctrlKey && !e.altKey) {
        const target = e.key === ',' ? '/settings' : e.key === '1' ? '/' : undefined
        if (target && target !== pathname) {
          e.preventDefault()
          void navigate(target)
        }
      }
    }
    window.addEventListener('aint:command', command)
    window.addEventListener('keydown', key)
    return () => {
      window.removeEventListener('aint:command', command)
      window.removeEventListener('keydown', key)
    }
  }, [pathname, navigate])
}

export function useWindowTitle(title?: string) {
  useEffect(() => {
    if (platform !== 'windows') return
    const label = title ? title.replace(/[\r\n\t]/g, ' ').slice(0, 140) + '  ·  AINT' : 'AINT'
    tellHost('title', label)
    return () => tellHost('title', 'AINT')
  }, [title])
}

/** 一个页面只有一个活动侧栏，标题栏与键盘始终操作同一目标。 */
export function useWindowSidebar(label: string, toggle: () => void) {
  const run = useEffectEvent(() => {
    if (!document.querySelector('[role="dialog"]:not(:has(#reader-turn-index)), [role="alertdialog"], [role="menu"]'))
      toggle()
  })
  useEffect(() => {
    if (platform !== 'windows') return
    tellHost('sidebar', label)
    const command = (e: Event) => {
      if ((e as CustomEvent<string>).detail !== 'sidebar') return
      e.preventDefault()
      run()
    }
    const key = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.repeat || e.isComposing || !e.ctrlKey || e.altKey || e.metaKey || e.shiftKey) return
      if (e.key.toLowerCase() !== 'b') return
      e.preventDefault()
      run()
    }
    window.addEventListener('aint:command', command)
    window.addEventListener('keydown', key)
    return () => {
      window.removeEventListener('aint:command', command)
      window.removeEventListener('keydown', key)
      tellHost('sidebar', '')
    }
  }, [label])
}
