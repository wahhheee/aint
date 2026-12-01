import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { errorMessage } from '@/api/errors'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import type { Entry } from './api'
import { containsPath, movedPath, parentFolder } from './treePaths'

export function MoveEntryDialog({
  source,
  entries,
  onMove,
  close,
}: {
  source: string
  entries: Entry[]
  onMove: (from: string, to: string) => Promise<void>
  close: () => void
}) {
  const { t } = useTranslation()
  const [folder, setFolder] = useState(parentFolder(source))
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const paths = new Set(entries.map((e) => e.path))
  const choices = ['', ...entries.filter((e) => e.directory && !containsPath(source, e.path)).map((e) => e.path)]
  const to = movedPath(source, folder)

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) close()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('editor.move')}</DialogTitle>
          <DialogDescription className="break-all">{source}</DialogDescription>
        </DialogHeader>
        <form
          className="grid gap-4"
          onSubmit={async (e) => {
            e.preventDefault()
            if (busy || paths.has(to)) return
            setBusy(true)
            try {
              await onMove(source, to)
              close()
            } catch (err) {
              setError(errorMessage(err))
              setBusy(false)
            }
          }}
        >
          <label className="grid gap-2">
            {t('editor.destination')}
            <select
              className="w-full rounded-md border border-rule bg-paper px-3 py-2 text-ink"
              value={folder}
              onChange={(e) => {
                setFolder(e.target.value)
                setError('')
              }}
            >
              {choices.map((path) => (
                <option
                  key={path}
                  value={path}
                  disabled={path !== parentFolder(source) && paths.has(movedPath(source, path))}
                >
                  {path || t('editor.rootFolder')}
                </option>
              ))}
            </select>
          </label>
          {error && (
            <p role="alert" className="text-danger">
              {error}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="ghost" disabled={busy} onClick={close}>
              {t('common.cancel')}
            </Button>
            <Button disabled={busy || paths.has(to)}>{t('editor.moveHere')}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
