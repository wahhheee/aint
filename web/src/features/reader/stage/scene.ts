import { parseMarkup, type Attrs, type Block, type Inline } from '@/markup/parse'
import type { DisplayItem } from '@/api/types'

function lastScene(nodes: (Block | Inline)[]): Attrs | undefined {
  for (let i = nodes.length - 1; i >= 0; i--) {
    const node = nodes[i]
    if ((node.type === 'scene' || (node.type === 'tag' && node.name === 'scene')) && node.attrs.bg) return node.attrs
    if ('children' in node) {
      const scene = lastScene(node.children)
      if (scene) return scene
    }
  }
}

/** 从最近的正文向前找背景，完整的场景标记才会生效。 */
export function sceneBackground(items: DisplayItem[], tags: Set<string>): Attrs | undefined {
  if (!tags.has('scene')) return
  for (let i = items.length - 1; i >= 0; i--) {
    const item = items[i]
    if (item.t === 'text') {
      const scene = lastScene(parseMarkup(item.markup, { tags, drafting: true }))
      if (scene) return scene
    }
  }
}
