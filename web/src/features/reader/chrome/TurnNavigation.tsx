import { ChevronDown, ChevronRight, ChevronUp } from 'lucide-react'
import { useLayoutEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useUI } from '@/stores/ui'

export function TurnNavigation({ onStep }: { onStep: (direction: -1 | 1) => void }) {
  const { t } = useTranslation()
  const marginRef = useRef<HTMLDivElement>(null)
  const [beside, setBeside] = useState(false)
  const [edgeOpen, setEdgeOpen] = useState(false)
  const preferredOpen = useUI((s) => s.turnNavigationOpen)
  const setPreferredOpen = useUI((s) => s.setTurnNavigationOpen)

  useLayoutEffect(() => {
    const margin = marginRef.current!
    const measure = () => {
      // 右侧留白至少容纳 16px 间距、40px 按钮和 8px 外侧余量。
      const fits = margin.getBoundingClientRect().width >= 64
      setBeside(fits)
      if (fits) setEdgeOpen(false)
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(margin)
    return () => observer.disconnect()
  }, [])

  const open = beside ? preferredOpen : edgeOpen
  const setOpen = beside ? setPreferredOpen : setEdgeOpen
  const toggleLabel = t(open ? 'reader.collapseTurnNavigation' : 'reader.expandTurnNavigation')
  return (
    <div className="turn-navigation-margin" ref={marginRef}>
      <nav data-beside={beside} aria-label={t('reader.turnNavigation')} data-open={open} className="turn-navigation">
        <Button
          variant="ghost"
          size="icon"
          className="turn-step top-0"
          disabled={!open}
          aria-hidden={!open}
          aria-label={t('reader.previousTurnStart')}
          title={t('reader.previousTurnStart')}
          onClick={() => onStep(-1)}
        >
          <ChevronUp />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          className="turn-navigation-toggle"
          aria-label={toggleLabel}
          title={toggleLabel}
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          <ChevronRight />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          className="turn-step bottom-0"
          disabled={!open}
          aria-hidden={!open}
          aria-label={t('reader.nextTurnStart')}
          title={t('reader.nextTurnStart')}
          onClick={() => onStep(1)}
        >
          <ChevronDown />
        </Button>
      </nav>
    </div>
  )
}
