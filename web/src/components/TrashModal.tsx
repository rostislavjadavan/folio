import { useEffect, useMemo, useRef, useState } from 'react'
import { Loader2, RotateCcw, Search, Trash2 } from 'lucide-react'
import { api, type DocumentDetail, type TrashItem } from '@/api/client'
import { Dialog } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { DocumentIcon } from '@/components/DocumentIcon'

interface TrashModalProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  workspaceId: string
  workspaceName: string
  onChanged: (remainingCount: number, restoredDoc?: DocumentDetail) => void
}

function formatDaysLeft(expiresAt: string): string {
  const ms = Date.parse(expiresAt) - Date.now()
  if (Number.isNaN(ms)) return ''
  const days = Math.ceil(ms / (24 * 60 * 60 * 1000))
  if (days <= 0) return 'Expires today'
  if (days === 1) return '1 day left'
  return `${days} days left`
}

export function TrashModal({
  open,
  onOpenChange,
  workspaceId,
  workspaceName,
  onChanged,
}: TrashModalProps) {
  const [items, setItems] = useState<TrashItem[]>([])
  const [loading, setLoading] = useState(false)
  const [busyId, setBusyId] = useState<string | null>(null)
  const [emptying, setEmptying] = useState(false)
  const [confirmEmpty, setConfirmEmpty] = useState(false)
  const [query, setQuery] = useState('')
  const [error, setError] = useState<string | null>(null)
  const inputRef = useRef<HTMLInputElement>(null)

  const refresh = async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await api.trash.list(workspaceId)
      setItems(res.documents)
      onChanged(res.documents.length)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load Trash')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    if (!open) return
    setQuery('')
    setConfirmEmpty(false)
    setError(null)
    void refresh()
    window.setTimeout(() => inputRef.current?.focus(), 0)
  }, [open, workspaceId])

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase()
    if (!q) return items
    return items.filter((item) => item.title.toLowerCase().includes(q))
  }, [items, query])

  const handleRestore = async (item: TrashItem) => {
    setBusyId(item.id)
    setError(null)
    try {
      const restored = await api.trash.restore(workspaceId, item.id)
      const res = await api.trash.list(workspaceId)
      setItems(res.documents)
      onChanged(res.documents.length, restored)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to restore page')
    } finally {
      setBusyId(null)
    }
  }

  const handlePermanentDelete = async (item: TrashItem) => {
    setBusyId(item.id)
    setError(null)
    try {
      await api.trash.permanentDelete(workspaceId, item.id)
      const res = await api.trash.list(workspaceId)
      setItems(res.documents)
      onChanged(res.documents.length)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to permanently delete page')
    } finally {
      setBusyId(null)
    }
  }

  const handleEmptyTrash = async () => {
    setEmptying(true)
    setError(null)
    try {
      await api.trash.empty(workspaceId)
      setItems([])
      setConfirmEmpty(false)
      onChanged(0)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to empty Trash')
    } finally {
      setEmptying(false)
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title={`Trash — ${workspaceName}`}
      description="Pages in Trash are automatically permanently deleted after 30 days."
      className="max-w-lg"
    >
      <div className="space-y-3">
        {/* Filter + Empty Trash bar */}
        <div className="flex items-center gap-2">
          <div className="flex flex-1 items-center gap-2 rounded-md border bg-background px-2.5 py-1.5">
            <Search className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
            <input
              ref={inputRef}
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Filter pages in Trash…"
              aria-label="Filter pages in Trash"
              className="min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-muted-foreground"
            />
          </div>

          {items.length > 0 && !confirmEmpty && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={emptying || loading}
              onClick={() => setConfirmEmpty(true)}
              className="shrink-0 border-destructive/30 text-destructive hover:bg-destructive/10 hover:text-destructive"
            >
              Empty trash
            </Button>
          )}
        </div>

        {confirmEmpty && (
          <div className="flex items-center justify-between gap-3 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2 text-xs">
            <span className="text-foreground">
              Permanently delete all {items.length}{' '}
              {items.length === 1 ? 'page' : 'pages'} in Trash?
            </span>
            <div className="flex shrink-0 items-center gap-1.5">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={emptying}
                onClick={() => setConfirmEmpty(false)}
              >
                Cancel
              </Button>
              <Button
                type="button"
                variant="destructive"
                size="sm"
                disabled={emptying}
                onClick={() => void handleEmptyTrash()}
              >
                {emptying ? 'Emptying…' : 'Empty all'}
              </Button>
            </div>
          </div>
        )}

        {error && <p className="text-xs text-destructive">{error}</p>}

        {/* List */}
        <div className="max-h-80 overflow-y-auto rounded-md border">
          {loading ? (
            <div className="flex items-center justify-center gap-2 py-10 text-xs text-muted-foreground">
              <Loader2 className="h-4 w-4 animate-spin" />
              Loading Trash…
            </div>
          ) : filtered.length === 0 ? (
            <div className="py-10 text-center text-xs text-muted-foreground">
              {items.length === 0
                ? 'Trash is empty.'
                : `No pages in Trash match "${query}".`}
            </div>
          ) : (
            <div className="divide-y">
              {filtered.map((item) => {
                const isBusy = busyId === item.id
                const expiresLabel = formatDaysLeft(item.expiresAt)
                return (
                  <div
                    key={item.id}
                    className="flex items-center justify-between gap-3 px-3 py-2.5 hover:bg-accent/40"
                  >
                    <div className="flex min-w-0 flex-1 items-center gap-2.5">
                      <DocumentIcon icon={item.icon} className="h-4 w-4" />
                      <div className="min-w-0 flex-1">
                        <div className="truncate text-sm font-medium">
                          {item.title || 'Untitled'}
                        </div>
                        <div className="flex items-center gap-1.5 text-[11px] text-muted-foreground">
                          {item.descendantCount > 0 && (
                            <>
                              <span>
                                {item.descendantCount}{' '}
                                {item.descendantCount === 1 ? 'subpage' : 'subpages'}
                              </span>
                              <span>·</span>
                            </>
                          )}
                          <span>{expiresLabel}</span>
                        </div>
                      </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-1">
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        disabled={isBusy || emptying}
                        title="Restore page"
                        aria-label={`Restore ${item.title}`}
                        onClick={() => void handleRestore(item)}
                      >
                        <RotateCcw className="h-3.5 w-3.5" />
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        size="icon-sm"
                        disabled={isBusy || emptying}
                        title="Delete permanently"
                        aria-label={`Permanently delete ${item.title}`}
                        onClick={() => void handlePermanentDelete(item)}
                        className="text-muted-foreground hover:bg-destructive/15 hover:text-destructive"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </div>
                  </div>
                )
              })}
            </div>
          )}
        </div>
      </div>
    </Dialog>
  )
}
