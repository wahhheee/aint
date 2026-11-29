import { useLayoutEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { guideHTML, guideChapters } from './guide'

export function GuidePanel({ chapter, field, onClose }: { chapter: string; field: string; onClose: () => void }) {
  const { t } = useTranslation()
  const root = useRef<HTMLDivElement>(null)
  const [section, setSection] = useState(chapter || '通用约定')
  const content = useMemo(() => guideHTML(section), [section])
  useLayoutEffect(() => {
    const host = root.current
    if (!host) return
    host.scrollTop = 0
    if (section !== chapter || !field) return
    const code = Array.from(host.querySelectorAll('td:first-child code,h3 code')).find(
      (c) => c.textContent === field || c.textContent.endsWith('.' + field),
    )
    const block = code?.closest('tr,h3')
    if (block) {
      block.scrollIntoView({ block: 'center' })
      block.classList.add('guide-target')
    }
  }, [chapter, field, section])

  return (
    <aside className="guide-panel" aria-label={t('editor.help')}>
      <header>
        <h2>{t('editor.help')}</h2>
        <Button size="sm" variant="ghost" onClick={onClose}>
          {t('editor.close')}
        </Button>
      </header>
      <label className="flex items-center gap-2 border-b border-rule px-3 py-2 text-xs text-ink-muted">
        {t('editor.guideChapter')}
        <select
          className="min-w-0 flex-1 rounded border border-rule bg-paper px-2 py-1 text-ink"
          value={section}
          onChange={(e) => setSection(e.target.value)}
        >
          {(chapter && !guideChapters.includes(chapter) ? [chapter, ...guideChapters] : guideChapters).map((name) => (
            <option key={name} value={name}>
              {name}
            </option>
          ))}
        </select>
      </label>
      <div className="guide-body" ref={root}>
        {content ? (
          <div dangerouslySetInnerHTML={{ __html: content }} />
        ) : (
          <p>{t(chapter === 'memory/' ? 'editor.memory' : 'editor.noHelp')}</p>
        )}
      </div>
    </aside>
  )
}
