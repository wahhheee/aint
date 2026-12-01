/**
 * SSE 事件契约（与 internal/event/types.go 同步）。
 */
import type {
  ChoiceItem,
  CompactStats,
  DisplayItem,
  PanelRender,
  StateChange,
  TurnInput,
  TurnOperation,
  Usage,
} from './types'

export interface EventMap {
  'session.snapshot': {
    turn: {
      turn_id: string
      parent_id: string
      operation?: TurnOperation
      input: TurnInput
      started: boolean
      items: DisplayItem[]
      seq: number
      tools_running: number
    } | null
    compacting: boolean
    failure?: EventMap['turn.failed']
    compact_failure?: EventMap['compaction.failed']
    helper?: string
    usage?: EventMap['turn.usage']
  }
  'turn.pending': { turn_id: string; parent_id: string; input: TurnInput; operation?: TurnOperation }
  'turn.started': { turn_id: string; parent_id: string; input: TurnInput; operation?: TurnOperation }
  'turn.text': { turn_id: string; seq: number; delta: string }
  'turn.tool': { turn_id: string; call_id: string; name: string; phase: 'start' | 'done' | 'error'; display?: string }
  'turn.display': { turn_id: string; item: DisplayItem }
  'turn.choices': {
    turn_id: string
    choices: {
      t: 'choices'
      timeout_seconds?: number
      default_choice?: string
      prompt?: string
      items: ChoiceItem[]
      free?: boolean
    }
  }
  'turn.state': { turn_id: string; changes: StateChange[] }
  'turn.usage': {
    turn_id: string
    /** 本回合到目前为止的累计用量 */
    usage: Usage
    /** 按货币分别累计的费用（百万分之一货币单位）；unpriced 是未配置价格的调用次数 */
    costs: Record<string, number>
    unpriced: number
    context: { used: number; threshold: number }
  }
  'turn.committed': { turn_id: string; node_id: string; status: 'committed' | 'interrupted' }
  'turn.failed': {
    turn_id: string
    node_id?: string
    parent_id?: string
    input?: TurnInput
    operation?: TurnOperation
    regenerate_id?: string
    code: string
    message: string
    recoverable: boolean
  }
  panels: { panels: PanelRender[] }
  /** 回合以外的操作改了存档（移动 head、修改正文、丢弃、删除分支、编辑记忆或状态、整理）：重新拉取时间线 */
  'timeline.changed': { head_id: string; reason: string }
  'compaction.started': { reason: string }
  'compaction.done': { node_id: string; stats: CompactStats }
  'compaction.failed': { reason?: string; message: string; attempt_id?: string; retry_head?: string; redo?: boolean }
  'helper.progress': { turn_id: string; kind: 'research' | 'curate'; phase: string }
  'work.reloaded': { work_id: string; report: unknown }
  'save.title_failed': { save_id: string }
  'save.titled': { save_id: string; title: string }
}

export type EventType = keyof EventMap

/** EventSource 需要逐个登记事件名。新增事件时在这里补充。 */
export const EVENT_TYPES: EventType[] = [
  'session.snapshot',
  'turn.pending',
  'turn.started',
  'turn.text',
  'turn.tool',
  'turn.display',
  'turn.choices',
  'turn.state',
  'turn.usage',
  'turn.committed',
  'turn.failed',
  'panels',
  'timeline.changed',
  'compaction.started',
  'compaction.done',
  'compaction.failed',
  'helper.progress',
  'work.reloaded',
  'save.titled',
  'save.title_failed',
]

/** 带类型的事件（判别联合），便于在 switch 中收窄。 */
export type AnyEvent = { [K in EventType]: { type: K; id: number; data: EventMap[K] } }[EventType]
