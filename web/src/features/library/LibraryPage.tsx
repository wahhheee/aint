import { ChevronRight, LayoutGrid, List, PackageOpen, PenLine, Plus, Search, X } from 'lucide-react'
import { useDeferredValue, useEffect, useRef, useState } from 'react'
import { useWindowTitle } from '@/platform/navigation'
import { native, platform } from '@/platform/bridge'
import { UpdateNotice } from './UpdateNotice'
import { useTranslation } from 'react-i18next'
import { Link, useNavigate } from 'react-router'
import { toast } from 'sonner'

import { NameDialog } from '@/features/editor/NameDialog'
import { http } from '@/api/client'
import { qk } from '@/api/queries'
import { useQueryClient } from '@tanstack/react-query'
import { useRecentSaves, useSettings, useWorks } from '@/api/queries'
import type { Save, WorkSummary } from '@/api/types'
import { LoadError } from '@/components/common/LoadError'
import { PageHeader, SectionHeading } from '@/components/common/PageHeader'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { formatRelative, saveTitle } from '@/lib/format'

import { pickedFromDrop } from './dropImport'
import { ImportDialog } from './ImportDialog'
import { useFileDrop } from './useFileDrop'
import { useWorkImport } from './useWorkImport'
import { WorkCover } from './WorkCover'

/** 作品网格：列宽固定（auto-fill），作品多少都不改变封面大小。 */
const SHELF_GRID =
  'grid grid-cols-2 gap-x-5 gap-y-7 min-[460px]:grid-cols-[repeat(auto-fill,minmax(136px,1fr))] sm:grid-cols-[repeat(auto-fill,minmax(152px,1fr))] sm:gap-x-7 sm:gap-y-9'

