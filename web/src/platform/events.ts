import { nativeRequest } from './bridge'

/** 服务端只在完整 SSE 帧之后刷新。一次刷新可包含握手、快照和多份增量。 */
export class NativeEvents extends EventTarget {
  readyState: number = EventSource.CONNECTING
  onopen?: () => void
  onerror?: () => void
  private controller = new AbortController()

  constructor(path: string) {
    super()
    const ended = () => {
      if (this.controller.signal.aborted) return
      this.readyState = EventSource.CLOSED
      this.onerror?.()
    }
    void nativeRequest(path, {
      method: 'GET',
      signal: this.controller.signal,
      events: (frames) => {
        if (this.readyState === EventSource.CONNECTING) {
          this.readyState = EventSource.OPEN
          this.onopen?.()
        }
        for (const frame of frames.split('\n\n')) {
          if (this.controller.signal.aborted) return
          const type = /^event: (.+)$/m.exec(frame)?.[1]
          if (!type) continue
          const data = /^data: (.*)$/m.exec(frame)?.[1] ?? ''
          const lastEventId = /^id: (\d+)$/m.exec(frame)?.[1] ?? ''
          this.dispatchEvent(new MessageEvent(type, { data, lastEventId }))
        }
      },
    }).then(ended, ended)
  }

  close() {
    this.readyState = EventSource.CLOSED
    this.controller.abort()
  }
}
