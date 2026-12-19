import { ArrowLeft, ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { useWindowTitle } from '@/platform/navigation'
import { platform } from '@/platform/bridge'
import { useTranslation } from 'react-i18next'
import { Link, useParams } from 'react-router'

import { useSettings, useWork, useWorkSaves } from '@/api/queries'
import type { WorkDetail } from '@/api/types'
import { LoadError } from '@/components/common/LoadError'
import { SafeHTML } from '@/components/common/SafeHTML'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { WorkCover } from '@/features/library/WorkCover'
import { NewGameDialog } from '@/features/save/NewGameDialog'
import { VersionList } from './VersionList'

import { ReportList } from './ReportList'
import { SaveList } from './SaveList'

/**
 * 作品详情：简介、存档、版本、校验。
 *
 *   书架 › 倒悬的街角                              ← 与其他页面的标题同一行
 *   ┌──────┐  倒悬的街角
 *   │ 封面 │  副标题
 *   │      │  简述
 *   │      │  作者 / 版本 / 许可 / 分级
 *   └──────┘  标签 · [开始新故事] [继续]
 *   简介  存档 3  版本  校验
 */
export function WorkDetailPage() {
  const { workId = '' } = useParams()
  const { t } = useTranslation()
  const work = useWork(workId)
  useWindowTitle(work.data?.title)
  const { data: settings } = useSettings()
  const saves = useWorkSaves(workId)
  const [starting, setStarting] = useState(false)

  if (work.isError) {
    return (
      <>
        <Breadcrumb />
        <LoadError error={work.error} onRetry={() => void work.refetch()} />
      </>
    )
  }
  if (!work.data) return <DetailSkeleton />
  const w = work.data
  const originalCover = !!w.cover_url && settings?.prefer_original_cover !== false
  const lastSave = saves.data?.[0]

  return (
    <div>
      <Breadcrumb title={w.title} draftOnly={!w.latest} />

      <div className="grid grid-cols-[30%_minmax(0,1fr)] gap-x-5 gap-y-5 sm:grid-cols-[176px_minmax(0,1fr)] sm:gap-x-8 md:grid-cols-[208px_minmax(0,1fr)] md:gap-x-12">
        <WorkCover
          id={w.id}
          title={w.title}
          dev={w.latest?.is_dev}
          image={w.cover_url}
          preferOriginal={originalCover}
          className="w-full sm:row-span-3"
        />
        <div className="min-w-0 self-center [overflow-wrap:anywhere] sm:self-start">
          <h1 className="title-book text-[24px] leading-[1.35] sm:text-[32px] md:text-[36px]">{w.title}</h1>
          {w.subtitle && (
            <p className="mt-2 font-serif text-sm leading-6 text-ink-muted sm:text-base sm:leading-7">{w.subtitle}</p>
          )}
        </div>
        <div className="col-span-full min-w-0 sm:col-start-2">
          {w.description && <p className="max-w-[60ch] text-[15px] leading-7 text-ink">{w.description}</p>}
          {w.latest ? (
            <Meta work={w} showDev={originalCover && w.latest.is_dev} />
          ) : (
            <p className="mt-4 text-sm text-ink-muted">{t('editor.noVersionHint')}</p>
          )}
          {w.tags.length > 0 && (
            <ul className="mt-5 flex flex-wrap gap-1.5">
              {w.tags.map((tag) => (
                <li key={tag} className="rounded-md border border-rule px-2 py-0.5 text-xs leading-5 text-ink-muted">
                  {tag}
                </li>
              ))}
            </ul>
          )}
          {w.latest && w.requires.vision !== 'none' && (
            <p className="mt-4 text-xs text-warn">{t(`work.vision.${w.requires.vision}`)}</p>
          )}
        </div>
        <div className="col-span-full row-start-2 flex flex-wrap gap-2 max-sm:[&>*]:min-h-11 max-sm:[&>*]:flex-auto sm:col-start-2 sm:row-start-auto sm:mt-3 sm:gap-3">
          {lastSave && (
            <Button asChild size="lg" className="max-sm:w-full">
              <Link to={`/play/${lastSave.id}`}>{t('work.resumeLast')}</Link>
            </Button>
          )}
          {w.latest && (
            <Button size="lg" variant={lastSave ? 'outline' : 'default'} onClick={() => setStarting(true)}>
              {t('work.startNew')}
            </Button>
          )}
          <Button asChild variant="outline" size="lg">
            <Link to={'/edit/' + encodeURIComponent(w.id)}>{t('editor.edit')}</Link>
          </Button>
        </div>
      </div>

      <Tabs
        defaultValue={saves.data?.length ? 'saves' : 'about'}
        className="mt-7 gap-0 sm:mt-12"
        key={saves.data ? 'ready' : 'loading'}
      >
        <TabsList variant="line" className="w-full justify-start">
          <TabsTrigger value="about">{t('work.tabs.about')}</TabsTrigger>
          <TabsTrigger value="saves">
            {t('work.tabs.saves')}
            {saves.data && <span className="text-xs font-normal text-ink-faint tabular">{saves.data.length}</span>}
          </TabsTrigger>
          <TabsTrigger value="versions">{t('work.tabs.versions')}</TabsTrigger>
          <TabsTrigger value="report">
            {t('work.tabs.report')}
            {w.report.issues.length > 0 && (
              <span className="text-xs font-normal text-warn tabular">{w.report.issues.length}</span>
            )}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="about" className="pt-8">
          {w.readme_html ? (
            <SafeHTML html={w.readme_html} className="max-w-[68ch]" />
          ) : (
            <p className="text-ink-muted">{t('work.noReadme')}</p>
          )}
        </TabsContent>
        <TabsContent value="saves" className="pt-4">
          <SaveList workId={w.id} saves={saves.data} onStart={w.latest ? () => setStarting(true) : undefined} />
        </TabsContent>
        <TabsContent value="versions" className="pt-4">
          <VersionList work={w} />
        </TabsContent>
        <TabsContent value="report" className="pt-6">
          <ReportList issues={w.report.issues} />
        </TabsContent>
      </Tabs>

      {w.latest && <NewGameDialog work={w} open={starting} onOpenChange={setStarting} />}
    </div>
  )
}

function Breadcrumb({ title, draftOnly }: { title?: string; draftOnly?: boolean }) {
  const { t } = useTranslation()
  if (platform === 'windows') return null
  return (
    <nav aria-label={t('nav.location')} className="mb-4 flex h-11 items-center gap-1.5 text-sm sm:mb-8 sm:text-[13px]">
      <Link
        to={draftOnly ? '/studio' : '/'}
        className="-ml-3 flex h-full items-center gap-2 rounded-lg px-3 text-ink-muted transition-colors hover:bg-hover hover:text-ink sm:mr-[-0.75rem]"
      >
        <ArrowLeft size={19} className="sm:hidden" />
        {t(draftOnly ? 'nav.studio' : 'nav.library')}
      </Link>
      {title && (
        <>
          <ChevronRight aria-hidden className="hidden size-3.5 text-ink-faint sm:block" />
          <span className="hidden truncate text-ink sm:block" aria-current="page">
            {title}
          </span>
        </>
      )}
    </nav>
  )
}

/** 作者、版本、许可、分级：小号标签在上、值在下，等宽排成一行。 */
function Meta({ work, showDev }: { work: WorkDetail; showDev: boolean }) {
  const { t } = useTranslation()
  const items: [string, string][] = []
  if (work.authors.length) items.push([t('work.by'), work.authors.map((a) => a.name).join('、')])
  if (work.latest)
    items.push([t('work.version'), showDev ? `${work.latest.version} · ${t('library.dev')}` : work.latest.version])
  if (work.license) items.push([t('work.license'), work.license])
  if (work.content_rating) items.push([t('work.ratingLabel'), t(`work.rating.${work.content_rating}`)])
  return (
    <dl className="mt-5 flex flex-wrap gap-x-6 gap-y-3 sm:gap-x-10">
      {items.map(([k, v]) => (
        <div key={k} className="min-w-0">
          <dt className="text-xs leading-5 text-ink-faint">{k}</dt>
          <dd className="mt-0.5 text-[13px] leading-5 text-ink">{v}</dd>
        </div>
      ))}
    </dl>
  )
}

function DetailSkeleton() {
  return (
    <div>
      {platform !== 'windows' && <div className="mb-10 h-10" />}
      <div className="grid gap-8 sm:grid-cols-[176px_minmax(0,1fr)] md:grid-cols-[208px_minmax(0,1fr)] md:gap-12">
        <Skeleton className="aspect-[5/7] w-40 rounded-sm sm:w-full" />
        <div className="space-y-4">
          <Skeleton className="h-10 w-1/2" />
          <Skeleton className="h-5 w-2/3" />
          <Skeleton className="h-20 w-full" />
        </div>
      </div>
    </div>
  )
}