/** 书架（首页）：继续阅读 + 全部作品。把 zip 包或作品文件夹拖到页面任意位置即可导入。 */
export function LibraryPage({ studio = false }: { studio?: boolean }) {
  const { t } = useTranslation()
  const title = t(studio ? 'nav.studio' : 'library.shelf')
  useWindowTitle(title)
  const [filter, setFilter] = useState('')
  const term = useDeferredValue(filter.trim().toLocaleLowerCase())
  const [searching, setSearching] = useState(false)
  const searchRef = useRef<HTMLInputElement>(null)
  const [list, setList] = useState(() => localStorage.getItem('aint.shelfView') === 'list')
  const showList = studio || list
  const search = () => {
    setSearching(true)
    searchRef.current?.focus()
  }
  const hideSearch = () => {
    setSearching(false)
    setFilter('')
  }
  const works = useWorks(studio ? 'studio' : 'shelf')
  const available = works.data
  const searchLabel = t(studio ? 'library.searchDrafts' : 'library.search')
  const filtered = term
    ? available?.filter((w) =>
        [w.title, w.subtitle, ...(w.tags ?? []), ...(w.authors ?? []).map((a) => a.name)]
          .join(' ')
          .toLocaleLowerCase()
          .includes(term),
      )
    : available
  const { data: settings } = useSettings()
  const preferOriginal = settings?.prefer_original_cover !== false
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [creating, setCreating] = useState(false)
  const recent = useRecentSaves()
  const [importing, setImporting] = useState(false)
  useEffect(() => {
    if (platform !== 'windows') return
    const key = (e: KeyboardEvent) => {
      if (
        !e.ctrlKey ||
        e.altKey ||
        e.shiftKey ||
        e.repeat ||
        e.defaultPrevented ||
        document.querySelector('[role="dialog"]')
      )
        return
      if (e.key === 'f') {
        e.preventDefault()
        search()
      } else if (e.key === 'o' || e.key === 'n') {
        e.preventDefault()
        if (e.key === 'o') setImporting(true)
        else setCreating(true)
      }
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [])
  const imp = useWorkImport()
  const dragging = useFileDrop((dt) => {
    if (imp.busy) {
      toast(t('import.busy'))
      return
    }
    imp.startFrom(pickedFromDrop(dt)) // 必须在 drop 事件中同步取出条目
    setImporting(true)
  })

  return (
    <>
      <PageHeader
        title={title}
        actions={
          <>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={searchLabel}
              title={searchLabel}
              aria-expanded={searching}
              onClick={() => (searching ? hideSearch() : search())}
            >
              <Search className="size-[18px]" />
            </Button>
            {!studio && (
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t(list ? 'library.grid' : 'library.list')}
                title={t(list ? 'library.grid' : 'library.list')}
                onClick={() => {
                  localStorage.setItem('aint.shelfView', list ? 'grid' : 'list')
                  setList(!list)
                }}
              >
                {list ? <LayoutGrid className="size-[18px]" /> : <List className="size-5" />}
              </Button>
            )}
            {!studio && (
              <Button className="max-sm:hidden" variant="outline" size="sm" onClick={() => setCreating(true)}>
                <Plus />
                {t('editor.create')}
              </Button>
            )}
            <Button
              className="max-sm:min-h-10"
              size="sm"
              onClick={() => (studio ? setCreating(true) : setImporting(true))}
            >
              {studio ? <Plus /> : <PackageOpen />}
              {t(studio ? 'editor.create' : 'library.import')}
            </Button>
          </>
        }
      />

      {native && !studio && !searching && <UpdateNotice />}
      {searching && (
        <div className="relative mb-5">
          <Search aria-hidden className="absolute top-1/2 left-3 size-4 -translate-y-1/2 text-ink-faint" />
          <Input
            ref={searchRef}
            type="search"
            value={filter}
            autoFocus
            placeholder={t('library.searchHint')}
            aria-label={searchLabel}
            className="px-10 [&::-webkit-search-cancel-button]:hidden"
            onChange={(e) => setFilter(e.currentTarget.value)}
            onKeyDown={(e) => {
              if (e.key === 'Escape' && !e.nativeEvent.isComposing) {
                e.preventDefault()
                hideSearch()
              }
            }}
          />
          <Button
            aria-label={t('common.close')}
            variant="ghost"
            size="icon-sm"
            onClick={hideSearch}
            className="absolute top-1/2 right-0 -translate-y-1/2"
          >
            <X />
          </Button>
        </div>
      )}
      {!studio && !term && recent.data && recent.data.length > 0 && (
        <section aria-labelledby="continue-heading" className="mb-6 sm:mb-9">
          <SectionHeading id="continue-heading">{t('library.continueReading')}</SectionHeading>
          <ul className="no-scrollbar flex snap-x snap-mandatory gap-3 overflow-x-auto sm:grid sm:grid-cols-2 xl:grid-cols-3">
            {recent.data.slice(0, 3).map((s, i) => (
              <li
                key={s.id}
                className={`min-w-0 shrink-0 snap-start max-sm:w-[88%] max-sm:only:w-full ${i === 2 ? 'sm:max-xl:hidden' : ''}`}
              >
                <SaveSlip
                  save={s}
                  image={works.data?.find((w) => w.id === s.work_id)?.cover_url}
                  preferOriginal={preferOriginal}
                />
              </li>
            ))}
          </ul>
        </section>
      )}

      <section aria-labelledby="shelf-heading">
        <SectionHeading id="shelf-heading" count={filtered?.length}>
          {t(studio ? 'library.drafts' : 'library.all')}
        </SectionHeading>

        {works.isPending && <ShelfSkeleton />}
        {works.isError && <LoadError error={works.error} onRetry={() => void works.refetch()} />}
        {available?.length === 0 &&
          (studio ? (
            <EmptyStudio onCreate={() => setCreating(true)} />
          ) : (
            <EmptyShelf onImport={() => setImporting(true)} />
          ))}
        {!!available?.length && !filtered?.length && (
          <div className="py-14 text-center text-sm text-ink-muted">
            <p role="status">{t('library.noResults')}</p>
            <Button variant="link" className="mt-2" onClick={hideSearch}>
              {t('library.showAll')}
            </Button>
          </div>
        )}
        {filtered && filtered.length > 0 && (
          <ul className={showList ? 'divide-y divide-rule' : SHELF_GRID}>
            {filtered.map((w) => (
              <li key={w.id}>
                {showList ? (
                  <WorkRow work={w} studio={studio} preferOriginal={preferOriginal} />
                ) : (
                  <ShelfBook work={w} preferOriginal={preferOriginal} />
                )}
              </li>
            ))}
          </ul>
        )}
      </section>

      {creating && (
        <NameDialog
          label={t('editor.title')}
          onClose={() => setCreating(false)}
          onSubmit={async (title) => {
            const { id } = await http.post<{ id: string }>('/drafts', { title })
            void qc.invalidateQueries({ queryKey: qk.works })
            await navigate('/edit/' + encodeURIComponent(id))
          }}
        />
      )}
      <ImportDialog open={importing} onOpenChange={setImporting} imp={imp} />
      {dragging && <DropOverlay />}
    </>
  )
}

/** 拖着文件经过窗口时的遮罩：整页都是放置区。 */
function DropOverlay() {
  const { t } = useTranslation()
  return (
    <div aria-hidden className="pointer-events-none fixed inset-0 z-[60] bg-paper/80 p-4 backdrop-blur-[2px] sm:p-6">
      <div className="flex size-full flex-col items-center justify-center rounded-2xl border-2 border-dashed border-gold/70 text-center">
        <PackageOpen className="size-8 text-gold" strokeWidth={1.5} />
        <p className="mt-4 title-book text-lg">{t('import.dropTitle')}</p>
        <p className="mt-1 text-[13px] text-ink-muted">{t('import.dropHint')}</p>
      </div>
    </div>
  )
}

/** 书架上的一本书：封面 + 书名 + 一行副标题 + 存档数。 */
function ShelfBook({ work, preferOriginal }: { work: WorkSummary; preferOriginal: boolean }) {
  const originalCover = preferOriginal && !!work.cover_url
  const { t } = useTranslation()
  return (
    <>
      <Link to={`/works/${encodeURIComponent(work.id)}`} className="group block rounded-sm outline-offset-4">
        <WorkCover
          id={work.id}
          title={work.title}
          dev={work.latest?.is_dev}
          image={work.cover_url}
          preferOriginal={preferOriginal}
          className={
            originalCover
              ? undefined
              : 'transition-[translate,box-shadow] duration-300 ease-out group-hover:-translate-y-1 group-hover:shadow-lift'
          }
        />
        <p className="mt-4 truncate font-serif text-[15px] leading-6 font-semibold tracking-[0.04em] text-ink">
          {work.title}
        </p>
        <p className="truncate text-xs leading-5 text-ink-muted">{work.subtitle || ' '}</p>
        <p className="mt-1 text-xs leading-5 text-ink-faint">
          {t('library.saveCount', { count: work.save_count })}
          {originalCover && work.latest?.is_dev && <span className="ml-2">{t('library.dev')}</span>}
        </p>
      </Link>
      {work.has_draft && (
        <Link className="text-xs text-gold-text hover:underline" to={'/edit/' + encodeURIComponent(work.id)}>
          {t('editor.resume')}
        </Link>
      )}
    </>
  )
}

/** 继续阅读：一册微缩封面 + 存档名 + 回合与时间，点击直接回到阅读页。 */
function SaveSlip({ save, image, preferOriginal }: { save: Save; image?: string; preferOriginal: boolean }) {
  const { t } = useTranslation()
  return (
    <Link
      to={`/play/${save.id}`}
      className="group flex h-full items-stretch gap-4 rounded-xl border border-rule bg-paper-raised p-3 pr-4 transition-colors hover:border-rule-strong hover:bg-hover"
    >
      <WorkCover
        id={save.work_id}
        title={save.work_title}
        image={image}
        preferOriginal={preferOriginal}
        compact
        className="w-12 shrink-0"
      />
      <span className="flex min-w-0 flex-1 flex-col justify-between">
        <span className="min-w-0">
          <span className="block truncate text-xs leading-5 text-ink-faint">{save.work_title}</span>
          <span className="block truncate font-serif text-[15px] leading-6 font-semibold text-ink">
            {saveTitle(save)}
          </span>
        </span>
        <span className="flex items-center justify-between gap-3 text-xs leading-5 text-ink-muted">
          <span className="tabular">{t('library.turnNo', { n: save.turn_count })}</span>
          <span className="truncate">{formatRelative(save.last_played_at)}</span>
        </span>
      </span>
    </Link>
  )
}

function ShelfSkeleton() {
  return (
    <div className={SHELF_GRID}>
      {Array.from({ length: 4 }, (_, i) => (
        <div key={i}>
          <Skeleton className="aspect-[5/7] w-full rounded-sm" />
          <Skeleton className="mt-4 h-4 w-2/3" />
          <Skeleton className="mt-2 h-3 w-1/2" />
        </div>
      ))}
    </div>
  )
}

function EmptyShelf({ onImport }: { onImport: () => void }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col items-center rounded-2xl border border-dashed border-rule-strong px-6 py-20 text-center">
      <div
        aria-hidden
        className="mb-6 h-24 w-[68px] rounded-[2px_4px_4px_2px] border border-dashed border-ink-faint/60"
      />
      <p className="title-book text-lg">{t('library.emptyTitle')}</p>
      <p className="mt-2 max-w-sm text-ink-muted">{t('library.emptyBody')}</p>
      <Button className="mt-6" onClick={onImport}>
        <Plus />
        {t('library.import')}
      </Button>
    </div>
  )
}

