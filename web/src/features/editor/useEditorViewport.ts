import { useLayoutEffect, useRef, type RefObject } from 'react'
import type { EditorView } from '@codemirror/view'

/** 软键盘和候选词栏改变可见视口时，编辑区跟随其上下边界。 */
export function useEditorViewport(mobile: boolean, editor: RefObject<EditorView | null>) {
  const workspace = useRef<HTMLElement>(null)
  useLayoutEffect(() => {
    const host = workspace.current
    if (!mobile || !host) return
    const viewport = window.visualViewport
    let frame = 0

    function measure() {
      if (!host || (viewport && viewport.scale !== 1)) return
      host.style.setProperty('--editor-height', (viewport?.height ?? window.innerHeight) + 'px')
      host.style.setProperty('--editor-top', (viewport?.offsetTop ?? 0) + 'px')
      editor.current?.requestMeasure({
        key: host,
        read(view) {
          if (!view.hasFocus) return 0
          const caret = view.coordsAtPos(view.state.selection.main.head)
          if (!caret) return 0
          const bounds = view.scrollDOM.getBoundingClientRect()
          const margin = Math.min(view.defaultLineHeight, bounds.height / 4)
          if (caret.bottom > bounds.bottom - margin) return caret.bottom - bounds.bottom + margin
          if (caret.top < bounds.top + margin) return caret.top - bounds.top - margin

          return 0
        },
        write(distance, view) {
          if (distance) view.scrollDOM.scrollTop += distance
        },
      })
    }

    function schedule() {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(measure)
    }

    measure()
    viewport?.addEventListener('resize', schedule)
    viewport?.addEventListener('scroll', schedule)
    window.addEventListener('resize', schedule)
    host.addEventListener('focusin', schedule)

    return () => {
      cancelAnimationFrame(frame)
      viewport?.removeEventListener('resize', schedule)
      viewport?.removeEventListener('scroll', schedule)
      window.removeEventListener('resize', schedule)
      host.removeEventListener('focusin', schedule)
      host.style.removeProperty('--editor-height')
      host.style.removeProperty('--editor-top')
    }
  }, [mobile, editor])

  return workspace
}
