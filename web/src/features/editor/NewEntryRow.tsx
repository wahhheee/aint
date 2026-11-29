import { useRef, useState, type RefObject } from 'react'
import { FileText, Folder } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { errorMessage } from '@/api/errors'

export interface NewEntry {
  parent: string
  kind: 'create' | 'directory'
}

interface Props {
  entry: NewEntry
  inputRef: RefObject<HTMLInputElement | null>
  indent: number
  exists: (path: string) => boolean
  create: (kind: NewEntry['kind'], path: string) => Promise<void>
  finish: () => void
}

export function NewEntryRow({ entry, inputRef, indent, exists, create, finish }: Props) {
  const { t } = useTranslation()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const finished = useRef(false)
  const composing = useRef(false)
  const Icon = entry.kind === 'directory' ? Folder : FileText

  async function submit(name: string) {
    if (finished.current || composing.current) return
    if (!name.trim()) {
      finished.current = true
      finish()

      return
    }
    const path = entry.parent ? entry.parent + '/' + name : name
    if (name === '.' || name === '..' || /[\\/:]/.test(name)) {
      setError(t('editor.singleName'))

      return
    }
    if (exists(path)) {
      setError(t('editor.nameExists'))

      return
    }
    finished.current = true
    setBusy(true)
    try {
      await create(entry.kind, path)
      finish()
    } catch (e) {
      setError(errorMessage(e))
      setBusy(false)
      finished.current = false
    }
  }

  return (
    <div className="editor-new-entry" style={{ paddingInlineStart: indent }}>
      <div className="flex min-w-0 items-center">
        <Icon aria-hidden />
        <input
          ref={inputRef}
          autoFocus
          autoComplete="off"
          spellCheck={false}
          readOnly={busy}
          aria-label={t(entry.kind === 'directory' ? 'editor.folderName' : 'editor.fileName')}
          aria-invalid={!!error}
          aria-describedby={error ? 'tree-name-error' : undefined}
          onChange={() => setError('')}
          onCompositionStart={() => {
            composing.current = true
          }}
          onCompositionEnd={() => {
            composing.current = false
          }}
          onBlur={(e) => void submit(e.currentTarget.value)}
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing || composing.current || e.nativeEvent.keyCode === 229) return
            if (e.key === 'Enter') {
              e.preventDefault()
              void submit(e.currentTarget.value)
            }
            if (e.key === 'Escape') {
              e.preventDefault()
              e.stopPropagation()
              if (!finished.current) {
                finished.current = true
                finish()
              }
            }
          }}
        />
      </div>
      {error && (
        <p id="tree-name-error" role="alert" className="mt-1 text-xs text-danger">
          {error}
        </p>
      )}
    </div>
  )
}
