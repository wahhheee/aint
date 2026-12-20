import { Brain, Cpu, Ellipsis, Plug, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { errorMessage } from '@/api/errors'
import {
  useModels,
  useProviderMutations,
  useProviders,
  useSettings,
  useSystemInfo,
  useUpdateSettings,
} from '@/api/queries'
import type { Model, ProviderView } from '@/api/types'
import { needsKey } from '@/lib/modelLabel'
import { LoadError } from '@/components/common/LoadError'
import { ReasoningControl } from '@/components/common/ReasoningControl'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { formatTokens } from '@/lib/format'
import { cn } from '@/lib/utils'
import { platform } from '@/platform/bridge'

import { LocalNetworkSetting } from '../providers/LocalNetworkSetting'
import { ModelDialog } from '../providers/ModelDialog'
import { ProviderDialog, type ProviderStep } from '../providers/ProviderDialog'
import { PROTOCOL_LABEL, priceSummary } from '../providers/protocols'
import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

type Removing = { kind: 'provider'; item: ProviderView } | { kind: 'model'; item: Model }

export function ProvidersSection() {
  const { t } = useTranslation()
  const info = useSystemInfo()
  const providers = useProviders()
  const models = useModels()
  const settings = useSettings()
  const updateSettings = useUpdateSettings()
  const { removeProvider, removeModel } = useProviderMutations()

  const [dialog, setDialog] = useState<{ provider?: ProviderView; step: ProviderStep; modelId?: string } | null>(null)
  const [editing, setEditing] = useState<Model | undefined>()
  const [removing, setRemoving] = useState<Removing | null>(null)
  const fake = info.data?.fake_llm
  const narrator = settings.data?.models.narrator
  const light = settings.data?.models.light
  const providerOf = (m: Model) => providers.data?.find((p) => p.id === m.provider_id)

  const confirmRemove = () => {
    if (!removing) return
    const done = {
      onSuccess: () => toast(t('settings.providers.removed')),
      onError: (e: Error) => toast.error(errorMessage(e)),
    }
    if (removing.kind === 'provider') removeProvider.mutate(removing.item.id, done)
    else removeModel.mutate(removing.item.id, done)
    setRemoving(null)
  }

  const addButton = (size: 'xs' | 'sm') => (
    <Button
      variant={size === 'xs' ? 'ghost' : 'default'}
      size={size}
      onClick={() => setDialog({ step: 'form' })}
      disabled={fake}
    >
      <Plus />
      {t('settings.providers.add')}
    </Button>
  )

  return (
    <section>
      <SectionTitle description={t('settings.providers.intro')}>{t('settings.sections.providers')}</SectionTitle>

      {fake && (
        <p className="mb-8 flex gap-3 rounded-xl border border-rule bg-paper-raised px-4 py-3 text-[13px] leading-6 text-ink-muted">
          <span aria-hidden className="mt-2.5 size-1.5 shrink-0 rounded-full bg-gold" />
          {t('app.fakeHint')}
        </p>
      )}

      {settings.isError && <LoadError error={settings.error} />}
      {settings.data && (
        <SettingGroup title={t('settings.providers.defaults')}>
          <SettingRow
            wide
            icon={Brain}
            label={t('settings.providers.defaultReasoning')}
            hint={t('settings.providers.defaultReasoningHint')}
          >
            <ReasoningControl
              label={t('settings.providers.defaultReasoning')}
              variant="segmented"
              value={settings.data.play.reasoning}
              disabled={updateSettings.isPending}
              onChange={(reasoning) =>
                updateSettings.mutate({ play: { reasoning } }, { onError: (e) => toast.error(errorMessage(e)) })
              }
            />
          </SettingRow>
        </SettingGroup>
      )}

      {providers.isError && <LoadError error={providers.error} />}
      {providers.data && (
        <SettingGroup title={t('settings.providers.services')} action={providers.data.length > 0 && addButton('xs')}>
          {providers.data.length === 0 ? (
            <div className="flex flex-col items-center px-6 py-10 text-center">
              <p className="text-ink-muted">{t('settings.providers.empty')}</p>
              <div className="mt-4">{addButton('sm')}</div>
            </div>
          ) : (
            providers.data.map((p) => (
              <SettingRow
                key={p.id}
                wide
                icon={Plug}
                label={p.name}
                hint={
                  <span className="flex flex-wrap items-baseline gap-x-2">
                    <span>{PROTOCOL_LABEL[p.protocol]}</span>
                    {p.key_masked && <span className="font-mono whitespace-nowrap">{p.key_masked}</span>}
                    {p.price_multiplier !== 1 && (
                      <span>{t('settings.providers.multiplierTag', { value: p.price_multiplier })}</span>
                    )}
                  </span>
                }
              >
                {p.key_masked || p.protocol === 'fake' ? (
                  <TestBadge provider={p} />
                ) : (
                  <Button size="sm" variant="outline" onClick={() => setDialog({ provider: p, step: 'form' })}>
                    {t('settings.providers.reconnect')}
                  </Button>
                )}
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-xs"
                      aria-label={t('settings.providers.actions', { name: p.name })}
                    >
                      <Ellipsis />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem
                      disabled={!p.key_masked}
                      onSelect={() =>
                        setDialog({
                          provider: p,
                          step: 'test',
                          modelId: models.data?.find((m) => m.provider_id === p.id)?.id,
                        })
                      }
                    >
                      {t('settings.providers.test')}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      disabled={!p.key_masked}
                      onSelect={() => setDialog({ provider: p, step: 'pick' })}
                    >
                      {t('settings.providers.addModels')}
                    </DropdownMenuItem>
                    <DropdownMenuItem onSelect={() => setDialog({ provider: p, step: 'form' })}>
                      {t('settings.providers.edit')}
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem variant="destructive" onSelect={() => setRemoving({ kind: 'provider', item: p })}>
                      {t('settings.providers.remove')}
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </SettingRow>
            ))
          )}
        </SettingGroup>
      )}

      {models.data && (models.data.length > 0 || (providers.data?.length ?? 0) > 0) && (
        <SettingGroup title={t('settings.providers.models')}>
          {models.data.length === 0 && (
            <p className="px-4 py-6 text-center text-[13px] text-ink-muted">{t('settings.providers.noModels')}</p>
          )}
          {models.data.map((m) => {
            const prov = providerOf(m)
            const price = priceSummary(m.price, prov?.price_multiplier ?? 1)
            const isNarrator = narrator === m.id || fake
            return (
              <SettingRow
                key={m.id}
                wide
                icon={Cpu}
                label={m.display_name || m.name}
                hint={
                  <span className="flex flex-wrap gap-x-3 gap-y-0.5 tabular">
                    {prov && <span>{prov.name}</span>}
                    <span>
                      {t('settings.providers.window', {
                        window: formatTokens(m.context_window),
                        output: formatTokens(m.max_output),
                      })}
                    </span>
                    {m.caps.vision && <span>{t('settings.providers.vision')}</span>}
                    {price && <span>{price}</span>}
                  </span>
                }
              >
                {needsKey(prov) && <span className="text-xs text-warn">{t('playSettings.needsKey')}</span>}
                {light === m.id && !fake && (
                  <span
                    className="rounded-md bg-selected px-1.5 py-0.5 text-xs leading-4 text-ink-muted"
                    title={t('settings.providers.lightHint')}
                  >
                    {t('settings.providers.light')}
                  </span>
                )}
                {isNarrator ? (
                  <span className="rounded-md bg-gold-soft px-1.5 py-0.5 text-xs leading-4 text-gold-text">
                    {t('settings.providers.narrator')}
                  </span>
                ) : (
                  <Button
                    variant="ghost"
                    size="xs"
                    disabled={needsKey(prov)}
                    onClick={() => updateSettings.mutate({ models: { narrator: m.id } })}
                  >
                    {t('settings.providers.setNarrator')}
                  </Button>
                )}
                {!fake && (
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon-xs"
                        aria-label={t('settings.providers.actions', { name: m.display_name || m.name })}
                      >
                        <Ellipsis />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem
                        disabled={!prov?.key_masked}
                        onSelect={() => prov && setDialog({ provider: prov, step: 'test', modelId: m.id })}
                      >
                        {t('settings.providers.test')}
                      </DropdownMenuItem>
                      <DropdownMenuItem onSelect={() => setEditing(m)}>{t('settings.providers.edit')}</DropdownMenuItem>
                      <DropdownMenuItem
                        disabled={light !== m.id && needsKey(prov)}
                        onSelect={() => updateSettings.mutate({ models: { light: light === m.id ? '' : m.id } })}
                      >
                        {light === m.id ? t('settings.providers.unsetLight') : t('settings.providers.setLight')}
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem variant="destructive" onSelect={() => setRemoving({ kind: 'model', item: m })}>
                        {t('settings.providers.remove')}
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                )}
              </SettingRow>
            )
          })}
        </SettingGroup>
      )}

      {platform === 'android' && <LocalNetworkSetting />}
      {dialog && (
        <ProviderDialog
          open
          onOpenChange={(o) => !o && setDialog(null)}
          provider={dialog.provider}
          step={dialog.step}
          testModelId={dialog.modelId}
        />
      )}
      {editing && <ModelDialog model={editing} onOpenChange={(o) => !o && setEditing(undefined)} />}
      <AlertDialog open={removing !== null} onOpenChange={(o) => !o && setRemoving(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t('settings.providers.removeTitle', {
                name: removing
                  ? removing.kind === 'provider'
                    ? removing.item.name
                    : removing.item.display_name || removing.item.name
                  : '',
              })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {removing?.kind === 'provider'
                ? t('settings.providers.removeProviderDesc')
                : t('settings.providers.removeModelDesc')}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={confirmRemove}>{t('common.delete')}</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </section>
  )
}

function TestBadge({ provider }: { provider: ProviderView }) {
  const { t } = useTranslation()
  const state = provider.test_ok === undefined ? 'untested' : provider.test_ok ? 'ok' : 'failed'
  return (
    <span
      className={cn(
        'rounded-md px-1.5 py-0.5 text-xs leading-4',
        state === 'ok' && 'bg-ok/10 text-ok',
        state === 'failed' && 'bg-danger/10 text-danger',
        state === 'untested' && 'bg-paper-sunken text-ink-muted',
      )}
    >
      {state === 'ok'
        ? t('settings.providers.testOk')
        : state === 'failed'
          ? t('settings.providers.testFailed')
          : t('settings.providers.untested')}
    </span>
  )
}
