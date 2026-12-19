import { useEffect, useMemo, useSyncExternalStore } from 'react'
import { useBlocker } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'

import { qk } from '@/api/queries'
import { currentRoute, platform, tellHost } from '@/platform/bridge'
import { useWindowTitle } from '@/platform/navigation'
import { DraftSession } from './session'
import { returningWorkspace, retainTrialWorkspace } from './trialWorkspace'

export function useDraftSession(id: string) {
  const qc = useQueryClient()
  const session = useMemo(() => returningWorkspace(id) ?? new DraftSession(id), [id])
  const snapshot = useSyncExternalStore(session.subscribe, session.snapshot)
  const dirty = snapshot.tabs.some((file) => file.text !== file.savedText)
  const title = snapshot.draft?.title
  useWindowTitle(dirty && title ? '* ' + title : title)
  useEffect(() => {
    if (platform !== 'windows') return
    tellHost('dirty', dirty ? '1' : '0')
    return () => tellHost('dirty', '0')
  }, [dirty])

  useEffect(() => {
    void session.start()
    const external = (e: Event) => {
      if ((e as CustomEvent<string>).detail === id) void session.external()
    }
    const leave = (e: BeforeUnloadEvent) => {
      if (session.edits().length) {
        e.preventDefault()
        e.returnValue = ''
      }
    }
    window.addEventListener('aint:draft-change', external)
    const flush = () => {
      if (document.hidden) session.flushRecovery()
    }
    document.addEventListener('visibilitychange', flush)
    window.addEventListener('beforeunload', leave)

    return () => {
      window.removeEventListener('aint:draft-change', external)
      document.removeEventListener('visibilitychange', flush)
      window.removeEventListener('beforeunload', leave)
      const path = currentRoute()
      if (path.startsWith('/play/') && !session.edits().length) retainTrialWorkspace(session, path)
      session.dispose()
      void qc.invalidateQueries({ queryKey: qk.works })
    }
  }, [session, id, qc])
  const blocker = useBlocker(() => session.edits().length > 0)

  return { session, snapshot, blocker }
}
