import { useEffect, useEffectEvent, useRef, useState, type DragEvent } from 'react'
import type { Entry } from './api'
import { containsPath, movedPath, parentFolder } from './treePaths'

function targetAt(element: EventTarget | null) {
  const row = element instanceof Element ? element.closest<HTMLElement>('[data-entry-path]') : null
  const path = row?.dataset.entryPath ?? ''
  if (row?.dataset.directory === 'true') {
    return { folder: path, collapsed: row.querySelector('[aria-expanded]')?.getAttribute('aria-expanded') === 'false' }
  }

  return { folder: parentFolder(path), collapsed: false }
}

export function useTreeDrag(
  paths: ReadonlySet<string>,
  expand: (path: string) => void,
  move: (from: string, to: string) => void,
) {
  const source = useRef<string | null>(null)
  const hover = useRef<{ x: number; y: number; folder: string; timer: ReturnType<typeof setTimeout> } | null>(null)
  const [target, setTarget] = useState<string | null>(null)

  function clearHover() {
    if (hover.current) clearTimeout(hover.current.timer)
    hover.current = null
  }

  function leave() {
    clearHover()
    setTarget(null)
  }

  function finish() {
    source.current = null
    leave()
  }

  const endDrag = useEffectEvent(finish)
  useEffect(() => {
    window.addEventListener('dragend', endDrag)
    window.addEventListener('blur', endDrag)

    return () => {
      clearHover()
      window.removeEventListener('dragend', endDrag)
      window.removeEventListener('blur', endDrag)
    }
  }, [])

  function start(e: DragEvent, entry: Entry) {
    source.current = entry.path
    e.dataTransfer.effectAllowed = 'move'
    e.dataTransfer.setData('application/x-aint-tree-entry', entry.path)
  }

  function canDrop(from: string, folder: string) {
    return !containsPath(from, folder) && !paths.has(movedPath(from, folder))
  }

  function over(e: DragEvent) {
    const from = source.current
    if (from === null) return
    e.preventDefault()
    const { folder, collapsed } = targetAt(e.target)
    const allowed = canDrop(from, folder)
    e.dataTransfer.dropEffect = allowed ? 'move' : 'none'
    setTarget(allowed ? folder : null)
    if (!collapsed || containsPath(from, folder)) {
      clearHover()

      return
    }
    const { clientX: x, clientY: y } = e
    const previous = hover.current
    if (previous?.folder === folder && previous.x === x && previous.y === y) return
    clearHover()
    const timer = setTimeout(() => {
      const element = document.elementFromPoint(x, y)
      if (source.current === from && element?.closest('[data-entry-path]')?.getAttribute('data-entry-path') === folder)
        expand(folder)
    }, 1000)
    hover.current = { folder, x, y, timer }
  }

  function drop(e: DragEvent) {
    const from = source.current
    if (from === null) return
    e.preventDefault()
    const { folder } = targetAt(e.target)
    finish()
    if (canDrop(from, folder)) move(from, movedPath(from, folder))
  }

  function dragLeave(e: DragEvent) {
    if (!(e.relatedTarget instanceof Node && e.currentTarget.contains(e.relatedTarget))) leave()
  }

  return { target, start, container: { onDragOver: over, onDrop: drop, onDragLeave: dragLeave, onScroll: clearHover } }
}
