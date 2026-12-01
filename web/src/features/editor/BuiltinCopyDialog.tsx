import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { errorMessage } from '@/api/errors'
import type { Draft } from './api'

export function BuiltinCopyDialog({
  draft,
  copy,
  cancel,
}: {
  draft: Draft
  copy: (id: string) => Promise<void>
  cancel: () => void
}) {
  const { t } = useTranslation()
  const [id, setId] = useState(draft.id.slice(0, 59) + '.copy')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const valid = id !== draft.id && /^[a-z0-9][a-z0-9.-]{2,63}$/.test(id)

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) cancel()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('editor.builtinCopy')}</DialogTitle>
          <DialogDescription>{t('editor.builtinHint', { title: draft.title })}</DialogDescription>
        </DialogHeader>
        <form
          className="grid gap-4"
          onSubmit={async (e) => {
            e.preventDefault()
            if (!valid || busy) return
            setBusy(true)
            try {
              await copy(id)
            } catch (err) {
              setError(errorMessage(err))
              setBusy(false)
            }
          }}
        >
          <label className="grid gap-2">
            {t('editor.copyId')}
            <Input
              autoFocus
              value={id}
              onFocus={(e) => e.target.select()}
              onChange={(e) => {
                setId(e.target.value)
                setError('')
              }}
              aria-describedby="copy-id-hint"
            />
          </label>
          <small className="text-ink-muted" id="copy-id-hint">
            {t('editor.idHint')}
          </small>
          {error && (
            <p role="alert" className="text-danger">
              {error}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="ghost" disabled={busy} onClick={cancel}>
              {t('common.cancel')}
            </Button>
            <Button disabled={!valid || busy}>{t('editor.copyAndEdit')}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
