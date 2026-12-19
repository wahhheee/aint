import type { historyField } from '@codemirror/commands'
import type { StateField } from '@codemirror/state'
import i18n from '@/i18n'
import { toast } from 'sonner'
import { native } from '@/platform/bridge'
import { loadEdits, saveEdits } from './recovery'
import { containsPath } from './treePaths'
import { errorMessage, isApiError } from '@/api/errors'
import type { Issue } from '@/api/types'
import { draftAPI, type Contents, type Draft, type DraftEdit, type Inspection, type SavedHashes } from './api'

type UndoHistory = typeof historyField extends StateField<infer Value> ? Value : never

export interface Position {
  anchor: number
  head: number
  top: number
  left: number
}

export interface OpenFile extends Contents {
  path: string
  revision: number
  savedText?: string
  history?: UndoHistory
}

interface Snapshot {
  draft?: Draft
  tabs: OpenFile[]
  file?: OpenFile
  inspection?: Inspection
  error: string
  conflictPath?: string
  saveError: string
  moving: boolean
  saving: boolean
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function isOffset(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0
}

export function isDirty(file: OpenFile) {
  return file.text !== file.savedText
}

/** 原生应用额外保存未提交的编辑缓冲，以便在系统回收进程后恢复。不替代显式保存和冲突检测。 */
export class DraftSession {
  readonly api: ReturnType<typeof draftAPI>
  private data: Snapshot = { tabs: [], error: '', saveError: '', saving: false, moving: false }
  private listeners = new Set<() => void>()
  private revision = 0
  private generation = 0
  private navigation = 0
  private treeGeneration = 0
  private inspection = 0
  private timer?: ReturnType<typeof setTimeout>
  private recoveryTimer?: ReturnType<typeof setTimeout>
  private recover = native
  private recoveryPending = false
  private composing = false
  private pending?: Promise<boolean>
  private active = false
  private initialized = false

  constructor(readonly id: string) {
    this.api = draftAPI(id)
  }

  subscribe = (listener: () => void) => {
    this.listeners.add(listener)

    return () => {
      this.listeners.delete(listener)
    }
  }

  snapshot = () => this.data

  private update(change: Partial<Snapshot>) {
    this.data = { ...this.data, ...change }
    if (this.recover && this.initialized && change.tabs) {
      this.recoveryPending = true
      // 连续输入时也定期保存，不能一直等到停止输入。
      this.recoveryTimer ??= setTimeout(() => this.flushRecovery(), 350)
    }
    for (const listener of this.listeners) listener()
  }

  flushRecovery() {
    clearTimeout(this.recoveryTimer)
    this.recoveryTimer = undefined
    if (!this.recover || !this.recoveryPending) return
    this.recoveryPending = false
    void saveEdits(this.id, this.edits()).catch(() => {
      this.recoveryPending = true
      toast.warning(i18n.t('editor.noRecovery'), { id: 'recovery' })
    })
  }

  async discardRecovery() {
    if (!this.recover) return
    this.recover = false
    clearTimeout(this.recoveryTimer)
    try {
      await saveEdits(this.id, [])
    } catch {
      toast.warning(i18n.t('editor.cannotDiscard'))
    }
  }

  private get memoryKey() {
    return 'aint.editor.' + this.id
  }

  position(path: string): Position | undefined {
    try {
      const value: unknown = JSON.parse(localStorage.getItem(this.memoryKey + '.' + path) ?? 'null')
      if (!isRecord(value)) return undefined
      const { anchor, head, top, left } = value
      if (!isOffset(anchor) || !isOffset(head)) return undefined
      if (typeof top !== 'number' || !Number.isFinite(top) || typeof left !== 'number' || !Number.isFinite(left))
        return undefined
      return { anchor, head, top, left }
    } catch {
      return undefined
    }
  }

  remember(path: string, pos: Position) {
    try {
      localStorage.setItem(this.memoryKey + '.' + path, JSON.stringify(pos))
    } catch {
      /* 浏览器存储不可用时，正文仍可编辑。 */
    }
  }

  cacheHistory(path: string, revision: number, history: UndoHistory) {
    const tab = this.data.tabs.find((f) => f.path === path && f.revision === revision)
    if (tab) tab.history = history
  }

