import { useEffect, useMemo, useSyncExternalStore } from 'react'
import { useBlocker } from 'react-router'
import { useQueryClient } from '@tanstack/react-query'

import { qk } from '@/api/queries'
import { DraftSession } from './session'
import { returningWorkspace, retainTrialWorkspace } from './trialWorkspace'

export function useDraftSession(id: string) {
  const qc = useQueryClient()
  const session = useMemo(() => returningWorkspace(id) ?? new DraftSession(id), [id])
  const snapshot = useSyncExternalStore(session.subscribe, session.snapshot)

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
    window.addEventListener('beforeunload', leave)

    return () => {
      window.removeEventListener('aint:draft-change', external)
      window.removeEventListener('beforeunload', leave)
      if (location.pathname.startsWith('/play/') && !session.edits().length)
        retainTrialWorkspace(session, location.pathname)
      session.dispose()
      void qc.invalidateQueries({ queryKey: qk.works })
    }
  }, [session, id, qc])
  const blocker = useBlocker(() => session.edits().length > 0)

  return { session, snapshot, blocker }
}
