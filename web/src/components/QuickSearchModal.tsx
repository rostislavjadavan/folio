import { useEffect, useMemo, useRef, useState } from 'react'
import { Search } from 'lucide-react'
import { api, type DocumentTreeItem, type SearchResult } from '@/api/client'
import { Dialog } from '@/components/ui/dialog'
import { DocumentIcon } from '@/components/DocumentIcon'
import { cn } from '@/lib/utils'

interface QuickSearchModalProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  workspaceId: string
  workspaceName: string
  treeItems: DocumentTreeItem[]
  onSelectDoc: (docId: string) => void
}

export function QuickSearchModal({
  open,
  onOpenChange,
  workspaceId,
  workspaceName,
  treeItems,
  onSelectDoc,
}: QuickSearchModalProps) {
  const [query, setQuery] = useState('')
  const [results, setResults] = useState<SearchResult[]>([])
  const [loading, setLoading] = useState(false)
  const [activeIndex, setActiveIndex] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)

  const byId = useMemo(() => {
    const m = new Map<string, DocumentTreeItem>()
    for (const item of treeItems) m.set(item.id, item)
    return m
  }, [treeItems])

  const getPathLabel = (docId: string): string => {
    const parts: string[] = []
    let current = byId.get(docId)
    let guard = 0
    while (current?.parentId && guard < 32) {
      const parent = byId.get(current.parentId)
      if (!parent) break
      parts.unshift(parent.title || 'Untitled')
      current = parent
      guard++
    }
    return parts.join(' / ')
  }

  useEffect(() => {
    if (open) {
      setQuery('')
      setResults([])
      setActiveIndex(0)
      window.setTimeout(() => inputRef.current?.focus(), 0)
    }
  }, [open])

  useEffect(() => {
    if (!open) return
    const trimmed = query.trim()
    if (!trimmed) {
      setResults([])
      setLoading(false)
      setActiveIndex(0)
      return
    }
    let cancelled = false
    setLoading(true)
    const timer = window.setTimeout(async () => {
      try {
        const res = await api.documents.search(workspaceId, trimmed)
        if (!cancelled) {
          setResults(res.results)
          setActiveIndex(0)
        }
      } catch {
        if (!cancelled) setResults([])
      } finally {
        if (!cancelled) setLoading(false)
      }
    }, 150)

    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [open, query, workspaceId])

  const displayItems = useMemo(() => {
    if (query.trim()) {
      return results.map((r) => ({
        id: r.id,
        title: r.title,
        icon: r.icon || byId.get(r.id)?.icon || '',
        snippet: r.snippet,
        isRoot: byId.get(r.id)?.isRoot ?? false,
        path: getPathLabel(r.id),
      }))
    }
    return [...treeItems]
      .sort((a, b) => b.updatedAt.localeCompare(a.updatedAt))
      .slice(0, 12)
      .map((item) => ({
        id: item.id,
        title: item.title,
        icon: item.icon,
        snippet: '',
        isRoot: item.isRoot,
        path: getPathLabel(item.id),
      }))
  }, [query, results, treeItems, byId])

  const handleSelect = (docId: string) => {
    onOpenChange(false)
    onSelectDoc(docId)
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      hideHeader
      className="max-w-xl overflow-hidden p-0"
    >
      <div className="flex items-center gap-2 border-b px-4 py-3">
        <Search className="h-4 w-4 shrink-0 text-muted-foreground" />
        <input
          ref={inputRef}
          type="text"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') {
              e.preventDefault()
              setActiveIndex((i) => Math.min(i + 1, Math.max(0, displayItems.length - 1)))
            } else if (e.key === 'ArrowUp') {
              e.preventDefault()
              setActiveIndex((i) => Math.max(0, i - 1))
            } else if (e.key === 'Enter' && displayItems[activeIndex]) {
              e.preventDefault()
              handleSelect(displayItems[activeIndex].id)
            }
          }}
          placeholder={`Search pages in ${workspaceName}…`}
          className="flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
        />
        <kbd className="rounded border bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
          ESC
        </kbd>
      </div>

      <div className="max-h-80 overflow-y-auto p-1.5">
        {loading ? (
          <div className="px-3 py-6 text-center text-sm text-muted-foreground">
            Searching…
          </div>
        ) : displayItems.length === 0 ? (
          <div className="px-3 py-6 text-center text-sm text-muted-foreground">
            No matching pages found.
          </div>
        ) : (
          <>
            {!query.trim() && (
              <div className="px-2.5 py-1 text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
                Pages
              </div>
            )}
            {displayItems.map((item, idx) => (
              <button
                key={item.id}
                type="button"
                onMouseEnter={() => setActiveIndex(idx)}
                onClick={() => handleSelect(item.id)}
                className={cn(
                  'flex w-full items-start gap-2.5 rounded-md px-2.5 py-2 text-left transition-colors cursor-pointer',
                  idx === activeIndex ? 'bg-accent text-accent-foreground' : 'hover:bg-accent/50',
                )}
              >
                <DocumentIcon
                  icon={item.icon}
                  isRoot={item.isRoot}
                  className="mt-0.5 h-4 w-4"
                />
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="truncate text-sm font-medium">
                      {item.title || 'Untitled'}
                    </span>
                    {item.path && (
                      <span className="truncate text-xs text-muted-foreground">
                        {item.path}
                      </span>
                    )}
                  </div>
                  {item.snippet && (
                    <p className="mt-0.5 line-clamp-1 text-xs text-muted-foreground">
                      {item.snippet}
                    </p>
                  )}
                </div>
              </button>
            ))}
          </>
        )}
      </div>
    </Dialog>
  )
}
