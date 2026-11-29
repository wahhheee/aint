import { useEffect, useRef } from 'react'
import { X } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { isDirty, type OpenFile } from './session'

export function EditorTabs({
  tabs,
  active,
  onSelect,
  onClose,
}: {
  tabs: OpenFile[]
  active?: string
  onSelect: (path: string) => void
  onClose: (path: string) => void
}) {
  const { t } = useTranslation()
  const list = useRef<HTMLDivElement>(null)
  useEffect(() => {
    list.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }, [active])
  const names = tabs.map((f) => f.path.split('/').at(-1))

  return (
    <div ref={list} className="editor-tabs" role="tablist" aria-label={t('editor.openFiles')}>
      {tabs.map((file, i) => {
        const dirty = isDirty(file)
        const name = names.indexOf(names[i]) === names.lastIndexOf(names[i]) ? names[i] : file.path

        return (
          <div key={file.revision} className={'editor-tab' + (file.path === active ? ' active' : '')}>
            <button
              role="tab"
              aria-label={file.path}
              aria-description={dirty ? t('editor.dirty') : undefined}
              aria-selected={file.path === active}
              tabIndex={file.path === active ? 0 : -1}
              title={file.path}
              onClick={() => onSelect(file.path)}
              onKeyDown={(e) => {
                const positions: Record<string, number> = {
                  ArrowLeft: (i + tabs.length - 1) % tabs.length,
                  ArrowRight: (i + 1) % tabs.length,
                  Home: 0,
                  End: tabs.length - 1,
                }
                const next = positions[e.key]
                if (next === undefined) return
                e.preventDefault()
                onSelect(tabs[next].path)
                list.current?.querySelectorAll<HTMLButtonElement>('[role="tab"]')[next]?.focus()
              }}
            >
              {name}
            </button>
            <button
              className={'editor-tab-close' + (dirty ? ' dirty' : '')}
              aria-label={t('editor.closeTab', { path: file.path })}
              title={t('editor.closeTab', { path: file.path })}
              onClick={() => onClose(file.path)}
            >
              {dirty && <i aria-hidden />}
              <X aria-hidden size={13} />
            </button>
          </div>
        )
      })}
    </div>
  )
}
