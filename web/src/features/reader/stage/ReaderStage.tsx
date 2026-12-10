import { useMemo } from 'react'

import type { Timeline } from '@/api/types'
import { useReader } from '@/stores/reader'

import { useReaderContext } from '../ReaderContext'
import { cutAfter } from '../stream/cutAfter'
import { sceneBackground } from './scene'
import { StageBackground } from './StageBackground'

export function ReaderStage({ timeline }: { timeline?: Timeline }) {
  const { ui, reading } = useReaderContext()
  const draft = useReader((s) => s.draft)
  const pendingParent = useReader((s) => s.pendingParent)
  const parent = draft?.operation?.kind === 'choices' ? null : (draft?.parentId ?? pendingParent)
  const draftId = draft?.turnId
  const items = draft?.items
  const tags = useMemo(() => new Set(ui.builtin_tags), [ui.builtin_tags])

  // 历史回合只随分支、分页或标签配置变化；流式片段只需解析当前草稿。
  const history = useMemo(() => {
    if (!tags.has('scene')) return
    const nodes = cutAfter(timeline?.nodes.filter((n) => n.id !== draftId) ?? [], parent)
    for (let i = nodes.length - 1; i >= 0; i--) {
      const scene = sceneBackground(nodes[i].display, tags)
      if (scene) return scene
    }
  }, [timeline?.nodes, draftId, parent, tags])
  const scene = useMemo(() => (items && sceneBackground(items, tags)) ?? history, [items, tags, history])
  const asset = scene && ui.assets.find((a) => a.kind === 'image' && (a.id === scene.bg || a.path === scene.bg))
  return (
    <StageBackground
      asset={asset}
      intensity={reading?.stage_intensity}
      transition={scene?.transition}
      reduce={
        reading?.reduce_motion === 'on' ||
        (reading?.reduce_motion !== 'off' && window.matchMedia('(prefers-reduced-motion: reduce)').matches)
      }
    />
  )
}
