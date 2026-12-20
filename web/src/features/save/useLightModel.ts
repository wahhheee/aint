import { useModels, useProviders, useSettings } from '@/api/queries'
import { needsKey } from '@/lib/modelLabel'

/** 迁移后的轻量模型可能只有配置。所有自动任务等本机凭据状态明确后再启用。 */
export function useLightModel() {
  const settings = useSettings()
  const models = useModels()
  const providers = useProviders()
  const model = models.data?.find((m) => m.id === settings.data?.models.light)
  const provider = providers.data?.find((p) => p.id === model?.provider_id)
  if (!provider || needsKey(provider)) return undefined
  return model
}
