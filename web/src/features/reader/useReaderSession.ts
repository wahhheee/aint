/**
 * 阅读页会话：订阅存档事件流，把事件分发给 reader store 与查询缓存。
 *
 * 数据流：
 *   SSE ─┬─ turn.* ──────────► useReader.dispatch（草稿回合）
 *        ├─ turn.committed ──► 刷新时间线、存档信息、累计用量、书架"继续阅读"
 *        ├─ panels ──────────► 直接写入面板缓存（不额外请求）
 *        ├─ timeline.changed、compaction.done ─► 刷新时间线、累计用量、存档信息、记忆、分支
 *        ├─ compaction.failed ─► 阅读状态保留未采用的整理提示
 *        └─ session.snapshot ─► 恢复完整会话状态并刷新已提交数据
 */
import { useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'

import { qk } from '@/api/queries'
import { openEventStream } from '@/api/sse'
import { useReader } from '@/stores/reader'

export function useReaderSession(saveId: string) {
  const qc = useQueryClient()
  const resyncVersion = useReader((s) => s.resyncVersion)

  useEffect(() => {
    const { reset, dispatch, setConnection } = useReader.getState()
    reset(saveId)
    let initialized = false

    // 存档查询键包含时间线、面板、记忆与用量。取消事件前的请求，使首次查询也重新读取当前状态。
    const refreshSave = async (resetTimeline = false) => {
      const filters = { queryKey: qk.save(saveId) }
      await qc.cancelQueries(filters)
      if (resetTimeline) void qc.resetQueries({ queryKey: qk.timeline(saveId) })
      await qc.invalidateQueries(filters)
    }

    return openEventStream(`/saves/${saveId}/events`, {
      watchHeartbeat: true,
      onStatus: (status) => {
        if (status !== 'open' || initialized) setConnection(status)
      },
      onResync: () => {
        initialized = false
        setConnection('reconnecting')
      },
      onEvent: (ev) => {
        if (ev.type === 'turn.text') {
          const { draft } = useReader.getState()
          // 正文依赖开始事件和前一段。保留当前草稿，等快照一次补齐缺失的部分。
          if (draft?.turnId !== ev.data.turn_id) return '缺少当前回合草稿'
          if (ev.data.seq > draft.seq + 1) return `正文序号从 ${draft.seq} 跳至 ${ev.data.seq}`
        }
        dispatch(ev)
        switch (ev.type) {
          case 'session.snapshot':
            initialized = true
            setConnection('open')
            void refreshSave()
            void qc.invalidateQueries({ queryKey: qk.recentSaves })
            break
          case 'turn.committed':
            void refreshSave()
            void qc.invalidateQueries({ queryKey: qk.recentSaves })
            break
          case 'turn.failed':
            void refreshSave()
            break
          case 'panels':
            qc.setQueryData(qk.panels(saveId), { panels: ev.data.panels })
            break
          case 'timeline.changed':
          case 'compaction.done':
            void refreshSave(ev.type === 'timeline.changed' && ev.data.reason === 'opening')
            void qc.invalidateQueries({ queryKey: qk.recentSaves })
            break
        }
      },
    })
  }, [saveId, qc, resyncVersion])
}