  private show(tabs: OpenFile[], selected?: string) {
    const file = tabs.find((f) => f.path === selected)
    this.update({ tabs, file })
    try {
      sessionStorage.setItem(this.memoryKey, JSON.stringify({ paths: tabs.map((f) => f.path), selected }))
      if (selected) localStorage.setItem(this.memoryKey, selected)
    } catch {
      /* 浏览器禁用存储时保留当前会话。 */
    }
  }

  private makeFile(path: string, content: Contents): OpenFile {
    return { ...content, path, savedText: content.text, revision: ++this.revision }
  }

  async start() {
    this.active = true
    if (this.initialized) {
      await this.external()

      return
    }
    const generation = ++this.generation
    try {
      const draft = await this.api.open()
      if (generation !== this.generation) return
      this.update({ draft, error: '' })
      if (draft.copy_required) return
      const files = new Set(draft.files.filter((e) => !e.directory).map((e) => e.path))
      let paths: string[] = []
      let selected = ''
      let restored = false
      try {
        selected = localStorage.getItem(this.memoryKey) ?? ''
        const tabs: unknown = JSON.parse(sessionStorage.getItem(this.memoryKey) ?? 'null')
        if (isRecord(tabs) && Array.isArray(tabs.paths)) {
          restored = tabs.paths.length === 0
          paths = tabs.paths.filter((p: unknown): p is string => typeof p === 'string' && files.has(p))
          selected = typeof tabs.selected === 'string' ? tabs.selected : ''
        }
      } catch {
        /* 重新打开当前可用文件。 */
      }
      if (!restored && !paths.length) {
        const p = files.has(selected)
          ? selected
          : files.has('prompts/narrator.md')
            ? 'prompts/narrator.md'
            : [...files][0]
        if (p) paths = [p]
      }
      let recovery: DraftEdit[] = []
      if (this.recover) {
        try {
          recovery = await loadEdits(this.id)
        } catch {
          this.recover = false
          toast.warning(i18n.t('editor.noRecovery'), { id: 'recovery' })
        }
      }
      if (generation !== this.generation) return
      const changes = new Map(recovery.map((e) => [e.path, e]))
      paths = [...new Set([...paths, ...changes.keys()])]
      const tabs = await Promise.all(
        paths.map(async (p) => {
          const edit = changes.get(p)
          const contents = files.has(p) ? await this.api.read(p) : { mime: 'text/plain', hash: '' }
          const tab = this.makeFile(p, contents)
          if (!edit || tab.text === edit.text) return tab
          // 保留编辑开始时的哈希。外部改名、删除或改写后，保存仍会走服务端的冲突检查。
          return { ...tab, hash: edit.base, text: edit.text }
        }),
      )
      if (generation !== this.generation) return
      this.initialized = true
      this.show(tabs, paths.includes(selected) ? selected : paths[0])
      if (tabs.some(isDirty)) toast.info(i18n.t('editor.recovered'))
      this.flushRecovery()
      await this.inspect()
    } catch (e) {
      if (generation === this.generation) this.update({ error: errorMessage(e) })
    }
  }

  dispose() {
    this.flushRecovery()
    this.active = false
    this.generation++
    this.navigation++
    this.inspection++
    clearTimeout(this.timer)
  }

  async tree() {
    const generation = this.treeGeneration
    const draft = await this.api.open()
    if (this.active && generation === this.treeGeneration) this.update({ draft })

    return draft
  }

  async open(path: string, reload = false) {
    const n = ++this.navigation
    let tab = this.data.tabs.find((f) => f.path === path)
    try {
      if (!tab || reload) {
        const contents = await this.api.read(path)
        if (!this.active || n !== this.navigation) return false
        tab = this.makeFile(path, contents)
      }
      const tabs = this.data.tabs.filter((f) => f.path !== path)
      const index = this.data.tabs.findIndex((f) => f.path === path)
      tabs.splice(index < 0 ? tabs.length : index, 0, tab)
      this.show(tabs, path)
      this.update({ error: '', saveError: '' })

      return true
    } catch (e) {
      this.update({ error: errorMessage(e) })

      return false
    }
  }

  close(path: string) {
    this.navigation++
    const tabs = this.data.tabs.filter((f) => f.path !== path)
    const index = this.data.tabs.findIndex((f) => f.path === path)
    const selected = this.data.file?.path === path ? tabs[Math.min(index, tabs.length - 1)]?.path : this.data.file?.path
    this.show(tabs, selected)
    this.flushRecovery()
    this.scheduleInspection()
  }

