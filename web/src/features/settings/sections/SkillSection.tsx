import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Check,
  CircleAlert,
  CloudDownload,
  Copy,
  Folder,
  Globe,
  LoaderCircle,
  Plus,
  RefreshCw,
  RotateCw,
} from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { errorMessage } from '@/api/errors'
import { confirmAction } from '@/components/common/confirm'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { hostAction } from '@/platform/bridge'

import { SectionTitle, SettingGroup, SettingRow } from './SettingRow'

const commands = {
  claude: '/aint-work',
  codex: '$aint-work',
  opencode: '@aint-work',
  pi: '/skill:aint-work',
  deepseek: '/aint-work',
  global: '',
}
type Target = {
  id: keyof typeof commands
  path: string
  state: 'absent' | 'installed' | 'modified' | 'manual' | 'blocked'
  different: boolean
  issue?: string
}
type Status = { bundled: boolean; targets: Target[]; issue?: string }
type Operation = 'install' | 'refresh' | 'uninstall'
type Change = { target: Target; operation: Operation; gitHub: boolean }
type Result = { source: 'bundle' | 'github' | ''; backup?: string }
const key = ['workSkill'] as const

async function change({ target, operation, gitHub }: Change) {
  const value = JSON.stringify({ id: target.id, state: target.state, operation, gitHub })
  return JSON.parse(await hostAction('skillChange', value)) as Result
}

export function SkillSection() {
  const { t } = useTranslation()
  const client = useQueryClient()
  const [latest, setLatest] = useState(false)
  const status = useQuery({
    queryKey: key,
    queryFn: async () => JSON.parse(await hostAction('skillStatus')) as Status,
    retry: false,
    refetchOnWindowFocus: true,
  })
  const action = useMutation({
    mutationKey: key,
    mutationFn: change,
    onSuccess: ({ source, backup }, { target, operation }) => {
      const name = t(`settings.skill.names.${target.id}`)
      toast.success(
        operation === 'uninstall'
          ? t('settings.skill.removed', { name })
          : t('settings.skill.done', {
              name,
              operation: t(`settings.skill.${operation}`),
              source: source === 'github' ? 'GitHub' : t('settings.skill.local'),
            }),
        backup ? { description: `${t('settings.skill.backup')} ${backup}` } : undefined,
      )
    },
    onError: (error) => toast.error(errorMessage(error)),
    onSettled: () => client.invalidateQueries({ queryKey: key }),
  })
  const gitHub = latest || !status.data?.bundled
  const busy = action.isPending || status.isFetching

  async function run(target: Target, operation: Operation) {
    const name = t(`settings.skill.names.${target.id}`)
    if (target.state === 'manual' || target.state === 'modified') {
      const message = t('settings.skill.preserve', { name, operation: t(`settings.skill.${operation}`) })
      if (!(await confirmAction(message))) return
    } else if (operation === 'uninstall' && !(await confirmAction(t('settings.skill.confirmUninstall', { name })))) {
      return
    }
    action.mutate({ target, operation, gitHub })
  }

  async function copy(command: string) {
    try {
      await navigator.clipboard.writeText(command)
      toast(t('common.copied'))
    } catch {
      toast.error(t('common.copyFailed'))
    }
  }

  return (
    <section>
      <SectionTitle description={t('settings.skill.intro')}>{t('settings.sections.skill')}</SectionTitle>
      {status.data && (
        <SettingGroup title={t('settings.skill.source')}>
          <SettingRow
            icon={CloudDownload}
            label={t('settings.skill.latest')}
            hint={
              status.data.bundled
                ? t('settings.skill.bundled')
                : [status.data.issue, t('settings.skill.missing')].filter(Boolean).join(' ')
            }
          >
            <Switch
              aria-label={t('settings.skill.latest')}
              checked={gitHub}
              disabled={!status.data.bundled || busy}
              onCheckedChange={setLatest}
            />
          </SettingRow>
        </SettingGroup>
      )}
      <SettingGroup
        title={t('settings.skill.targets')}
        description={t('settings.skill.shared')}
        action={
          <Button variant="outline" size="xs" disabled={busy} onClick={() => void status.refetch()}>
            <RefreshCw className={status.isFetching ? 'motion-safe:animate-spin' : ''} />
            {t('settings.skill.detect')}
          </Button>
        }
      >
        {status.isPending && (
          <p role="status" className="p-4 text-sm text-ink-muted">
            {t('common.loading')}
          </p>
        )}
        {status.isError && (
          <p role="alert" className="p-4 text-sm text-warn">
            {errorMessage(status.error)}
          </p>
        )}
        {status.data?.targets.map((target) => {
          const { id, path, state, issue } = target
          const name = t(`settings.skill.names.${id}`)
          const command = commands[id]
          const installed = state !== 'absent' && state !== 'blocked'
          const pending = action.isPending && action.variables.target.id === id ? action.variables.operation : null
          const operation = installed ? 'refresh' : 'install'
          return (
            <SettingRow
              key={id}
              wide
              icon={issue ? CircleAlert : installed ? Check : id === 'global' ? Globe : Folder}
              label={
                <span className="flex flex-wrap items-baseline gap-x-2">
                  {name}
                  {installed && (
                    <span className={state === 'installed' ? 'text-xs text-gold' : 'text-xs text-warn'}>
                      {t(`settings.skill.states.${target.different ? 'different' : state}`)}
                    </span>
                  )}
                  {command && (
                    <button
                      className="inline-flex items-center gap-1 font-mono text-xs text-ink-muted hover:text-ink hover:underline"
                      title={t('settings.skill.copy', { command })}
                      aria-label={t('settings.skill.copy', { command })}
                      onClick={() => void copy(command)}
                    >
                      {command} <Copy size={12} />
                    </button>
                  )}
                </span>
              }
              hint={
                <>
                  <span className="font-mono break-all select-text">{path}</span>
                  {issue && <span className="block text-warn">{issue}</span>}
                </>
              }
            >
              {state !== 'blocked' && (
                <Button
                  variant="outline"
                  size="sm"
                  disabled={busy}
                  aria-label={t('settings.skill.action', { operation: t(`settings.skill.${operation}`), name })}
                  onClick={() => void run(target, operation)}
                >
                  {pending === operation ? (
                    <LoaderCircle className="motion-safe:animate-spin" />
                  ) : installed ? (
                    <RotateCw />
                  ) : (
                    <Plus />
                  )}
                  {t(`settings.skill.${operation}`)}
                </Button>
              )}
              {installed && (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={busy}
                  aria-label={t('settings.skill.action', { operation: t('settings.skill.uninstall'), name })}
                  onClick={() => void run(target, 'uninstall')}
                >
                  {pending === 'uninstall' && <LoaderCircle className="motion-safe:animate-spin" />}
                  {t('settings.skill.uninstall')}
                </Button>
              )}
            </SettingRow>
          )
        })}
      </SettingGroup>
      {action.data?.backup && (
        <p role="status" className="text-sm text-ink-muted">
          {t('settings.skill.backup')} <span className="font-mono break-all select-text">{action.data.backup}</span>
        </p>
      )}
    </section>
  )
}
