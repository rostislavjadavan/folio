import { createContext, useContext, useState } from 'react'
import { createReactInlineContentSpec } from '@blocknote/react'
import { Pencil } from 'lucide-react'
import type { DocumentTreeItem } from '@/api/client'
import { DocumentIcon } from '@/components/DocumentIcon'
import { Dialog } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

export interface PageLinkContextValue {
  treeById: Map<string, DocumentTreeItem>
  onNavigateDoc: (docId: string) => void
}

export const PageLinkContext = createContext<PageLinkContextValue>({
  treeById: new Map(),
  onNavigateDoc: () => {},
})

export const PageLinkInline = createReactInlineContentSpec(
  {
    type: 'pageLink',
    propSchema: {
      docId: { default: '' },
      label: { default: '' },
      showIcon: { default: true },
      fallbackTitle: { default: 'Untitled' },
    },
    content: 'none',
  },
  {
    render: ({ inlineContent, updateInlineContent }) => {
      const { treeById, onNavigateDoc } = useContext(PageLinkContext)
      const { docId, label, showIcon, fallbackTitle } = inlineContent.props
      const target = docId ? treeById.get(docId) : undefined

      const [editOpen, setEditOpen] = useState(false)
      const [editLabel, setEditLabel] = useState(label)
      const [editShowIcon, setEditShowIcon] = useState(showIcon)

      const displayTitle =
        label.trim() || target?.title || fallbackTitle || 'Untitled'
      const missing = Boolean(docId && treeById.size > 0 && !target)

      const openEdit = (e: React.MouseEvent) => {
        e.preventDefault()
        e.stopPropagation()
        setEditLabel(label)
        setEditShowIcon(showIcon)
        setEditOpen(true)
      }

      const saveEdit = (e: React.FormEvent) => {
        e.preventDefault()
        updateInlineContent({
          type: 'pageLink',
          props: {
            docId,
            label: editLabel.trim(),
            showIcon: editShowIcon,
            fallbackTitle: target?.title || fallbackTitle,
          },
        })
        setEditOpen(false)
      }

      return (
        <>
          <span
            contentEditable={false}
            data-page-link-id={docId}
            className="group/pagelink inline-flex items-center align-baseline"
          >
            <button
              type="button"
              onClick={(e) => {
                e.preventDefault()
                e.stopPropagation()
                if (docId && !missing) {
                  onNavigateDoc(docId)
                }
              }}
              title={
                missing
                  ? 'Linked page not found (may be in Trash)'
                  : `Open ${target?.title || displayTitle}`
              }
              className={cn(
                'inline-flex items-center gap-1.5 rounded-[5px] px-1.5 py-[1px] text-[0.94em] font-medium transition-colors align-baseline',
                missing
                  ? 'cursor-not-allowed bg-muted/60 text-muted-foreground line-through'
                  : 'cursor-pointer bg-muted/75 text-foreground hover:bg-accent',
              )}
            >
              {showIcon && (
                <DocumentIcon
                  icon={target?.icon}
                  isRoot={target?.isRoot}
                  className="size-3.5 shrink-0"
                />
              )}
              <span className="underline decoration-foreground/25 underline-offset-[3px] transition-colors group-hover/pagelink:decoration-foreground/55">
                {displayTitle}
              </span>
            </button>
            <button
              type="button"
              onClick={openEdit}
              title="Customize link text or icon"
              aria-label={`Edit link to ${displayTitle}`}
              className="inline-flex h-5 w-0 overflow-hidden items-center justify-center rounded text-muted-foreground opacity-0 pointer-events-none transition-all duration-150 hover:bg-accent hover:text-foreground group-hover/pagelink:ml-0.5 group-hover/pagelink:w-5 group-hover/pagelink:opacity-100 group-hover/pagelink:pointer-events-auto focus-visible:ml-0.5 focus-visible:w-5 focus-visible:opacity-100 focus-visible:pointer-events-auto cursor-pointer"
            >
              <Pencil className="size-3 shrink-0" />
            </button>
          </span>

          <Dialog
            open={editOpen}
            onOpenChange={setEditOpen}
            title="Edit page link"
            description={target ? `Linked to "${target.title}"` : 'Customize link display'}
          >
            <form onSubmit={saveEdit} className="space-y-4">
              <div className="space-y-1.5">
                <label htmlFor="edit-pagelink-label" className="text-sm font-medium">
                  Custom text
                </label>
                <Input
                  id="edit-pagelink-label"
                  autoFocus
                  value={editLabel}
                  onChange={(e) => setEditLabel(e.target.value)}
                  placeholder={target?.title || fallbackTitle || 'Use page title'}
                  maxLength={200}
                />
                <p className="text-xs text-muted-foreground">
                  Leave blank to stay synced with the linked page&apos;s title.
                </p>
              </div>

              <label className="flex items-center gap-2 text-sm cursor-pointer select-none">
                <input
                  type="checkbox"
                  checked={editShowIcon}
                  onChange={(e) => setEditShowIcon(e.target.checked)}
                  className="h-4 w-4 rounded border-input accent-primary cursor-pointer"
                />
                Show page icon
              </label>

              <div className="flex justify-end gap-2">
                <Button type="button" variant="outline" onClick={() => setEditOpen(false)}>
                  Cancel
                </Button>
                <Button type="submit">Save</Button>
              </div>
            </form>
          </Dialog>
        </>
      )
    },
  },
)
