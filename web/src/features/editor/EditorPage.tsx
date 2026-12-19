import { useCallback, useEffect, useRef, useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'
import { ArrowLeft, CircleX, TriangleAlert, Library, FolderOpen, Play, BookOpen, Save as SaveIcon } from 'lucide-react'
import { EditorView } from '@codemirror/view'
import { toast } from 'sonner'

import { qk } from '@/api/queries'
import { errorMessage, isApiError } from '@/api/errors'
import type { Issue, Report, Save } from '@/api/types'
import { Button } from '@/components/ui/button'
import { confirmAction } from '@/components/common/confirm'
import { NewGameDialog } from '@/features/save/NewGameDialog'
import { useMediaQuery } from '@/lib/useMediaQuery'
import { platform } from '@/platform/bridge'
import { useWindowSidebar } from '@/platform/navigation'

import { useFolderExpansion } from './useFolderExpansion'
import { useEditorViewport } from './useEditorViewport'
import { MoveEntryDialog } from './MoveEntryDialog'
import { parentFolder } from './treePaths'
import { NameDialog } from './NameDialog'
import { useDraftSession } from './useDraftSession'
import { CodePane } from './CodePane'
import { guideFor, keyAt } from './guide'
import { GuidePanel } from './GuidePanel'
import { FileTree, type FileAction } from './FileTree'
import { SaveDialog, type SaveReason, type SaveChoice } from './SaveDialog'
import { EditorTabs } from './EditorTabs'
import { BuiltinCopyDialog } from './BuiltinCopyDialog'
import { TrialRecords } from './TrialRecords'
import { isDirty } from './session'
import type { Trial } from './api'
import './editor.css'

export function EditorPage() {
  const { workId = '' } = useParams()

  return <Workspace key={workId} id={workId} />
}

function Workspace({ id }: { id: string }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const mobile = useMediaQuery('(max-width: 767px)')
  const { session, snapshot, blocker } = useDraftSession(id)

  const editorView = useRef<EditorView | null>(null)
  const workspace = useEditorViewport(mobile, editorView)
  const folders = useFolderExpansion(id)
  const jumpLine = useRef(0)
  const [position, setPosition] = useState([1, 1])

  const uploadInput = useRef<HTMLInputElement>(null)
  const uploadDirectory = useRef('')
  const [moving, setMoving] = useState<string | null>(null)
  const [renaming, setRenaming] = useState<string | null>(null)
  const [treeOpen, setTreeOpen] = useState(false)
  const [treeCollapsed, setTreeCollapsed] = useState(() => localStorage.getItem('aint.files') === 'compact')
  const showTree = mobile ? treeOpen : !treeCollapsed
  useWindowSidebar(t(showTree ? 'editor.hideTree' : 'editor.showTree'), () => {
    if (mobile) return setTreeOpen(!treeOpen)
    localStorage.setItem('aint.files', treeCollapsed ? 'expanded' : 'compact')
    setTreeCollapsed(!treeCollapsed)
  })

  const [guide, setGuide] = useState<{ chapter: string; field: string } | null>(null)
  const [problemsOpen, setProblemsOpen] = useState(() => new URLSearchParams(location.search).has('problems'))
  const [references, setReferences] = useState<Issue[] | null>(null)

  const [records, setRecords] = useState<Save[] | null>(null)
  const [opening, setOpening] = useState<Trial | null>(null)
  const [busy, setBusy] = useState(false)

  const [decision, setDecision] = useState<{
    reason: SaveReason
    paths: string[]
    resolve: (choice: SaveChoice) => void
  } | null>(null)
  const conflicting = snapshot.tabs.find((f) => f.path === snapshot.conflictPath)
  const dirty = !!snapshot.file && isDirty(snapshot.file)

  function ask(reason: SaveReason, paths: string[]) {
    return new Promise<SaveChoice>((resolve) => setDecision({ reason, paths, resolve }))
  }

  async function closeTab(path: string) {
    if (session.edits(path).length) {
      const choice = await ask('close', [path])
      if (choice === 'cancel') return
      if (choice === 'save' && (!(await session.save(path)) || session.edits(path).length)) return
    }
    session.close(path)
  }

  const issues = snapshot.inspection?.report.issues.filter((i) => i.level !== 'info') ?? []
  const errors = issues.filter((i) => i.level === 'error').length

  const onView = useCallback((view: EditorView | null) => {
    editorView.current = view
    if (view && jumpLine.current) {
      const line = view.state.doc.line(Math.min(view.state.doc.lines, jumpLine.current))
      view.dispatch({
        selection: { anchor: line.from },
        effects: EditorView.scrollIntoView(line.from, { y: 'center' }),
      })
      jumpLine.current = 0
      view.focus()
    }
  }, [])

  const onPosition = useCallback(
    (line: number, col: number) => setPosition((old) => (old[0] === line && old[1] === col ? old : [line, col])),
    [],
  )

  const closeGuide = useCallback(() => {
    setGuide(null)
    requestAnimationFrame(() => editorView.current?.focus())
  }, [])

  const toggleGuide = () => {
    if (guide) {
      closeGuide()

      return
    }
    const view = editorView.current
    setGuide({
      chapter: guideFor(snapshot.file?.path ?? '', snapshot.inspection)[1],
      field: view ? keyAt(view.state.doc.toString(), view.state.selection.main.head) : '',
    })
  }
  useEffect(() => {
    const esc = (e: KeyboardEvent) => {
      // 输入法、补全列表或文件拖动已消费的 Escape 不应同时关掉侧栏。
      if (e.key !== 'Escape' || e.defaultPrevented || e.isComposing || e.repeat) return
      if (treeOpen) setTreeOpen(false)
      else if (guide) closeGuide()
      else return
      e.preventDefault()
    }
    window.addEventListener('keydown', esc)

    return () => window.removeEventListener('keydown', esc)
  }, [treeOpen, guide, closeGuide])

  async function run(fn: () => Promise<void>) {
    if (busy) return
    setBusy(true)
    try {
      await fn()
    } catch (e) {
      if (isApiError(e, 'work_invalid') && e.details && typeof e.details === 'object' && 'issues' in e.details) {
        session.setIssues((e.details as Report).issues)
        setProblemsOpen(true)
      } else toast.error(errorMessage(e))
    } finally {
      setBusy(false)
    }
  }

  async function choose(path: string, line = 0) {
    jumpLine.current = line
    if (await session.open(path)) {
      if (line && snapshot.file?.path === path) onView(editorView.current)
      setTreeOpen(false)
      setGuide(null)
      if (mobile) setProblemsOpen(false)
    }
  }

  async function relocate(from: string, to: string) {
    await session.move(from, to)
    folders.relocate(from, to)
    folders.expand(parentFolder(to))
    setReferences(null)
    try {
      await session.tree()
      await session.inspect()
      const found = await session.api.references(from)
      if (found.length) {
        setReferences(found)
        setProblemsOpen(true)
      }
    } catch (e) {
      toast.error(errorMessage(e))
    }
  }

  function request(kind: FileAction, path: string) {
    if (kind === 'upload') {
      uploadDirectory.current = path
      uploadInput.current?.click()

      return
    }
    if (kind === 'delete') {
      void run(async () => {
        if (!(await confirmAction(t('editor.deleteConfirm', { path })))) return
        await session.api.change(kind, path)
        folders.relocate(path)
        session.close(path)
        await session.tree()
        await session.inspect()
      })

      return
    }
    if (kind === 'move') setMoving(path)
    else setRenaming(path)
  }

  async function prepare(reason: 'trial' | 'version') {
    const files = session.edits()
    const info = await session.inspect(files)
    if (!info) return
    if (info.report.issues.some((i) => i.level === 'error')) {
      setProblemsOpen(true)

      return
    }
    if (files.length) {
      const choice = await ask(
        reason,
        files.map((f) => f.path),
      )
      if (choice !== 'save') return
    }
    const latest = session.edits()
    if (
      latest.length !== files.length ||
      latest.some(
        (edit, i) => edit.text !== files[i].text || edit.path !== files[i].path || edit.base !== files[i].base,
      )
    ) {
      toast(t('editor.changedAgain'))

      return
    }

    return { files, hash: info.hash }
  }

  async function trial(record?: Save) {
    await run(async () => {
      setRecords(null)
      const changes = await prepare('trial')
      if (!changes) return
      const current = await session.api.trial(changes)
      session.acknowledge(changes.files, current.saved)
      if (session.edits().length) {
        toast(t('editor.changedAgain'))

        return
      }
      if (record) {
        if (record.trial_hash !== current.hash) toast(t('editor.changed'))
        await navigate('/play/' + record.id)

        return
      }
      const list = await session.api.records()
      if (list[0]?.trial_hash === current.hash) await navigate('/play/' + list[0].id)
      else setOpening(current)
    })
  }

  async function version() {
    await run(async () => {
      const changes = await prepare('version')
      if (!changes) return
      const { result, saved } = await session.api.version(changes)
      session.acknowledge(changes.files, saved)
      toast.success(t(result.created ? 'editor.created' : 'editor.same'))
      void queryClient.invalidateQueries({ queryKey: qk.works })
    })
  }

  function issueRow(i: Issue, index: number) {
    return (
      <button
        key={index}
        onClick={() => {
          if (i.path) {
            folders.expand(parentFolder(i.path))
            void choose(i.path, i.line)
          }
        }}
        className="block w-full border-b border-rule px-4 py-2 text-left"
      >
        <strong className="mr-2 text-xs text-ink-muted">
          {i.path}
          {i.line && ' · ' + i.line}
        </strong>
        {i.message}
        {i.hint && <small className="block text-ink-muted">{i.hint}</small>}
      </button>
    )
  }

  if (snapshot.draft?.copy_required)
    return (
      <BuiltinCopyDialog
        draft={snapshot.draft}
        cancel={() => void navigate('/works/' + encodeURIComponent(id), { replace: true })}
        copy={async (newId) => {
          const copy = await session.api.copy(newId)
          void queryClient.invalidateQueries({ queryKey: qk.works })
          await navigate('/edit/' + encodeURIComponent(copy.id), { replace: true })
        }}
      />
    )
  const desktop = platform === 'windows'
  const iconOnly = desktop && mobile
  const fileActions = (
    <>
      <Button
        variant="ghost"
        size={iconOnly ? 'icon-sm' : 'sm'}
        disabled={!dirty || snapshot.saving || busy}
        aria-label={t('editor.saveFile')}
        title={iconOnly ? t('editor.saveFile') : undefined}
        onClick={() => void session.save(snapshot.file?.path)}
      >
        <SaveIcon />
        {!iconOnly && t('editor.saveFile')}
      </Button>
      <Button
        variant="ghost"
        size={iconOnly ? 'icon-sm' : 'sm'}
        aria-label={t('editor.help')}
        title={iconOnly ? t('editor.help') : undefined}
        aria-pressed={guide !== null}
        className="aria-pressed:bg-selected aria-pressed:text-ink"
        onMouseDown={(e) => e.preventDefault()}
        onClick={toggleGuide}
      >
        <BookOpen />
        {!iconOnly && t('editor.help')}
      </Button>
    </>
  )

  return (
    <main className="editor-workspace" ref={workspace}>
      <header className="editor-top">
        {!desktop && (
          <>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('editor.backToStudio')}
              onClick={() =>
                void run(async () => {
                  await navigate('/studio')
                })
              }
            >
              <ArrowLeft />
            </Button>
            <b className="hidden font-serif text-xl sm:inline">AINT</b>
          </>
        )}
        <h1
          title={snapshot.draft?.directory}
          className={desktop ? 'sr-only' : 'editor-title min-w-0 flex-1 truncate font-serif'}
        >
          {snapshot.draft?.title}
        </h1>
        {desktop && fileActions}
        <div className="editor-actions">
          <Button disabled={busy || !snapshot.draft} size="sm" onClick={() => void trial()}>
            <Play />
            {t('editor.trial')}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            disabled={busy}
            onClick={() => void run(async () => setRecords(await session.api.records()))}
          >
            {t('editor.records')}
          </Button>
          <Button variant="outline" size="sm" disabled={busy || !snapshot.draft} onClick={() => void version()}>
            <Library />
            {t('editor.version')}
          </Button>
        </div>
      </header>
      <div className="editor-middle">
        {treeOpen && mobile && (
          <button className="tree-scrim" aria-label={t('editor.close')} onClick={() => setTreeOpen(false)} />
        )}
        <nav className={'editor-tree ' + (treeOpen ? 'tree-open' : '')} hidden={!showTree}>
          {snapshot.draft && (
            <FileTree
              folders={folders}
              disabled={busy || snapshot.saving || snapshot.moving}
              onMove={(from, to) => void run(() => relocate(from, to))}
              onCreate={async (kind, path) => {
                await session.api.change(kind, path)
                await session.tree()
                if (kind === 'create') await choose(path)
                await session.inspect()
              }}
              entries={snapshot.draft.files}
              current={snapshot.file?.path}
              onAction={request}
              onOpen={(p) => void choose(p)}
            />
          )}
        </nav>
        <section className="flex min-w-0 flex-1 flex-col">
          <div className="editor-tools">
            {!desktop && (
              <Button className="md:hidden" size="sm" variant="ghost" onClick={() => setTreeOpen(true)}>
                <FolderOpen />
                {t('editor.menu')}
              </Button>
            )}
            <EditorTabs
              tabs={snapshot.tabs}
              active={snapshot.file?.path}
              onSelect={(p) => void choose(p)}
              onClose={(p) => void run(() => closeTab(p))}
            />
            {!desktop && fileActions}
          </div>
          {snapshot.error && (
            <p role="alert" className="px-4 py-1 text-danger">
              {snapshot.error}
            </p>
          )}
          <div className="relative min-h-0 flex-1 overflow-hidden">
            {snapshot.file && snapshot.draft ? (
              snapshot.file.text !== undefined ? (
                <CodePane
                  key={snapshot.file.revision}
                  session={session}
                  file={snapshot.file}
                  entries={snapshot.draft.files}
                  inspection={snapshot.inspection}
                  onView={onView}
                  onPosition={onPosition}
                />
              ) : snapshot.file.mime.startsWith('image/') ? (
                <img
                  className="size-full object-contain p-6"
                  src={session.api.image(snapshot.file.path) + '&v=' + encodeURIComponent(snapshot.file.hash)}
                  alt={snapshot.file.path}
                />
              ) : (
                <p className="p-6 text-ink-muted">{t('editor.binary')}</p>
              )
            ) : (
              <p className="p-6 text-ink-muted">{t(snapshot.draft ? 'editor.select' : 'editor.loading')}</p>
            )}
          </div>
        </section>
        {guide && <GuidePanel {...guide} onClose={closeGuide} />}
      </div>
      {snapshot.saveError && (
        <div role="alert" className="px-4 text-sm text-danger">
          {snapshot.saveError}{' '}
          {conflicting && (
            <>
              <Button
                size="sm"
                variant="ghost"
                onClick={() => void navigator.clipboard.writeText(conflicting.text ?? '')}
              >
                {t('editor.copy')}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                onClick={async () => {
                  if (await confirmAction(t('editor.conflict', { path: conflicting.path })))
                    await session.open(conflicting.path, true)
                }}
              >
                {t('editor.disk')}
              </Button>
            </>
          )}
        </div>
      )}
      {problemsOpen && (
        <section className="editor-issues">
          <header>
            <h2>{t('editor.problems')}</h2>
            <Button size="sm" variant="ghost" onClick={() => setProblemsOpen(false)}>
              {t('editor.close')}
            </Button>
          </header>
          {references && (
            <div>
              <header>
                {t('editor.references')}
                <Button size="sm" variant="ghost" onClick={() => setReferences(null)}>
                  {t('editor.close')}
                </Button>
              </header>
              {references.length ? references.map(issueRow) : <p className="p-3">{t('editor.noRefs')}</p>}
            </div>
          )}
          {issues.length ? (
            issues.map(issueRow)
          ) : (
            <p className="p-4">{t(snapshot.inspection ? 'editor.noProblems' : 'editor.pending')}</p>
          )}
        </section>
      )}
      <footer className="editor-status">
        <span role="status">
          {t(
            snapshot.saveError
              ? 'editor.failed'
              : snapshot.saving
                ? 'editor.saving'
                : dirty
                  ? 'editor.dirty'
                  : snapshot.file
                    ? 'editor.saved'
                    : 'editor.loading',
          )}
        </span>
        <button
          aria-label={t('editor.problems')}
          aria-expanded={problemsOpen}
          className="flex items-center gap-1.5"
          onClick={() => setProblemsOpen(!problemsOpen)}
        >
          <CircleX />
          {errors}
          <TriangleAlert />
          {issues.length - errors}
        </button>
        {snapshot.draft?.development && <span className="hidden sm:inline">{t('editor.dev')}</span>}
        <span className="ml-auto">{t('editor.loc', { line: position[0], column: position[1] })}</span>
      </footer>
      {moving && snapshot.draft && (
        <MoveEntryDialog
          source={moving}
          entries={snapshot.draft.files}
          onMove={relocate}
          close={() => setMoving(null)}
        />
      )}
      {renaming && (
        <NameDialog
          label={t('editor.rename')}
          value={renaming}
          onClose={() => setRenaming(null)}
          onSubmit={(name) => relocate(renaming, name)}
        />
      )}
      <input
        ref={uploadInput}
        type="file"
        hidden
        multiple
        onChange={(e) => {
          const selected = [...(e.target.files ?? [])]
          e.target.value = ''
          void run(async () => {
            for (const f of selected)
              await session.api.upload([uploadDirectory.current, f.name].filter(Boolean).join('/'), f)
            await session.tree()
            await session.inspect()
          })
        }}
      />
      {records && (
        <TrialRecords
          records={records}
          openings={snapshot.inspection?.openings}
          close={() => setRecords(null)}
          play={(record) => void trial(record)}
        />
      )}
      {blocker.state === 'blocked' ? (
        <SaveDialog
          reason="exit"
          paths={session.edits().map((f) => f.path)}
          choose={async (choice) => {
            if (choice === 'cancel') {
              blocker.reset()

              return
            }
            if (choice === 'save' && (!(await session.save()) || session.edits().length)) {
              blocker.reset()

              return
            }
            if (choice === 'discard') await session.discardRecovery()
            blocker.proceed()
          }}
        />
      ) : (
        decision && (
          <SaveDialog
            reason={decision.reason}
            paths={decision.paths}
            choose={(choice) => {
              setDecision(null)
              decision.resolve(choice)
            }}
          />
        )
      )}
      {opening && <NewGameDialog work={opening} trialHash={opening.hash} open onOpenChange={() => setOpening(null)} />}
    </main>
  )
}
