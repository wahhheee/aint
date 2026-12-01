import { useTranslation } from 'react-i18next'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

export type SaveReason = 'close' | 'exit' | 'trial' | 'version'

export type SaveChoice = 'save' | 'discard' | 'cancel'

export function SaveDialog({
  reason,
  paths,
  choose,
}: {
  reason: SaveReason
  paths: string[]
  choose: (choice: SaveChoice) => void
}) {
  const { t } = useTranslation()

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) choose('cancel')
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('editor.unsavedTitle')}</DialogTitle>
          <DialogDescription>{t(`editor.prompt.${reason}`)}</DialogDescription>
        </DialogHeader>
        <ul className="max-h-48 overflow-auto rounded-md bg-hover px-3 py-2 font-mono text-xs leading-6">
          {paths.map((p) => (
            <li className="break-all" key={p}>
              {p}
            </li>
          ))}
        </ul>
        <DialogFooter>
          <Button variant="ghost" onClick={() => choose('cancel')}>
            {t('common.cancel')}
          </Button>
          {(reason === 'close' || reason === 'exit') && (
            <Button variant="outline" onClick={() => choose('discard')}>
              {t('editor.dontSave')}
            </Button>
          )}
          <Button onClick={() => choose('save')}>{t(`editor.confirmSave.${reason}`)}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
