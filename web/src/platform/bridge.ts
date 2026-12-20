/** 两个宿主只把消息通道交给内置文档。浏览器开发模式继续直接使用 fetch 和 EventSource。 */
type Port = Pick<MessagePort, 'postMessage' | 'addEventListener'>
const desktop = (globalThis as typeof globalThis & { chrome?: { webview?: Port } }).chrome?.webview
export const platform =
  globalThis.location?.origin !== 'https://aint.invalid' ? 'browser' : desktop ? 'windows' : 'android'
export const native = platform !== 'browser'
// 窗口和 Activity 只给 /app 下的内置文档发消息。素材和业务路径始终相对于源地址。
export const appRoot = native ? '/app' : '/'

export function currentRoute() {
  return native ? window.location.pathname.slice(appRoot.length) || '/' : window.location.pathname
}

export interface Reply {
  id: number
  op: 'ready' | 'events' | 'response' | 'error' | 'command'
  status: number
  requestId?: string
  body?: string
}

let counter = 0
const pending = new Map<number, (reply: Reply) => void>()
let port: Port | undefined
const queue: string[] = []

function bind(channel: Port) {
  port = channel
  channel.addEventListener('message', (message) => {
    // 只消费宿主发来的 JSON 响应。
    if (typeof message.data !== 'string' || !message.data.startsWith('{')) return
    const reply = JSON.parse(message.data) as Reply
    if (reply.op === 'command') {
      const consumed = !window.dispatchEvent(new CustomEvent('aint:command', { detail: reply.body, cancelable: true }))
      if (!consumed && reply.body === 'back') tellHost('minimize')
    } else {
      pending.get(reply.id)?.(reply)
    }
  })
  for (const message of queue.splice(0)) channel.postMessage(message)
}

if (native) {
  document.documentElement.dataset.platform = platform
  if (desktop) bind(desktop)
  else {
    const receivePort = (event: MessageEvent) => {
      if (event.data !== 'aint:connect' || !event.ports[0]) return
      window.removeEventListener('message', receivePort)
      bind(event.ports[0])
      event.ports[0].start()
    }
    window.addEventListener('message', receivePort)
  }
}

function post(prefix: '!' | '@', request: object) {
  const message = prefix + JSON.stringify(request)
  if (port) port.postMessage(message)
  else queue.push(message)
}

export type UpdateAction =
  | 'updateAuto'
  | 'updateCheck'
  | 'updateStatus'
  | 'updateDownload'
  | 'updateCancel'
  | 'updateInstall'
  | 'updatePreference'

type Action =
  | UpdateAction
  | 'skillStatus'
  | 'skillChange'
  | 'webViewInfo'
  | 'localNetwork'
  | 'webStatus'
  | 'startWeb'
  | 'stopWeb'
  | 'fonts'
  | 'backup'
  | 'backupEncrypted'
  | 'unlock'
  | 'preview'
  | 'previewFolder'
  | 'restore'
  | 'discard'
  | 'download'
  | 'openData'
  | 'openLogs'
  | 'folder'
  | 'rollback'

export function hostAction(action: Action, value = ''): Promise<string> {
  return new Promise((resolve, reject) => {
    const id = ++counter
    pending.set(id, (reply) => {
      pending.delete(id)
      if (reply.op === 'error') reject(new Error(reply.body))
      else resolve(reply.body ?? '')
    })
    post('@', { id, action, value })
  })
}

export function tellHost(
  action: 'theme' | 'title' | 'dirty' | 'minimize' | 'ready' | 'saveRoute' | 'sidebar' | 'uiFont',
  value = '',
) {
  if (native) post('@', { id: 0, action, value })
}

interface Options {
  method: string
  body?: string | FormData | Blob
  signal?: AbortSignal
  progress?: (loaded: number, total: number) => void
  events?: (frames: string) => void
}

export async function nativeRequest(path: string, { method, body, signal, progress, events }: Options) {
  signal?.throwIfAborted()
  const id = ++counter
  // 大型编辑请求也走有背压的分块通道，避免在宿主的 UI 线程一次解码整本稿件。
  const upload =
    body instanceof FormData || body instanceof Blob || (typeof body === 'string' && body.length > 128 * 1024)
      ? new Response(body)
      : undefined
  const reader = upload?.body?.getReader()
  let loaded = 0
  const size =
    body instanceof Blob
      ? body.size
      : body instanceof FormData
        ? [...body.values()].reduce((n, v) => n + (v instanceof Blob ? v.size : v.length), 0)
        : 0

  return new Promise<Reply>((resolve, reject) => {
    const finish = () => {
      pending.delete(id)
      signal?.removeEventListener('abort', abort)
      void reader?.cancel().catch(() => {})
    }
    const abort = () => {
      post('!', { op: 'cancel', id })
      finish()
      reject(signal?.reason instanceof Error ? signal.reason : new DOMException('操作已取消', 'AbortError'))
    }
    // 每次确认后读取下一块。大作品和多文件导入不会整包转换为字符串。
    async function* chunks() {
      if (!reader) return
      for (;;) {
        const { done, value } = await reader.read()
        if (done) return
        for (let start = 0; start < value.length; start += 192 * 1024) {
          yield value.subarray(start, start + 192 * 1024)
        }
      }
    }
    const stream = chunks()
    async function sendChunk() {
      const { done, value } = await stream.next()
      if (!pending.has(id)) return
      if (done) {
        post('!', { op: 'finish', id })
        return
      }
      let data = ''
      for (let start = 0; start < value.length; start += 8192) {
        data += String.fromCharCode(...value.subarray(start, start + 8192))
      }
      loaded += value.length
      if (size) progress?.(Math.min(loaded, size), size)
      post('!', { op: 'chunk', id, chunk: btoa(data) })
    }
    signal?.addEventListener('abort', abort, { once: true })
    pending.set(id, (reply) => {
      if (reply.op === 'ready') {
        void sendChunk().catch((error: unknown) => {
          post('!', { op: 'cancel', id })
          finish()
          reject(error instanceof Error ? error : new Error(String(error)))
        })
      } else if (reply.op === 'events') {
        events?.(reply.body ?? '')
      } else {
        finish()
        if (reply.op === 'error') reject(new Error(reply.body))
        else resolve(reply)
      }
    })
    post('!', {
      id,
      op: upload ? 'upload' : 'request',
      method,
      path,
      type:
        body instanceof FormData
          ? upload?.headers.get('content-type')
          : typeof body === 'string'
            ? 'application/json'
            : 'application/octet-stream',
      body: !upload && typeof body === 'string' ? body : undefined,
    })
  })
}
