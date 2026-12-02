import { afterEach, beforeEach, expect, it, vi } from 'vitest'

import { openEventStream } from './sse'

class MockSource extends EventTarget {
  static CLOSED = 2
  static instances: MockSource[] = []
  readyState = 1
  onerror?: () => void
  close = vi.fn(() => {
    this.readyState = MockSource.CLOSED
  })

  constructor(readonly url: string) {
    super()
    MockSource.instances.push(this)
  }

  emit(type: string, id = '') {
    this.dispatchEvent(new MessageEvent(type, { data: '{}', lastEventId: id }))
  }
}

let visibility: DocumentVisibilityState
let close: () => void
function setVisibility(state: DocumentVisibilityState) {
  visibility = state
  document.dispatchEvent(new Event('visibilitychange'))
}

beforeEach(() => {
  visibility = 'visible'
  vi.spyOn(document, 'visibilityState', 'get').mockImplementation(() => visibility)
  vi.useFakeTimers()
  vi.stubGlobal('EventSource', MockSource)
  MockSource.instances.length = 0
})
afterEach(() => {
  close()
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

it('心跳与业务事件延续连接，静默超时只开一次无游标订阅', () => {
  const onEvent = vi.fn()
  const onResync = vi.fn()
  close = openEventStream('/saves/s/events', { watchHeartbeat: true, onEvent, onResync })
  const [original] = MockSource.instances
  original.emit('session.snapshot', '4')
  for (let i = 0; i < 4; i++) {
    vi.advanceTimersByTime(15_000)
    original.emit('heartbeat', '4')
  }
  expect(onEvent).toHaveBeenCalledTimes(1)
  vi.advanceTimersByTime(42_000)
  original.emit('turn.text', '5')
  vi.advanceTimersByTime(44_999)
  expect(original.close).not.toHaveBeenCalled()
  vi.advanceTimersByTime(1)
  setVisibility('visible')
  original.emit('resync')
  vi.advanceTimersByTime(1_300)
  expect(onResync).toHaveBeenCalledTimes(1)
  expect(original.close).toHaveBeenCalledTimes(1)
  expect(MockSource.instances.map((s) => s.url)).toEqual([original.url, original.url])
  original.emit('turn.committed', '6')
  expect(onEvent).toHaveBeenCalledTimes(2)
})

it('后台停用超时检查，短暂离开沿用连接，过期后回到前台立即恢复', () => {
  const onResync = vi.fn()
  close = openEventStream('/saves/s/events', { watchHeartbeat: true, onEvent: vi.fn(), onResync })
  setVisibility('hidden')
  vi.advanceTimersByTime(2_000)
  setVisibility('visible')
  expect(onResync).not.toHaveBeenCalled()
  setVisibility('hidden')
  vi.advanceTimersByTime(60_000)
  expect(onResync).not.toHaveBeenCalled()
  setVisibility('visible')
  expect(onResync).toHaveBeenCalledTimes(1)
  close()
  setVisibility('visible')
  vi.advanceTimersByTime(60_000)
  expect(MockSource.instances).toHaveLength(1)
})

it('明确断线按最后一个业务游标续传，心跳不推进游标', () => {
  close = openEventStream('/saves/s/events', { watchHeartbeat: true, onEvent: vi.fn() })
  const [original] = MockSource.instances
  original.emit('turn.text', '12')
  original.emit('heartbeat')
  original.readyState = MockSource.CLOSED
  original.onerror!()
  vi.advanceTimersByTime(1_300)
  expect(MockSource.instances[1].url).toBe(original.url + '?last_event_id=12')
})
