import { API_BASE, http } from '@/api/client'
import type { ImportResult, Issue, Report, Save, WorkDetail } from '@/api/types'

export interface Entry {
  path: string
  directory?: boolean
}

export interface Draft {
  id: string
  title: string
  directory: string
  copy_required?: boolean
  development: boolean
  files: Entry[]
}

export interface Inspection {
  report: Report
  hash: string
  narrator: string
  openings: { id: string; title: string; file?: string }[]
  docs: { id: string; title: string }[]
}

export interface Contents {
  hash: string
  mime: string
  text?: string
}

export interface DraftEdit {
  path: string
  base: string
  text: string
}

export interface DraftChanges {
  files: DraftEdit[]
  hash?: string
}

export type SavedHashes = Record<string, string>

export type Trial = Pick<WorkDetail, 'id' | 'title' | 'narrator' | 'openings' | 'new_game' | 'requires'> & {
  hash: string
  saved: SavedHashes
}

export const draftAPI = (id: string) => {
  const base = '/drafts/' + encodeURIComponent(id)
  const file = (p: string) => base + '/file?path=' + encodeURIComponent(p)

  return {
    open: () => http.post<Draft>(base + '/open'),
    read: (p: string) => http.get<Contents>(file(p)),
    image: (p: string) => API_BASE + file(p) + '&image',
    change: (action: string, path: string, options: { to?: string } = {}) =>
      http.post<{ hash: string }>(base + '/file', { action, path, ...options }),
    upload: (p: string, data: File) => http.binary<{ hash: string }>(file(p), data),
    report: (files: DraftEdit[]) => http.post<Inspection>(base + '/report', { files }),
    save: (files: DraftEdit[]) => http.post<SavedHashes>(base + '/save', { files }),
    copy: (id: string) => http.post<{ id: string }>(base + '/copy', { id }),
    trial: (changes: DraftChanges) => http.post<Trial>(base + '/trial', changes),
    references: (p: string) => http.get<Issue[]>(base + '/references?path=' + encodeURIComponent(p)),
    records: () => http.get<Save[]>(base + '/trials'),
    version: (changes: DraftChanges) =>
      http.post<{ result: ImportResult; saved: SavedHashes }>(base + '/version', changes),
  }
}
