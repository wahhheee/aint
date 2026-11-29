import { useLayoutEffect, useRef, type RefObject } from 'react'
import type { EditorView } from '@codemirror/view'

/** 手机编辑区随横幅或软键盘改变高度时，将光标保持在可见范围内。 */
export function useEditorViewport(mobile: boolean, editor: RefObject<EditorView | null>) {
  const workspace = useRef<HTMLElement>(null)
  useLayoutEffect(() => {
    const host = workspace.current
    if (!mobile || !host) return

    function measure() {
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

    const observer = new ResizeObserver(measure)
    observer.observe(host)
    host.addEventListener('focusin', measure)

    return () => {
      observer.disconnect()
      host.removeEventListener('focusin', measure)
    }
  }, [mobile, editor])

  return workspace
}