  async move(from: string, to: string) {
    if (this.data.moving) throw Error(i18n.t('editor.moving'))
    this.update({ moving: true })
    this.treeGeneration++
    this.navigation++
    this.inspection++
    clearTimeout(this.timer)
    try {
      if (this.pending && !(await this.pending)) throw Error(this.data.saveError)
      await this.api.change('rename', from, { to })
      const remap = (path: string) => (containsPath(from, path) ? to + path.slice(from.length) : path)
      const tabs = this.data.tabs.map((file) => {
        const path = remap(file.path)
        if (path === file.path) return file
        const position = this.position(file.path)
        if (position) this.remember(path, position)

        return { ...file, path }
      })
      this.show(tabs, this.data.file && remap(this.data.file.path))
      if (this.data.conflictPath) this.update({ conflictPath: remap(this.data.conflictPath) })
    } finally {
      this.treeGeneration++
      this.navigation++
      this.update({ moving: false })
      this.scheduleInspection()
    }
  }

  input(path: string, text: string) {
    const tabs = this.data.tabs.map((f) => (f.path === path ? { ...f, text } : f))
    this.update({ tabs, file: tabs.find((f) => f.path === this.data.file?.path), saveError: '' })
    this.scheduleInspection()
  }

  compose(active: boolean) {
    this.composing = active
    if (active) clearTimeout(this.timer)
    else this.scheduleInspection()
  }

  edits(path?: string): DraftEdit[] {
    return this.data.tabs
      .filter((f) => (!path || f.path === path) && isDirty(f))
      .map((f) => ({ path: f.path, base: f.hash, text: f.text! }))
  }

  private scheduleInspection() {
    clearTimeout(this.timer)
    this.inspection++
    if (this.active && !this.composing) this.timer = setTimeout(() => void this.inspect(), 650)
  }

  async inspect(files = this.edits()) {
    const n = ++this.inspection
    try {
      const inspection = await this.api.report(files)
      if (n === this.inspection) this.update({ inspection, error: '' })

      return inspection
    } catch (e) {
      if (n === this.inspection) this.update({ error: errorMessage(e) })

      return undefined
    }
  }

  setIssues(issues: Issue[]) {
    if (this.data.inspection) this.update({ inspection: { ...this.data.inspection, report: { issues } } })
  }

  acknowledge(edits: DraftEdit[], hashes: SavedHashes) {
    const byPath = new Map(edits.map((e) => [e.path, e]))
    const tabs = this.data.tabs.map((f) => {
      const e = byPath.get(f.path)

      return e && hashes[f.path] ? { ...f, hash: hashes[f.path], savedText: e.text } : f
    })
    this.update({ tabs, file: tabs.find((f) => f.path === this.data.file?.path), saveError: '' })
    this.flushRecovery()
    this.scheduleInspection()
  }

  async save(path?: string): Promise<boolean> {
    if (this.data.moving) return false
    if (this.pending) {
      if (!(await this.pending)) return false

      return this.save(path)
    }
    const edits = this.edits(path)
    if (!edits.length) return true
    this.update({ saving: true, saveError: '' })
    this.pending = this.api
      .save(edits)
      .then((saved) => {
        this.acknowledge(edits, saved)

        return true
      })
      .catch((e) => {
        const conflictPath = isApiError(e, 'conflict') && typeof e.details === 'string' ? e.details : undefined
        this.update({ saveError: errorMessage(e), conflictPath })

        return false
      })
      .finally(() => {
        this.pending = undefined
        this.update({ saving: false })
      })

    return this.pending
  }

  async external() {
    if (this.data.moving) return
    const generation = this.treeGeneration
    try {
      const draft = await this.tree()
      if (!this.active || draft.copy_required || generation !== this.treeGeneration) return
      const paths = new Set(draft.files.map((e) => e.path))
      for (const tab of [...this.data.tabs]) {
        if (isDirty(tab) || this.data.saving || this.composing) continue
        if (!paths.has(tab.path)) {
          this.close(tab.path)
          continue
        }
        const content = await this.api.read(tab.path)
        if (!this.active || generation !== this.treeGeneration) return
        if (content.hash === tab.hash || !this.data.tabs.includes(tab) || this.composing) continue
        const tabs = this.data.tabs.map((f) => (f === tab ? this.makeFile(f.path, content) : f))
        this.update({ tabs, file: tabs.find((f) => f.path === this.data.file?.path) })
      }
      this.scheduleInspection()
    } catch (e) {
      if (this.active && generation === this.treeGeneration) this.update({ error: errorMessage(e) })
    }
  }
}
