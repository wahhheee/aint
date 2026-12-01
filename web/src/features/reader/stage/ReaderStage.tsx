import { useMemo } from 'react'

import type { Timeline } from '@/api/types'
import { useReader } from '@/stores/reader'

import { useReaderContext } from '../ReaderContext'
import { cutAfter } from '../stream/cutAfter'
import { stageCues } from './scene'
import { StageAudio } from './StageAudio'
import { StageBackground } from './StageBackground'

export function ReaderStage({ timeline, openingId }: { timeline?: Timeline; openingId?: string }) {
  const { ui, reading } = useReaderContext()
  const draft = useReader((s) => s.draft)
  const pendingParent = useReader((s) => s.pendingParent)
  const parent = draft?.operation?.kind === 'choices' ? null : (draft?.parentId ?? pendingParent)
  const draftId = draft?.turnId
  const items = draft?.items
  const tags = ui.builtin_tags

  // 历史回合只随分支、分页或标签配置变化；流式片段只需解析当前草稿。
  const history = useMemo(() => {
    const nodes = timeline?.nodes.filter((n) => n.id !== draftId) ?? []
    return stageCues(
      cutAfter(nodes, parent).map((n) => ({ id: n.id, items: n.display })),
      tags,
    )
  }, [timeline?.nodes, draftId, parent, tags])
  const cues = useMemo(
    () => (draftId && items ? history.concat(stageCues([{ id: draftId, items }], tags)) : history),
    [history, draftId, items, tags],
  )
  const scene = cues.findLast((cue) => cue.kind === 'scene' && cue.attrs.bg)
  const bg = scene?.attrs.bg
  const asset = tags.includes('scene')
    ? ui.assets.find((a) => a.kind === 'image' && (a.id === bg || a.path === bg))
    : undefined
  return (
    <>
      <StageBackground
        asset={asset}
        intensity={reading?.stage_intensity}
        transition={scene?.attrs.transition}
        reduce={
          reading?.reduce_motion === 'on' ||
          (reading?.reduce_motion !== 'off' && window.matchMedia('(prefers-reduced-motion: reduce)').matches)
        }
      />
      <StageAudio key={openingId} cues={cues} draftId={draftId} assets={ui.assets} />
    </>
  )
}
