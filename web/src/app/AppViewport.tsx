import { useEffect, useLayoutEffect, useRef, type ReactNode } from 'react'

import { useMediaQuery } from '@/lib/useMediaQuery'
import { tellHost } from '@/platform/bridge'
import { useUpdateMonitor } from '@/platform/update'

import { SettingsSync } from './providers'

/** 横幅和页面共用可见视口。手机软键盘弹出或收起时，两者一起跟随可见区域。 */
export function AppViewport({ children }: { children: ReactNode }) {
  useUpdateMonitor()
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    tellHost('ready')
  }, [])
  const mobile = useMediaQuery('(max-width: 767px)')
  useLayoutEffect(() => {
    const frame = ref.current
    const viewport = window.visualViewport
    if (!mobile || !frame || !viewport) return
    const fit = () => {
      if (viewport.scale !== 1) return
      frame.style.top = `${viewport.offsetTop}px`
      frame.style.height = `${viewport.height}px`
    }
    fit()
    viewport.addEventListener('resize', fit)
    viewport.addEventListener('scroll', fit)

    return () => {
      viewport.removeEventListener('resize', fit)
      viewport.removeEventListener('scroll', fit)
      frame.style.removeProperty('top')
      frame.style.removeProperty('height')
    }
  }, [mobile])

  return (
    <div ref={ref} className="fixed inset-x-0 top-0 flex h-dvh flex-col">
      <SettingsSync />
      {children}
    </div>
  )
}
