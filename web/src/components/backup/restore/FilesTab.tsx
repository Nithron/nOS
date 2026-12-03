/**
 * Picking files and folders in a snapshot (pre-v1 F-10): a breadcrumb path,
 * a filter, the folder's rows in a box that scrolls inside, the picks, and
 * where they go.
 */
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { ChevronRightIcon, FailedIcon, FileIcon, FolderIcon, WarningIcon } from '@/components/icons'
import { Button } from '@/components/ui/button'
import { backupApi } from '@/api/backup'
import type { Snapshot } from '@/api/backup.types'
import { formatBytes } from '@/lib/format'
import { formatDateTime } from '@/lib/datetime'
import {
  addPick,
  coveringPick,
  inertWhen,
  joinPath,
  removePick,
  restoreFolderName,
  sortEntries,
} from './restoreModel'

const PAGE = 500
const MAX_ENTRIES = 5000

interface FilesTabProps {
  snapshot: Snapshot
  shareName: string
  picks: Set<string>
  setPicks: (p: Set<string>) => void
  /** Restoring: everything is inert. */
  busy: boolean
}

export function FilesTab({ snapshot, shareName, picks, setPicks, busy }: FilesTabProps) {
  const [folder, setFolder] = useState<string[]>([])
  const [filter, setFilter] = useState('')
  const [shown, setShown] = useState(PAGE)
  const [slow, setSlow] = useState(false)
  const path = folder.join('/')
  const q = useQuery({
    queryKey: ['snapshot-files', snapshot.id, path],
    queryFn: () => backupApi.snapshots.files(snapshot.id, path),
    placeholderData: keepPreviousData,
    retry: false,
  })
  const stale = q.isPlaceholderData || q.isFetching
  // After about 400 ms, one line replaces the old rows.
  useEffect(() => {
    setSlow(false)
    if (!stale) return
    const t = setTimeout(() => setSlow(true), 400)
    return () => clearTimeout(t)
  }, [stale, path])

  const entries = useMemo(() => sortEntries(q.data?.entries ?? []), [q.data])
  const filtered = useMemo(() => {
    const f = filter.trim().toLowerCase()
    return f ? entries.filter((e) => e.name.toLowerCase().includes(f)) : entries
  }, [entries, filter])
  const rows = filtered.slice(0, shown)
  const covering = path ? coveringPick(picks, path) : undefined

  const open = (next: string[]) => {
    setFolder(next)
    setFilter('')
    setShown(PAGE)
  }

  // After a folder loads: focus on its first row, and say what it holds.
  const listRef = useRef<HTMLUListElement>(null)
  const [announce, setAnnounce] = useState('')
  const loadedFor = useRef<string | null>(null)
  useEffect(() => {
    if (q.isFetching || !q.data || loadedFor.current === path) return
    const first = loadedFor.current !== null
    loadedFor.current = path
    const n = q.data.entries.length
    setAnnounce(
      `${folder.length ? folder[folder.length - 1] : shareName}, ${n} ${n === 1 ? 'entry' : 'entries'}`,
    )
    if (first) listRef.current?.querySelector<HTMLElement>('input, button')?.focus()
  }, [q.isFetching, q.data, path, folder, shareName])

  // The path line keeps its end in view.
  const crumbs = useRef<HTMLElement>(null)
  useLayoutEffect(() => {
    if (crumbs.current) crumbs.current.scrollLeft = crumbs.current.scrollWidth
  }, [path])

  const selectable = covering ? [] : rows
  const pickedHere = selectable.filter((e) => picks.has(joinPath(folder, e.name))).length
  const allRef = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (allRef.current)
      allRef.current.indeterminate = pickedHere > 0 && pickedHere < selectable.length
  }, [pickedHere, selectable.length])
  const pickAll = (on: boolean) => {
    let next: Set<string> = new Set(picks)
    for (const e of selectable) {
      const p = joinPath(folder, e.name)
      next = on ? addPick(next, p) : removePick(next, p)
    }
    setPicks(next)
  }

  return (
    <div className="space-y-3" {...inertWhen(busy)}>
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <nav
          ref={crumbs}
          aria-label="Folder"
          className="min-w-0 overflow-x-auto whitespace-nowrap text-sm"
        >
          <ol className="inline-flex items-center gap-1">
            {[shareName, ...folder].map((name, i) => {
              const current = i === folder.length
              return (
                <li key={i} className="inline-flex items-center gap-1">
                  {i > 0 && <span className="text-muted-foreground">/</span>}
                  {current ? (
                    <span aria-current="page" className="font-medium">
                      {name}
                    </span>
                  ) : (
                    <button
                      type="button"
                      className="underline decoration-ink-2 underline-offset-4 hover:decoration-ink"
                      onClick={() => open(folder.slice(0, i))}
                    >
                      {name}
                    </button>
                  )}
                </li>
              )
            })}
          </ol>
        </nav>
        <input
          type="search"
          className="field h-9 w-full sm:w-56"
          placeholder="Filter this folder"
          aria-label="Filter this folder"
          value={filter}
          onChange={(e) => {
            setFilter(e.target.value)
            setShown(PAGE)
          }}
        />
      </div>

      <p className="sr-only" aria-live="polite">
        {announce}
      </p>

      {covering && (
        <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
          <span>The whole folder is picked.</span>
          <button
            type="button"
            className="btn btn-line"
            onClick={() => setPicks(removePick(picks, covering))}
          >
            Unpick the folder
          </button>
        </div>
      )}

      <div
        className="h-[min(420px,45vh)] overflow-y-auto border-y border-hairline"
        aria-busy={stale}
      >
        {q.isError && !q.data ? (
          <FolderError
            message={q.error instanceof Error ? q.error.message : ''}
            onRetry={() => q.refetch()}
          />
        ) : (stale && slow) || (!q.data && q.isLoading) ? (
          <p className="p-4 text-sm text-muted-foreground">Reading the folder.</p>
        ) : q.isError ? (
          <FolderError
            message={q.error instanceof Error ? q.error.message : ''}
            onRetry={() => q.refetch()}
          />
        ) : entries.length === 0 ? (
          <p className="p-4 text-sm text-muted-foreground">This folder is empty.</p>
        ) : (
          <ul ref={listRef} className={`divide-y divide-hairline ${stale ? 'opacity-50' : ''}`}>
            <li className="flex items-center gap-3 px-2 py-1.5 text-xs text-muted-foreground sm:grid sm:grid-cols-[2rem_1fr_6.5rem_13.5rem] sm:py-2">
              <input
                ref={allRef}
                id="pick-all"
                type="checkbox"
                aria-label="Pick all listed"
                disabled={!!covering || selectable.length === 0}
                checked={!!covering || (selectable.length > 0 && pickedHere === selectable.length)}
                onChange={(e) => pickAll(e.target.checked)}
                className="h-4 w-4"
              />
              <label htmlFor="pick-all" className="sm:hidden">
                Pick all
              </label>
              <span className="hidden sm:block">Name</span>
              <span className="hidden text-right sm:block">Size</span>
              <span className="hidden sm:block">Modified</span>
            </li>
            {rows.map((e) => {
              const p = joinPath(folder, e.name)
              const id = `pick-${p}`
              const checked = !!covering || picks.has(p)
              const toggle = (on: boolean) =>
                setPicks(on ? addPick(picks, p) : removePick(picks, p))
              const meta = (
                <>
                  <span
                    className={`font-mono text-sm tabular-nums sm:text-right ${e.dir ? 'hidden sm:block' : ''}`}
                  >
                    {e.dir ? '' : formatBytes(e.size)}
                  </span>
                  <span className="whitespace-nowrap font-mono text-sm tabular-nums">
                    {formatDateTime(e.mtime)}
                  </span>
                </>
              )
              return (
                <li
                  key={e.name}
                  className="grid grid-cols-[2.75rem_1fr] items-center gap-x-3 px-2 py-1 sm:grid-cols-[2rem_1fr_6.5rem_13.5rem]"
                >
                  <input
                    id={id}
                    type="checkbox"
                    aria-label={e.name}
                    className="h-5 w-5 justify-self-center sm:h-4 sm:w-4"
                    checked={checked}
                    disabled={!!covering}
                    onChange={(ev) => toggle(ev.target.checked)}
                  />
                  <div className="min-w-0 py-2 sm:py-1">
                    {e.dir && !e.link ? (
                      <button
                        type="button"
                        className="flex min-h-[44px] w-full min-w-0 items-center gap-2 text-left sm:min-h-[24px]"
                        onClick={() => open([...folder, e.name])}
                        aria-label={`Open ${e.name}`}
                      >
                        <FolderIcon className="h-4 w-4 shrink-0 text-ink" />
                        <span className="truncate">{e.name}</span>
                        <ChevronRightIcon className="ml-auto h-4 w-4 shrink-0 text-muted-foreground sm:ml-0" />
                      </button>
                    ) : (
                      <label
                        htmlFor={id}
                        className="flex min-h-[44px] min-w-0 cursor-pointer items-center gap-2 sm:min-h-[24px]"
                      >
                        <FileIcon className="h-4 w-4 shrink-0 text-ink" />
                        <span className="truncate">{e.name}</span>
                        {e.link && (
                          <span className="shrink-0 font-mono text-xs text-muted-foreground">
                            link
                          </span>
                        )}
                      </label>
                    )}
                    <div className="mt-0.5 flex gap-4 text-xs text-muted-foreground sm:hidden">
                      {meta}
                    </div>
                  </div>
                  <span className="hidden sm:contents">{meta}</span>
                </li>
              )
            })}
            {filtered.length > shown && (
              <li className="p-2">
                <button
                  type="button"
                  className="btn btn-line"
                  onClick={() => setShown(shown + PAGE)}
                >
                  Show 500 more
                </button>
              </li>
            )}
            {q.data?.truncated && (
              <li className="flex items-start gap-2 p-3 text-sm">
                <WarningIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-warning" />
                <span>
                  This folder holds more than 5,000 entries. The first{' '}
                  {MAX_ENTRIES.toLocaleString()} are shown.
                  {folder.length > 0 &&
                    ' To restore one that is not shown, go up one level and pick the whole folder.'}
                </span>
              </li>
            )}
          </ul>
        )}
      </div>

      <PickedLine picks={picks} setPicks={setPicks} />

      <div className="space-y-1 text-sm">
        <p>They go into a new folder at the top of the share:</p>
        <FolderName name={restoreFolderName(snapshot.path)} />
        <p>Nothing in the share is overwritten.</p>
      </div>
    </div>
  )
}

