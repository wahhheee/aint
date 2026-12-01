import { useTranslation } from 'react-i18next'
import { usePresentation, useTimeline } from '@/api/queries'
import { errorMessage } from '@/api/errors'
import type { Presentation, Save } from '@/api/types'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { TurnView } from '@/features/reader/stream/TurnView'
import { MarkupProvider, useMarkupContext } from '@/markup/context'

export function RecordPreview({ record, title, close }: { record: Save; title: string; close: () => void }) {
  const { t } = useTranslation()
  const presentation = usePresentation(record.id)

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close()
      }}
    >
      <DialogContent className="max-h-[85dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        {presentation.isError ? (
          <p role="alert">{errorMessage(presentation.error)}</p>
        ) : presentation.data ? (
          <RecordTurns id={record.id} ui={presentation.data.ui} />
        ) : (
          <p>{t('editor.loading')}</p>
        )}
      </DialogContent>
    </Dialog>
  )
}

function RecordTurns({ id, ui }: { id: string; ui: Presentation['ui'] }) {
  const { t } = useTranslation()
  const timeline = useTimeline(id)
  const markup = useMarkupContext(ui.builtin_tags, ui.tags, ui.characters, ui.assets)

  return (
    <MarkupProvider value={markup}>
      <div className="work-root space-y-6">
        {timeline.isError && <p role="alert">{errorMessage(timeline.error)}</p>}
        {timeline.hasNextPage && (
          <Button variant="ghost" disabled={timeline.isFetchingNextPage} onClick={() => void timeline.fetchNextPage()}>
            {t('reader.loadEarlier')}
          </Button>
        )}
        {timeline.data?.nodes.map((n) =>
          n.display?.length ? <TurnView key={n.id} items={n.display} commands={ui.commands} /> : null,
        )}
      </div>
    </MarkupProvider>
  )
}
