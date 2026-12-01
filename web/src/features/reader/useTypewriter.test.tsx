import { act, cleanup, renderHook } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { useTypewriter } from './useTypewriter'

beforeEach(() => vi.useFakeTimers())
afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

it('完整停顿标签暂停，跳过立即显示缓冲，切换回合重新开始', async () => {
  const source = '甲<pause ms="1000"/>' + '乙'.repeat(20)
  const { result, rerender } = renderHook(({ key }) => useTypewriter(source.length, 'normal', key, source), {
    initialProps: { key: 'a' },
  })
  await act(() => vi.advanceTimersByTime(500))
  expect(result.current.shown).toBe(source.indexOf('乙'))
  await act(() => vi.advanceTimersByTime(300))
  expect(result.current.shown).toBe(source.indexOf('乙'))
  act(() => result.current.revealAll())
  expect(result.current.done).toBe(true)
  rerender({ key: 'b' })
  expect(result.current.shown).toBe(0)
})

it('即时阅读不等待停顿，转义停顿不触发', async () => {
  const source = '甲\\<pause ms="5000"/>乙'
  const { result } = renderHook(() => useTypewriter(source.length, 'normal', 'a', source))
  await act(() => vi.advanceTimersByTime(1500))
  expect(result.current.done).toBe(true)
  const instant = renderHook(() => useTypewriter(25, 'instant', 'b', '<pause ms="5000"/>'))
  expect(instant.result.current.shown).toBe(25)
})

it('即时模式保留空格键的浏览器行为', () => {
  renderHook(() => useTypewriter(25, 'instant', 'a'))
  const space = new KeyboardEvent('keydown', { code: 'Space', bubbles: true, cancelable: true })
  document.body.dispatchEvent(space)
  expect(space.defaultPrevented).toBe(false)
})
