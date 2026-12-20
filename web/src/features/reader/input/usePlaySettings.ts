import { useCallback, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { isApiError } from '@/api/errors'
import { useSettings } from '@/api/queries'
import type { Save, SaveSettings } from '@/api/types'
import { confirmAction } from '@/components/common/confirm'
import { useSaveSettings } from '@/features/save/useSaveSettings'
import { confirmContextBudget } from '@/lib/confirmContextBudget'
import { selectBusy, useReader } from '@/stores/reader'

type Panel = 'model' | 'budget'

/** 两个游玩设置面板共用草稿；离开面板和开始回合等待同一次保存。 */
export function usePlaySettings(save: Save) {
  const { t } = useTranslation()
  const global = useSettings()
  const { update, disabled } = useSaveSettings(save.id)
  const [panel, setPanel] = useState<Panel | null>(null)
  const [patch, setPatch] = useState<Partial<SaveSettings>>({})
  const [saving, setSaving] = useState(false)
  const [retryable, setRetryable] = useState(false)
  const pending = useRef<Promise<boolean> | null>(null)
  const formRef = useRef<HTMLFormElement>(null)
  const setForm = useCallback((form: HTMLFormElement | null) => {
    formRef.current = form
  }, [])
  const value = { ...save.settings, ...patch }
  const changes = Object.fromEntries(
    Object.entries(patch).filter(([k, v]) => v !== save.settings[k as keyof SaveSettings]),
  )
  const dirty = Object.keys(changes).length > 0
  const discard = () => {
    setRetryable(false)
    setPatch({})
    setPanel(null)
    return false
  }

  const commit = (retry = false): Promise<boolean> => {
    if (pending.current) return pending.current
    if (!panel) return Promise.resolve(true)
    // 临时故障后只允许显式重试。继续点外面、切面板或发送都不能再次提交失败的草稿。
    if (retryable && !retry) return Promise.resolve(discard())
    if (formRef.current && !formRef.current.reportValidity()) return Promise.resolve(false)
    if (!dirty) {
      discard()
      return Promise.resolve(true)
    }
    if (disabled) return Promise.resolve(discard())
    setRetryable(false)
    setSaving(true)
    const persist = async () => {
      if (
        value.narrator_model !== save.settings.narrator_model &&
        !(await confirmAction(t('playSettings.switchWarning'), 'model_switch'))
      )
        return discard()
      const budget = value.context_budget || global.data?.context.budget || 0
      const current = save.settings.context_budget || global.data?.context.budget
      if (!(await confirmContextBudget(budget, current))) return discard()
      if (value.helpers && !save.settings.helpers && !(await confirmAction(t('background.helperCost'))))
        return discard()
      const reader = useReader.getState()
      if (selectBusy(reader) || reader.compacting) return discard()
      try {
        await update.mutateAsync(changes)
        setPatch({})
        setPanel(null)
        return true
      } catch (err) {
        // useSaveSettings 已报告错误。断网和服务暂不可用时允许重试，缺少密钥等错误直接退出。
        if (isApiError(err) && err.code !== 'model_missing' && (err.code === 'network' || err.status >= 500)) {
          setRetryable(true)
          return false
        }
        return discard()
      }
    }
    pending.current = persist().then((saved) => {
      if (!saved) pending.current = null
      setSaving(false)
      return saved
    })
    return pending.current
  }

  const open = async (next: Panel) => {
    if (panel === next) {
      await commit()
    } else if (!panel || (await commit())) {
      pending.current = null
      setPatch({})
      setPanel(next)
    }
  }

  return {
    panel,
    dirty,
    retryable,
    cancel: () => {
      if (!pending.current) discard()
    },
    value,
    saving,
    disabled: disabled || saving,
    setForm,
    commit,
    open,
    change: (changes: Partial<SaveSettings>) => {
      if (disabled || saving) return
      pending.current = null
      setRetryable(false)
      setPatch((p) => ({ ...p, ...changes }))
    },
  }
}

export type PlaySettings = ReturnType<typeof usePlaySettings>
