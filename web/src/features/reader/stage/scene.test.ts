import { expect, it } from 'vitest'

import type { DisplayItem } from '@/api/types'
import { sceneBackground } from './scene'

it('取最近的有效背景，跳过旧音效、转义文本和尚未写完的场景', () => {
  const items: DisplayItem[] = [
    { t: 'text', markup: '<scene bg="harbor"/>' },
    { t: 'text', markup: '<say>雨落。<sfx src="bell"><scene bg="woods" transition="cut"/></say>' },
    { t: 'text', markup: '\\<scene bg="escaped"/>\n<scene title="下一章"/>\n<scene bg="unfinished"' },
    { t: 'input', kind: 'free', text: '<scene bg="player"/>' },
  ]
  expect(sceneBackground(items, new Set(['scene', 'say']))).toEqual({ bg: 'woods', transition: 'cut' })
  expect(sceneBackground(items, new Set(['say']))).toBeUndefined()
})
