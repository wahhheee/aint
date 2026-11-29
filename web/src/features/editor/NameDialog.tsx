import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { errorMessage } from '@/api/errors'

export function NameDialog({
  label,
  value = '',
  onClose,
  onSubmit,
}: {
  label: string
  value?: string
  onClose: () => void
  onSubmit: (value: string) => Promise<void>
}) {
  const { t } = useTranslation()
  const [name, setName] = useState(value)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)

  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !busy) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{label}</DialogTitle>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={async (e) => {
            e.preventDefault()
            if (busy) return
            setBusy(true)
            try {
              await onSubmit(name.trim())
              onClose()
            } catch (e) {
              setErr(errorMessage(e))
            } finally {
              setBusy(false)
            }
          }}
        >
          <Input autoFocus aria-label={label} value={name} onChange={(e) => setName(e.target.value)} />
          {err && (
            <p role="alert" className="text-danger">
              {err}
            </p>
          )}
          <Button disabled={busy || !name.trim()}>{t('editor.ok')}</Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
