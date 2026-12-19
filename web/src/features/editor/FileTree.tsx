import { useMemo, useRef, useState, type ReactNode } from 'react'
import { ChevronDown, ChevronRight, Ellipsis, FilePlus2, FileText, Folder, FolderPlus, Upload } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import type { Entry } from './api'
import { parentFolder } from './treePaths'
import { useTreeDrag } from './useTreeDrag'
import { NewEntryRow, type NewEntry } from './NewEntryRow'
import type { useFolderExpansion } from './useFolderExpansion'

export type FileAction = 'upload' | 'rename' | 'move' | 'delete'

interface Props {
  entries: Entry[]
  current?: string
  folders: ReturnType<typeof useFolderExpansion>
  disabled: boolean
  onMove: (from: string, to: string) => void
  onOpen: (path: string) => void
  onAction: (action: FileAction, path: string) => void
  onCreate: (kind: NewEntry['kind'], path: string) => Promise<void>
}

const collator = new Intl.Collator('zh-CN', { numeric: true })

export function FileTree({ entries, current, folders, onOpen, onAction, onCreate, onMove, disabled }: Props) {
  const { t } = useTranslation()
  const [pending, setPending] = useState<NewEntry | null>(null)
  const nameInput = useRef<HTMLInputElement>(null)
  const focusNameOnMenuClose = useRef(false)
  const paths = useMemo(() => new Set(entries.map((entry) => entry.path)), [entries])
  const { target, start, tree, preview, suppressClick, resetClick } = useTreeDrag(paths, folders.expand, onMove)
  const groups = useMemo(() => {
    const groups = new Map<string, Entry[]>()
    for (const entry of entries) {
      const parent = parentFolder(entry.path)
      const siblings = groups.get(parent) ?? []
      siblings.push(entry)
      groups.set(parent, siblings)
    }
    for (const siblings of groups.values())
      siblings.sort((a, b) => Number(!!b.directory) - Number(!!a.directory) || collator.compare(a.path, b.path))

    return groups
  }, [entries])

  function begin(parent: string, kind: NewEntry['kind']) {
    folders.expand(parent)
    setPending({ parent, kind })
    if (pending?.parent === parent && pending.kind === kind) nameInput.current?.focus()
  }

  function children(parent: string, depth: number): ReactNode {
    const indent = 8 + depth * 12

    return (
      <>
        {pending?.parent === parent && (
          <NewEntryRow
            key={pending.kind + ':' + parent}
            entry={pending}
            indent={indent}
            inputRef={nameInput}
            exists={(path) => paths.has(path)}
            create={onCreate}
            finish={() => setPending((current) => (current === pending ? null : current))}
          />
        )}
        {groups.get(parent)?.map((entry) => {
          const open = folders.expanded.has(entry.path)
          const Arrow = open ? ChevronDown : ChevronRight

          return (
            <div key={entry.path} className={target === entry.path ? 'tree-drop-target' : undefined}>
              <div
                data-entry-path={entry.path}
                data-directory={!!entry.directory}
                className={'editor-entry' + (entry.path === current ? ' selected' : '')}
              >
                <button
                  className="entry-open"
                  onPointerDown={(e) => !pending && !disabled && start(e, entry.path)}
                  style={{ paddingInlineStart: indent }}
                  title={entry.path}
                  aria-expanded={entry.directory ? open : undefined}
                  aria-current={entry.path === current ? 'true' : undefined}
                  onClick={() => (entry.directory ? folders.toggle(entry.path) : onOpen(entry.path))}
                >
                  {entry.directory ? (
                    <>
                      <Arrow />
                      <Folder />
                    </>
                  ) : (
                    <FileText />
                  )}
                  <span className="truncate">{entry.path.split('/').at(-1)}</span>
                </button>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <button className="entry-more" aria-label={entry.path + ' · ' + t('editor.actions')}>
                      <Ellipsis />
                    </button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent
                    onCloseAutoFocus={(e) => {
                      if (focusNameOnMenuClose.current) {
                        e.preventDefault()
                        focusNameOnMenuClose.current = false
                        nameInput.current?.focus()
                      }
                    }}
                  >
                    {entry.directory && (
                      <>
                        {(['create', 'directory'] as const).map((kind) => (
                          <DropdownMenuItem
                            key={kind}
                            onSelect={() => {
                              focusNameOnMenuClose.current = true
                              begin(entry.path, kind)
                            }}
                          >
                            {t(kind === 'create' ? 'editor.file' : 'editor.folder')}
                          </DropdownMenuItem>
                        ))}
                        <DropdownMenuItem onSelect={() => onAction('upload', entry.path)}>
                          {t('editor.upload')}
                        </DropdownMenuItem>
                      </>
                    )}
                    <DropdownMenuItem onSelect={() => onAction('rename', entry.path)}>
                      {t('editor.rename')}
                    </DropdownMenuItem>
                    <DropdownMenuItem disabled={disabled} onSelect={() => onAction('move', entry.path)}>
                      {t('editor.move')}
                    </DropdownMenuItem>
                    <DropdownMenuItem onSelect={() => onAction('delete', entry.path)}>
                      {t('editor.remove')}
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
              {entry.directory && open && children(entry.path, depth + 1)}
            </div>
          )
        })}
      </>
    )
  }

  return (
    <>
      <header className="flex items-center gap-1 px-2 py-1 text-xs text-ink-muted">
        <span className="mr-auto">{t('editor.files')}</span>
        {(
          [
            { kind: 'create', key: 'editor.file', Icon: FilePlus2 },
            { kind: 'directory', key: 'editor.folder', Icon: FolderPlus },
            { kind: 'upload', key: 'editor.upload', Icon: Upload },
          ] as const
        ).map(({ kind, key, Icon }) => (
          <Button
            key={kind}
            variant="ghost"
            size="icon-sm"
            title={t(key)}
            aria-label={t(key)}
            onClick={() => (kind === 'upload' ? onAction('upload', '') : begin('', kind))}
          >
            <Icon />
          </Button>
        ))}
      </header>
      <div
        className={'min-h-0 flex-1 overflow-auto' + (target === '' ? ' tree-drop-target' : '')}
        ref={tree}
        onPointerDownCapture={resetClick}
        onClickCapture={suppressClick}
      >
        {children('', 0)}
      </div>
      <div ref={preview} className="tree-drag-preview" aria-hidden hidden />
    </>
  )
}
