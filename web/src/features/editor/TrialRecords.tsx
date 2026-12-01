import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { Save } from '@/api/types'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { formatRelative } from '@/lib/format'
import { RecordPreview } from './RecordPreview'
import type { Inspection } from './api'

export function TrialRecords({
  records,
  openings,
  close,
  play,
}: {
  records: Save[]
  openings?: Inspection['openings']
  close: () => void
  play: (record: Save) => void
}) {
  const { t } = useTranslation()
  const [reading, setReading] = useState<Save | null>(null)
  const title = (record: Save) =>
    record.title.trim() || openings?.find((o) => o.id === record.opening_id)?.title || record.opening_id
  if (reading) return <RecordPreview title={title(reading)} record={reading} close={() => setReading(null)} />

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) close()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('editor.records')}</DialogTitle>
        </DialogHeader>
        <div className="max-h-[60dvh] overflow-auto">
          {!records.length && <p>{t('editor.none')}</p>}
          {records.map((record) => (
            <div key={record.id} className="flex flex-wrap items-center gap-2 border-b border-rule py-3">
              <div className="min-w-0 flex-1">
                <b className="block break-words">{title(record)}</b>
                <small className="text-ink-muted">
                  {t('work.turns', { n: record.turn_count })} ·{' '}
                  {formatRelative(record.last_played_at || record.created_at)}
                </small>
              </div>
              <Button variant="ghost" size="sm" onClick={() => setReading(record)}>
                {t('editor.readRecord')}
              </Button>
              <Button variant="outline" size="sm" onClick={() => play(record)}>
                {t('editor.continueTrial')}
              </Button>
            </div>
          ))}
        </div>
      </DialogContent>
    </Dialog>
  )
}
