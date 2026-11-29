import { useEffect, useState } from 'react'

function loadFolders(key: string): Set<string> {
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(key) ?? '[]')
    if (Array.isArray(saved)) return new Set(saved.filter((path): path is string => typeof path === 'string'))
  } catch {
    // 存储不可用时，文件树仍保留本次会话的展开状态。
  }

  return new Set()
}

export function useFolderExpansion(workId: string) {
  const key = 'aint.editor.folders.' + workId
  const [expanded, setExpanded] = useState(() => loadFolders(key))

  useEffect(() => {
    try {
      localStorage.setItem(key, JSON.stringify([...expanded]))
    } catch {
      // 浏览器可以禁用本地存储。
    }
  }, [key, expanded])

  function toggle(path: string) {
    setExpanded((current) => {
      const next = new Set(current)
      if (next.has(path)) next.delete(path)
      else next.add(path)

      return next
    })
  }

  function expand(path: string) {
    if (!path) return
    setExpanded((current) => {
      const next = new Set(current)
      let folder = ''
      for (const segment of path.split('/')) {
        folder = folder ? folder + '/' + segment : segment
        next.add(folder)
      }

      return next.size === current.size ? current : next
    })
  }

  function relocate(from: string, to?: string) {
    setExpanded((current) => {
      const next = new Set<string>()
      for (const path of current) {
        if (path !== from && !path.startsWith(from + '/')) next.add(path)
        else if (to) next.add(to + path.slice(from.length))
      }

      return next
    })
  }

  return { expanded, toggle, expand, relocate }
}
