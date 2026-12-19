import { useEffect, useRef, useState, type MouseEvent, type PointerEvent as ReactPointerEvent } from 'react'
import { containsPath, movedPath, parentFolder } from './treePaths'

function targetAt(tree: HTMLElement, x: number, y: number) {
  const element = document.elementFromPoint(x, y)
  if (!tree.contains(element)) return null
  const row = element?.closest<HTMLElement>('[data-entry-path]')
  const path = row?.dataset.entryPath ?? ''
  if (row?.dataset.directory === 'true') {
    return { folder: path, collapsed: !!row.querySelector('[aria-expanded="false"]') }
  }
  return { folder: parentFolder(path), collapsed: false }
}

/** 文件只在树内移动。直接捕获指针，避免系统文件拖放跨过 WebView 时中断或把路径送出窗口。 */
export function useTreeDrag(
  paths: ReadonlySet<string>,
  expand: (path: string) => void,
  move: (from: string, to: string) => void,
) {
  const tree = useRef<HTMLDivElement>(null)
  const preview = useRef<HTMLDivElement>(null)
  const cancel = useRef<(() => void) | null>(null)
  const dragged = useRef(false)
  const [target, setTarget] = useState<string | null>(null)

  useEffect(() => () => cancel.current?.(), [paths])

  function start(e: ReactPointerEvent<HTMLButtonElement>, path: string) {
    // 触屏保留上下滚动，移动文件可以用每行的菜单。
    if (e.button !== 0 || !e.isPrimary || e.pointerType === 'touch') return
    if (!tree.current || !preview.current) return
    const container = tree.current
    const badge = preview.current
    cancel.current?.()
    const { currentTarget: button, pointerId, clientX: startX, clientY: startY } = e
    button.setPointerCapture(pointerId)
    const controller = new AbortController()
    const options = { signal: controller.signal }
    let hover: string | undefined
    let timer: ReturnType<typeof setTimeout> | undefined
    let scroll: number | undefined
    let x = startX
    let y = startY

    function update() {
      const hit = targetAt(container, x, y)
      const folder = hit && !containsPath(path, hit.folder) ? hit.folder : null
      const next = folder !== null && !paths.has(movedPath(path, folder)) ? folder : null
      setTarget(next)
      badge.dataset.allowed = String(next !== null)
      const waiting = hit?.collapsed && folder !== null ? folder : undefined
      if (hover !== waiting) {
        clearTimeout(timer)
        hover = waiting
        if (waiting) timer = setTimeout(() => expand(waiting), 800)
      }
      return next
    }

    function scrollEdge() {
      scroll = undefined
      const bounds = container.getBoundingClientRect()
      if (x < bounds.left || x > bounds.right || y < bounds.top || y > bounds.bottom) return
      const step = y < bounds.top + 24 ? -7 : y > bounds.bottom - 24 ? 7 : 0
      if (!step) return
      const before = container.scrollTop
      container.scrollTop += step
      if (container.scrollTop !== before) {
        update()
        scroll = requestAnimationFrame(scrollEdge)
      }
    }

    function finish() {
      cancel.current = null
      controller.abort()
      clearTimeout(timer)
      if (scroll !== undefined) cancelAnimationFrame(scroll)
      if (button.hasPointerCapture(pointerId)) button.releasePointerCapture(pointerId)
      badge.hidden = true
      setTarget(null)
    }

    function track(event: PointerEvent) {
      if (event.pointerId !== pointerId) return
      x = event.clientX
      y = event.clientY
      if (!dragged.current) {
        if (Math.hypot(x - startX, y - startY) < 5) return
        dragged.current = true
        badge.textContent = path.slice(path.lastIndexOf('/') + 1)
        badge.hidden = false
      }
      badge.style.transform = `translate(${x + 12}px, ${y + 14}px)`
      update()
      if (scroll === undefined) scroll = requestAnimationFrame(scrollEdge)
    }

    cancel.current = finish
    button.addEventListener('pointermove', track, options)
    button.addEventListener(
      'pointerup',
      (event: PointerEvent) => {
        if (event.pointerId !== pointerId) return
        x = event.clientX
        y = event.clientY
        const folder = dragged.current ? update() : null
        finish()
        if (folder !== null) move(path, movedPath(path, folder))
      },
      options,
    )
    button.addEventListener('lostpointercapture', finish, options)
    window.addEventListener('blur', finish, options)
    window.addEventListener(
      'keydown',
      (event) => {
        if (event.key === 'Escape' && !event.isComposing) {
          event.preventDefault()
          finish()
        }
      },
      { ...options, capture: true },
    )
  }

  function suppressClick(e: MouseEvent) {
    if (!dragged.current || !e.detail) return
    e.preventDefault()
    e.stopPropagation()
  }

  function resetClick() {
    dragged.current = false
  }

  return { target, start, tree, preview, suppressClick, resetClick }
}