function EmptyStudio({ onCreate }: { onCreate: () => void }) {
  const { t } = useTranslation()
  return (
    <div className="flex flex-col items-center px-5 py-14 text-center">
      <PenLine className="mb-5 size-8 text-gold" strokeWidth={1.4} />
      <p className="title-book text-lg">{t('library.noDrafts')}</p>
      <p className="mt-2 max-w-xs text-sm leading-6 text-ink-muted">{t('library.draftHint')}</p>
      <Button variant="outline" className="mt-5" onClick={onCreate}>
        <Plus />
        {t('editor.create')}
      </Button>
    </div>
  )
}

function WorkRow({ work, studio, preferOriginal }: { work: WorkSummary; studio: boolean; preferOriginal: boolean }) {
  const { t } = useTranslation()
  const id = encodeURIComponent(work.id)
  return (
    <div className="flex items-center gap-2">
      <Link
        to={studio ? '/edit/' + id : '/works/' + id}
        className="group flex min-w-0 flex-1 items-center gap-4 rounded-lg py-3 outline-offset-2"
      >
        <WorkCover
          id={work.id}
          title={work.title}
          image={work.cover_url}
          preferOriginal={preferOriginal}
          compact
          className="w-11 shrink-0"
        />
        <span className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="truncate font-medium group-hover:text-gold-text">{work.title}</span>
          <span className="truncate text-[13px] text-ink-muted">
            {studio
              ? work.latest
                ? t('editor.resume')
                : t('editor.draft')
              : work.subtitle ||
                work.authors?.map((a) => a.name).join(' · ') ||
                t('library.saveCount', { count: work.save_count })}
          </span>
        </span>
        {studio ? <PenLine className="size-4 text-gold-text" /> : <ChevronRight className="size-4 text-ink-faint" />}
      </Link>
      {studio && (
        <Button asChild variant="ghost" size="icon">
          <Link aria-label={t('library.details', { title: work.title })} to={'/works/' + id}>
            <ChevronRight />
          </Link>
        </Button>
      )}
    </div>
  )
}
