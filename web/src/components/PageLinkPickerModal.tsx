import { useEffect, useMemo, useRef, useState } from 'react'
import { Search } from 'lucide-react'
import type { DocumentTreeItem } from '@/api/client'
import { Dialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { DocumentIcon } from '@/components/DocumentIcon'
import { cn } from '@/lib/utils'

export interface PageLinkSelection {
  docId: string
  label: string
  showIcon: boolean
  fallbackTitle: string
}

interface PageLinkPickerModalProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  treeItems: DocumentTreeItem[]
  currentDocId: string
  onInsert: (selection: PageLinkSelection) => void
}

export function PageLinkPickerModal({
  open,
  onOpenChange,
  treeItems,
  currentDocId,
  onInsert,
}: PageLinkPickerModalProps) {
  const [query, setQuery] = useState('')
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [customLabel, setCustomLabel] = useState('')
  const [showIcon, setShowIcon] = useState(true)
  const searchRef = useRef<HTMLInputElement>(null)

  const byId = useMemo(
    () => new Map(treeItems.map((item) => [item.id, item])),
    [treeItems],
  )

  const getPath = (docId: string): string => {
    const parts: string[] = []
    let cur = byId.get(docId)
    let guard = 0
    while (cur?.parentId && guard < 32) {
      const parent = byId.get(cur.parentId)
      if (!parent) break
      parts.unshift(parent.title || 'Untitled')
      cur = parent
      guard++
    }
    return parts.join(' / ')
  }

  const candidates = useMemo(() => {
    const terms = query
      .trim()
      .toLowerCase()
      .split(/\s+/)
      .filter(Boolean)

    return treeItems
      .filter((item) => item.id !== currentDocId)
      .map((item) => {
        const path = getPath(item.id)
        const searchKey = `${item.title} ${path}`.toLowerCase()
        return { item, path, searchKey }
      })
      .filter(({ searchKey }) => terms.every((t) => searchKey.includes(t)))
      .sort((a, b) => a.item.title.localeCompare(b.item.title))
  }, [treeItems, currentDocId, query, byId])

  useEffect(() => {
    if (open) {
      setQuery('')
      setCustomLabel('')
      setShowIcon(true)
      const first = treeItems.find((i) => i.id !== currentDocId) ?? null
      setSelectedId(first?.id ?? null)
      window.setTimeout(() => searchRef.current?.focus(), 0)
    }
  }, [open, treeItems, currentDocId])

  useEffect(() => {
    if (!open) return
    if (candidates.length === 0) {
      setSelectedId(null)
    } else if (!selectedId || !candidates.some((c) => c.item.id === selectedId)) {
      setSelectedId(candidates[0].item.id)
    }
  }, [open, candidates, selectedId])

  const selectedItem = selectedId ? byId.get(selectedId) ?? null : null

  const confirmInsert = (itemToInsert = selectedItem) => {
    if (!itemToInsert) return
    onInsert({
      docId: itemToInsert.id,
      label: customLabel.trim(),
      showIcon,
      fallbackTitle: itemToInsert.title || 'Untitled',
    })
    onOpenChange(false)
  }

  const handleSearchKeyDown = (e: React.KeyboardEvent) => {
    if (candidates.length === 0) return
    const idx = candidates.findIndex((c) => c.item.id === selectedId)
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      const next = candidates[Math.min(idx + 1, candidates.length - 1)]
      if (next) setSelectedId(next.item.id)
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      const prev = candidates[Math.max(idx - 1, 0)]
      if (prev) setSelectedId(prev.item.id)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      confirmInsert()
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title="Link to page"
      description="Choose a page in this workspace and optionally customize its label or icon."
      className="max-w-lg"
    >
      <div className="space-y-4">
        {/* Search pages */}
        <div className="space-y-2">
          <div className="flex items-center gap-2 rounded-md border bg-background px-2.5 py-1.5">
            <Search className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
            <input
              ref={searchRef}
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={handleSearchKeyDown}
              placeholder="Search pages…"
              aria-label="Search pages to link"
              className="min-w-0 flex-1 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
            />
          </div>

          <div className="max-h-52 overflow-y-auto rounded-md border p-1">
            {candidates.length === 0 ? (
              <div className="py-6 text-center text-xs text-muted-foreground">
                {treeItems.length <= 1
                  ? 'No other pages in this workspace yet.'
                  : `No pages match "${query}".`}
              </div>
            ) : (
              candidates.map(({ item, path }) => {
                const isSelected = item.id === selectedId
                return (
                  <button
                    key={item.id}
                    type="button"
                    onClick={() => setSelectedId(item.id)}
                    onDoubleClick={() => confirmInsert(item)}
                    className={cn(
                      'flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm transition-colors cursor-pointer',
                      isSelected
                        ? 'bg-accent font-medium text-accent-foreground'
                        : 'hover:bg-accent/50',
                    )}
                  >
                    <DocumentIcon icon={item.icon} isRoot={item.isRoot} />
                    <span className="truncate">{item.title || 'Untitled'}</span>
                    {path && (
                      <span className="ml-auto truncate text-xs text-muted-foreground">
                        {path}
                      </span>
                    )}
                  </button>
                )
              })
            )}
          </div>
        </div>

        {/* Optional custom text + icon toggle */}
        <div className="space-y-3 border-t pt-3">
          <div className="space-y-1.5">
            <label htmlFor="pagelink-custom-text" className="text-xs font-medium text-muted-foreground">
              Custom text (optional)
            </label>
            <Input
              id="pagelink-custom-text"
              value={customLabel}
              onChange={(e) => setCustomLabel(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault()
                  confirmInsert()
                }
              }}
              placeholder={selectedItem?.title || 'Leave blank to use page title'}
              maxLength={200}
            />
          </div>

          <div className="flex items-center justify-between gap-3">
            <label className="flex items-center gap-2 text-xs font-medium text-foreground cursor-pointer select-none">
              <input
                type="checkbox"
                checked={showIcon}
                onChange={(e) => setShowIcon(e.target.checked)}
                className="h-4 w-4 rounded border-input accent-primary cursor-pointer"
              />
              Show page icon
            </label>

            {selectedItem && (
              <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                <span>Preview:</span>
                <span className="inline-flex items-center gap-1 rounded bg-accent/65 px-1.5 py-0.5 font-medium text-foreground">
                  {showIcon && (
                    <DocumentIcon
                      icon={selectedItem.icon}
                      isRoot={selectedItem.isRoot}
                      className="size-3.5 shrink-0"
                    />
                  )}
                  <span className="max-w-[160px] truncate underline decoration-muted-foreground/50 underline-offset-2">
                    {customLabel.trim() || selectedItem.title || 'Untitled'}
                  </span>
                </span>
              </div>
            )}
          </div>
        </div>

        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button
            type="button"
            disabled={!selectedItem}
            onClick={() => confirmInsert()}
          >
            Insert link
          </Button>
        </div>
      </div>
    </Dialog>
  )
}
