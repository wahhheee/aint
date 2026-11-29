import type { DraftSession } from './session'

let visit: { workspace: DraftSession; reader: string } | undefined

export function retainTrialWorkspace(workspace: DraftSession, reader: string) {
  visit = { workspace, reader }
}

export function returningWorkspace(id: string) {
  return visit?.workspace.id === id ? visit.workspace : undefined
}

export function releaseTrialWorkspace(path: string) {
  if (visit && path !== visit.reader && path !== '/edit/' + encodeURIComponent(visit.workspace.id)) visit = undefined
}
