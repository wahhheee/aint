import { useEffect, useLayoutEffect, useRef } from 'react'
import { Decoration, EditorView, keymap } from '@codemirror/view'
import { Compartment, EditorState, Prec, Text } from '@codemirror/state'
import { basicSetup } from 'codemirror'
import { yaml } from '@codemirror/lang-yaml'
import { markdown } from '@codemirror/lang-markdown'
import { css } from '@codemirror/lang-css'
import { html } from '@codemirror/lang-html'
import { liquid } from '@codemirror/lang-liquid'
import { indentWithTab, historyField } from '@codemirror/commands'
import { autocompletion, acceptCompletion, completionStatus } from '@codemirror/autocomplete'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { setDiagnostics, lintGutter } from '@codemirror/lint'
import { tags } from '@lezer/highlight'
import { completions } from './guide'
import type { DraftSession, OpenFile } from './session'
import type { Entry, Inspection } from './api'

// 选区标记位于语法标记内层，以便混合当前语法字色与主题墨色。
const selectedText = Decoration.mark({ class: 'cm-selectedText' })
const selectionTextColor = Prec.highest(
  EditorView.decorations.compute(['selection'], (state) =>
    Decoration.set(
      state.selection.ranges.filter((range) => !range.empty).map((range) => selectedText.range(range.from, range.to)),
    ),
  ),
)

function languageFor(path: string) {
  return path.endsWith('.md')
    ? markdown()
    : /\.ya?ml$/.test(path)
      ? yaml()
      : path.endsWith('.css')
        ? css()
        : path.endsWith('.liquid')
          ? liquid()
          : path.endsWith('.html')
            ? html()
            : []
}

export function CodePane({
  file,
  session,
  entries,
  inspection,
  onView,
  onPosition,
}: {
  file: OpenFile
  session: DraftSession
  entries: Entry[]
  inspection?: Inspection
  onView: (v: EditorView | null) => void
  onPosition: (line: number, col: number) => void
}) {
  const host = useRef<HTMLDivElement>(null)
  const view = useRef<EditorView | null>(null)
  const config = useRef(new Compartment())
  const initial = useRef(file)
  const path = file.path
  const currentPath = useRef(path)
  const language = useRef(new Compartment())

  useLayoutEffect(() => {
    currentPath.current = path
  }, [path])
  useEffect(() => {
    const opened = initial.current
    const text = opened.text ?? ''
    const pos = session.position(opened.path)
    const remember = (v: EditorView) => {
      const s = v.state.selection.main
      session.remember(currentPath.current, {
        anchor: s.anchor,
        head: s.head,
        top: v.scrollDOM.scrollTop,
        left: v.scrollDOM.scrollLeft,
      })
      const line = v.state.doc.lineAt(s.head)
      onPosition(line.number, s.head - line.from + 1)
    }
    const separator = text.match(/\r\n|\r|\n/)?.[0] ?? '\n'
    const extensions = [
      EditorState.lineSeparator.of(separator),
      basicSetup,
      selectionTextColor,
      language.current.of([]),
      config.current.of([]),
      lintGutter(),
      EditorView.lineWrapping,
      EditorView.scrollMargins.of((view) =>
        window.matchMedia('(max-width: 767px)').matches ? { bottom: view.defaultLineHeight } : null,
      ),
      syntaxHighlighting(
        HighlightStyle.define([
          { tag: [tags.propertyName, tags.attributeName, tags.keyword], color: 'var(--info)' },
          { tag: [tags.string, tags.link, tags.url], color: 'var(--jade)' },
          { tag: tags.comment, color: 'var(--ink-muted)' },
          { tag: tags.heading, color: 'var(--gold-text)', fontWeight: '600' },
        ]),
      ),
      Prec.highest(
        keymap.of([
          {
            key: 'Tab',
            run: (v: EditorView) => completionStatus(v.state) === 'active' && acceptCompletion(v),
          },
          indentWithTab,
          {
            key: 'Mod-s',
            run: () => {
              void session.save(currentPath.current)

              return true
            },
          },
        ]),
      ),
      EditorView.domEventHandlers({
        compositionstart: () => session.compose(true),
        compositionend: () => {
          queueMicrotask(() => session.compose(false))
        },
        scroll: (_e, v) => remember(v),
      }),
      EditorView.updateListener.of((u) => {
        if (u.docChanged) session.input(currentPath.current, u.state.sliceDoc())
        if (u.selectionSet || u.docChanged) remember(u.view)
      }),
    ]
    const doc = Text.of(text.split(separator))
    const selection = pos
      ? { anchor: Math.min(pos.anchor, doc.length), head: Math.min(pos.head, doc.length) }
      : undefined
    const history = opened.history
    if (history) extensions.push(historyField.init(() => history))
    const state = EditorState.create({ doc, selection, extensions })
    const v = new EditorView({ parent: host.current!, state })
    view.current = v
    if (pos) {
      v.scrollDOM.scrollTop = pos.top
      v.scrollDOM.scrollLeft = pos.left
    }
    onView(v)
    remember(v)

    return () => {
      remember(v)
      session.cacheHistory(currentPath.current, opened.revision, v.state.field(historyField))
      session.compose(false)
      onView(null)
      view.current = null
      v.destroy()
    }
  }, [session, onView, onPosition])

  useEffect(() => {
    view.current?.dispatch({ effects: language.current.reconfigure(languageFor(path)) })
  }, [path])
  useEffect(() => {
    const v = view.current
    if (!v) return
    v.dispatch({
      effects: config.current.reconfigure(
        autocompletion({ interactionDelay: 0, override: [completions(path, entries, inspection)] }),
      ),
    })
    v.dispatch(
      setDiagnostics(
        v.state,
        (inspection?.report.issues ?? [])
          .filter((i) => i.path === path && i.line && i.line <= v.state.doc.lines)
          .map((i) => {
            const line = v.state.doc.line(i.line!)

            return {
              from: line.from,
              to: line.from,
              severity: i.level,
              message: [i.message, i.hint].filter(Boolean).join(' · '),
            }
          }),
      ),
    )
  }, [path, entries, inspection])

  return <div ref={host} className="aint-code h-full min-h-0" />
}