function FolderError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div role="alert" className="flex items-start justify-between gap-4 p-4">
      <div className="flex items-start gap-2">
        <FailedIcon className="mt-0.5 h-4 w-4 shrink-0 text-status-failed" />
        <div>
          <p>This folder could not be read.</p>
          {message && <p className="mt-1 font-mono text-sm text-muted-foreground">{message}</p>}
        </div>
      </div>
      <button type="button" className="btn btn-line" onClick={onRetry}>
        Try again
      </button>
    </div>
  )
}

function PickedLine({
  picks,
  setPicks,
}: {
  picks: Set<string>
  setPicks: (p: Set<string>) => void
}) {
  const list = [...picks].sort()
  return (
    <div aria-live="polite" className="text-sm">
      {list.length === 0 ? (
        <p className="text-muted-foreground">Nothing picked yet.</p>
      ) : (
        <div className="relative">
          <details className="group w-full">
            <summary className="flex h-8 cursor-pointer list-none items-center gap-1 pr-20 [&::-webkit-details-marker]:hidden">
              <ChevronRightIcon className="h-4 w-4 shrink-0 transition-transform group-open:rotate-90" />
              {list.length} picked
            </summary>
            {/* Five rows of about 32 px before it scrolls. */}
            <ul className="mt-1 max-h-40 overflow-y-auto">
              {list.map((p) => (
                <li key={p} className="flex h-8 items-center justify-between gap-2">
                  <span className="min-w-0 truncate font-mono">{p}</span>
                  <Button
                    variant="ghost"
                    size="sm"
                    className="h-7 shrink-0"
                    onClick={() => setPicks(removePick(picks, p))}
                  >
                    Remove
                  </Button>
                </li>
              ))}
            </ul>
          </details>
          <Button
            variant="ghost"
            size="sm"
            className="absolute right-0 top-0 h-8"
            onClick={() => setPicks(new Set())}
          >
            Clear
          </Button>
        </div>
      )}
    </div>
  )
}

/** A folder name that breaks only at its spaces ("...2026-12-03" / "18-00-00 UTC"); a copy gives the true name. */
export function FolderName({ name }: { name: string }) {
  const parts = name.split(' ')
  return (
    <p className="font-mono">
      {parts.map((part, i) => (
        <span key={i}>
          <span className="whitespace-nowrap">{part}</span>
          {i < parts.length - 1 ? ' ' : ''}
        </span>
      ))}
    </p>
  )
}
