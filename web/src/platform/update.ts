import { useQuery } from '@tanstack/react-query'

import { hostAction, native, type UpdateAction } from './bridge'

export interface UpdateStatus {
  current: string
  automatic: boolean
  checked_at: number
  busy: '' | 'check' | 'download'
  target?: { version: string; size: number; notes: string; sha256: string }
  received: number
  ready: boolean
  problem?: string
}

export const updateKey = ['nativeUpdate'] as const

export async function updateCommand(action: Exclude<UpdateAction, 'updateInstall'>, value = '') {
  return JSON.parse(await hostAction(action, value)) as UpdateStatus
}

// 只让一个观察者轮询。仅在检查或下载期间频繁读取本机状态，网络间隔由核心控制。
export function useUpdateMonitor() {
  useQuery({
    queryKey: updateKey,
    enabled: native,
    queryFn: () => updateCommand('updateAuto'),
    refetchOnWindowFocus: true,
    refetchInterval: ({ state }) => (state.data?.busy ? 500 : state.data?.automatic ? 15 * 60 * 1000 : false),
    retry: false,
  })
}

export function useUpdateStatus() {
  return useQuery<UpdateStatus>({ queryKey: updateKey, enabled: false, queryFn: () => updateCommand('updateStatus') })
}
