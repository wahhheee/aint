/** SSE 连接管理。普通断线按游标续传，重新同步时清除游标以取得完整快照。 */
import { native } from '@/platform/bridge'
import { NativeEvents } from '@/platform/events'
import { API_BASE } from './client'
import { EVENT_TYPES, type AnyEvent } from './events'

export type StreamStatus = 'connecting' | 'open' | 'reconnecting'

export interface StreamHandlers {
  /** 消费方发现增量不完整时可返回原因，请求以快照重新同步。 */
  onEvent: (ev: AnyEvent) => string | void
  onResync?: () => void
  onStatus?: (status: StreamStatus) => void
  /** 存档主题每 15 秒发送一次可见心跳。 */
  watchHeartbeat?: boolean
}

const MAX_BACKOFF = 15_000
const STALE_AFTER = 45_000

/** 打开事件流，返回关闭函数。path 形如 `/saves/{id}/events`。 */
export function openEventStream(path: string, handlers: StreamHandlers): () => void {
  let es: EventSource | NativeEvents | null = null
  let lastId = 0
  let attempt = 0
  let retryTimer: number | undefined
  let activityTimer: number | undefined
  let lastActivity = 0
  const debug = import.meta.env.DEV && typeof localStorage !== 'undefined' && localStorage.getItem('debugSSE') === '1'

  function reconnect(reason?: string) {
    if (!es) return
    es.close()
    es = null
    window.clearTimeout(activityTimer)
    if (reason) {
      console.debug('[sse] 重新同步', path, reason)
      lastId = 0
      handlers.onResync?.()
    }
    handlers.onStatus?.('reconnecting')
    attempt++
    const delay = Math.min(MAX_BACKOFF, 500 * 2 ** attempt) * (0.8 + Math.random() * 0.4)
    retryTimer = window.setTimeout(connect, delay)
  }

  // 增量只更新收件时间。到期或回到前台时再检查，后台冻结期间经过的时间也计入。
  function checkActivity() {
    window.clearTimeout(activityTimer)
    if (!es || document.visibilityState !== 'visible') return
    const remaining = STALE_AFTER - Math.max(0, Date.now() - lastActivity)
    if (remaining <= 0) reconnect('存档事件流超时')
    else activityTimer = window.setTimeout(checkActivity, remaining)
  }

  function connect() {
    handlers.onStatus?.(attempt === 0 ? 'connecting' : 'reconnecting')
    const url = API_BASE + path + (lastId > 0 ? `?last_event_id=${lastId}` : '')
    const source = native ? new NativeEvents(url) : new EventSource(url)
    es = source
    if (handlers.watchHeartbeat) {
      lastActivity = Date.now()
      checkActivity()
      source.addEventListener('heartbeat', () => {
        if (es === source) lastActivity = Date.now()
      })
    }
    source.onopen = () => {
      if (es !== source) return
      attempt = 0
      lastActivity = Date.now()
      handlers.onStatus?.('open')
    }
    source.onerror = () => {
      if (es !== source) return
      // CONNECTING 表示浏览器正在按 Last-Event-ID 续传。
      if (source.readyState === EventSource.CLOSED) reconnect()
      else handlers.onStatus?.('reconnecting')
    }
    for (const type of EVENT_TYPES) {
      source.addEventListener(type, (raw) => {
        if (es !== source) return
        const msg = raw as MessageEvent<string>
        const id = Number(msg.lastEventId) || 0
        let data: unknown
        try {
          data = JSON.parse(msg.data)
        } catch {
          if (handlers.watchHeartbeat) reconnect(`无法解析 ${type}`)
          else console.error('[sse] 无法解析事件', type, msg.data)
          return
        }
        if (id > 0 || type === 'session.snapshot') lastId = id
        if (handlers.watchHeartbeat) lastActivity = Date.now()
        if (debug) console.debug('[sse]', id, type, data)
        const reason = handlers.onEvent({ type, id, data } as AnyEvent)
        if (reason) reconnect(reason)
      })
    }
    source.addEventListener('resync', () => {
      if (es === source) reconnect('服务端要求重新同步')
    })
  }

  if (handlers.watchHeartbeat) document.addEventListener('visibilitychange', checkActivity)
  connect()
  return () => {
    document.removeEventListener('visibilitychange', checkActivity)
    window.clearTimeout(activityTimer)
    window.clearTimeout(retryTimer)
    es?.close()
    es = null
  }
}
