import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link2, SmilePlus } from 'lucide-react'
import { filterSuggestionItems } from '@blocknote/core'
import {
  getDefaultReactSlashMenuItems,
  SuggestionMenuController,
  useCreateBlockNote,
  type DefaultReactSuggestionItem,
} from '@blocknote/react'
import { BlockNoteView } from '@blocknote/shadcn'
import { syntaxHighlighter } from '@blocknote/code-block'
import { api, type DocumentDetail, type DocumentTreeItem } from '@/api/client'
import { extractPlainText, folioSchema, parseInitialBlocks } from '@/lib/blocks'
import type { Theme } from '@/hooks/useTheme'
import { DocumentIcon, hasCustomIcon, IconPicker } from '@/components/DocumentIcon'
import { PageLinkContext } from '@/components/PageLinkInline'
import {
  PageLinkPickerModal,
  type PageLinkSelection,
} from '@/components/PageLinkPickerModal'

export type SaveState = 'saved' | 'saving' | 'unsaved' | 'error'

interface DocumentEditorProps {
  workspaceId: string
  document: DocumentDetail
  treeItems: DocumentTreeItem[]
  theme: Theme
  onTitleLiveChange: (docId: string, title: string) => void
  onIconLiveChange: (docId: string, icon: string) => void
  onSaveStateChange: (state: SaveState, retry?: () => void) => void
  onRegisterFlush: (flush: () => Promise<void>) => void
  onNavigateInternal: (path: string) => void
  onNavigateDoc: (docId: string) => void
}

export function DocumentEditor({
  workspaceId,
  document: doc,
  treeItems,
  theme,
  onTitleLiveChange,
  onIconLiveChange,
  onSaveStateChange,
  onRegisterFlush,
  onNavigateInternal,
  onNavigateDoc,
}: DocumentEditorProps) {
  const [title, setTitle] = useState(doc.title)
  const [icon, setIcon] = useState(doc.icon)
  const [pageLinkPickerOpen, setPageLinkPickerOpen] = useState(false)
  const titleInputRef = useRef<HTMLInputElement>(null)
  const editorContainerRef = useRef<HTMLDivElement>(null)
  const initialContent = useMemo(() => parseInitialBlocks(doc.contentJson), [doc.contentJson])

  const editor = useCreateBlockNote({
    schema: folioSchema,
    initialContent,
    extensions: [syntaxHighlighter],
  })

  const pendingRef = useRef<{
    title?: string
    icon?: string
    contentJson?: string
    contentText?: string
  } | null>(null)
  const timerRef = useRef<number | null>(null)
  const savingRef = useRef(false)

  // Auto-focus title on freshly created untitled docs.
  useEffect(() => {
    if (doc.title === 'Untitled' && doc.contentText === '' && !doc.isRoot) {
      titleInputRef.current?.focus()
      titleInputRef.current?.select()
    }
  }, [doc.id, doc.title, doc.contentText, doc.isRoot])

  useEffect(() => {
    document.title = `${title.trim() || 'Untitled'} — Folio`
  }, [title])

  const flushSave = useCallback(
    async (options?: { keepalive?: boolean }) => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current)
        timerRef.current = null
      }
      const payload = pendingRef.current
      if (!payload) return
      pendingRef.current = null
      savingRef.current = true
      onSaveStateChange('saving')

      try {
        await api.documents.update(workspaceId, doc.id, payload, options)
        savingRef.current = false
        if (!pendingRef.current) {
          onSaveStateChange('saved')
        } else {
          void flushSave()
        }
      } catch {
        savingRef.current = false
        // Merge failed payload back so a retry sends everything.
        pendingRef.current = { ...payload, ...(pendingRef.current ?? {}) }
        onSaveStateChange('error', () => {
          void flushSave()
        })
      }
    },
    [workspaceId, doc.id, onSaveStateChange],
  )

  const scheduleSave = useCallback(
    (patch: { title?: string; icon?: string; contentJson?: string; contentText?: string }) => {
      pendingRef.current = { ...(pendingRef.current ?? {}), ...patch }
      if (!savingRef.current) {
        onSaveStateChange('unsaved')
      }
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current)
      }
      timerRef.current = window.setTimeout(() => {
        void flushSave()
      }, 600)
    },
    [flushSave, onSaveStateChange],
  )

  useEffect(() => {
    onRegisterFlush(() => flushSave())
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current)
      }
      if (pendingRef.current) {
        void flushSave({ keepalive: true })
      }
    }
  }, [flushSave, onRegisterFlush])

  useEffect(() => {
    const handleBeforeUnload = () => {
      if (pendingRef.current) {
        void flushSave({ keepalive: true })
      }
    }
    window.addEventListener('beforeunload', handleBeforeUnload)
    return () => window.removeEventListener('beforeunload', handleBeforeUnload)
  }, [flushSave])

  // Intercept left-clicks on internal Folio links in capture phase before BlockNote opens a new tab.
  useEffect(() => {
    const container = editorContainerRef.current
    if (!container) return
    const handleClickCapture = (e: MouseEvent) => {
      if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
      const target = e.target as HTMLElement | null
      const anchor = target?.closest('a[href]') as HTMLAnchorElement | null
      if (!anchor || !container.contains(anchor)) return
      const rawHref = anchor.getAttribute('href')
      if (!rawHref) return

      try {
        const url = new URL(rawHref, window.location.href)
        if (url.origin === window.location.origin && url.pathname.startsWith('/w/')) {
          e.preventDefault()
          e.stopPropagation()
          onNavigateInternal(`${url.pathname}${url.search}${url.hash}`)
        }
      } catch {
        // ignore invalid URLs
      }
    }
    container.addEventListener('click', handleClickCapture, true)
    return () => container.removeEventListener('click', handleClickCapture, true)
  }, [onNavigateInternal])

  const handleTitleChange = (value: string) => {
    setTitle(value)
    const normalized = value.trim() || 'Untitled'
    onTitleLiveChange(doc.id, normalized)
    scheduleSave({ title: normalized })
  }

  const handleIconSelect = (nextIcon: string) => {
    setIcon(nextIcon)
    onIconLiveChange(doc.id, nextIcon)
    pendingRef.current = { ...(pendingRef.current ?? {}), icon: nextIcon }
    void flushSave()
  }

  const handleEditorChange = () => {
    const blocks = editor.document
    const contentJson = JSON.stringify(blocks)
    const contentText = extractPlainText(blocks)
    scheduleSave({ contentJson, contentText })
  }

  const treeById = useMemo(
    () => new Map(treeItems.map((item) => [item.id, item])),
    [treeItems],
  )

  const pageLinkContextValue = useMemo(
    () => ({ treeById, onNavigateDoc }),
    [treeById, onNavigateDoc],
  )

  const getSlashMenuItems = useCallback(
    async (query: string): Promise<DefaultReactSuggestionItem[]> => {
      const defaults = getDefaultReactSlashMenuItems(editor)
      const linkToPageItem: DefaultReactSuggestionItem = {
        title: 'Link to page',
        subtext: 'Insert an internal link with page icon or custom text',
        aliases: ['link', 'page', 'internal', 'mention', 'ref'],
        group: 'Navigation',
        icon: <Link2 size={18} />,
        onItemClick: () => {
          setPageLinkPickerOpen(true)
        },
      }
      return filterSuggestionItems([...defaults, linkToPageItem], query)
    },
    [editor],
  )

  const handleInsertPageLink = (selection: PageLinkSelection) => {
    editor.focus()
    editor.insertInlineContent([
      {
        type: 'pageLink',
        props: {
          docId: selection.docId,
          label: selection.label,
          showIcon: selection.showIcon,
          fallbackTitle: selection.fallbackTitle,
        },
      },
      ' ',
    ])
  }

  const hasIcon = hasCustomIcon(icon)

  return (
    <div className="mx-auto w-full max-w-3xl px-6 py-10 sm:px-12 sm:py-14">
      <div className="group/header mb-4">
        {hasIcon ? (
          <div className="mb-3">
            <IconPicker value={icon} onSelect={handleIconSelect}>
              <button
                type="button"
                title="Change icon"
                aria-label="Change document icon"
                className="flex h-14 w-14 items-center justify-center rounded-lg transition-colors hover:bg-accent cursor-pointer"
              >
                <DocumentIcon icon={icon} className="h-11 w-11" />
              </button>
            </IconPicker>
          </div>
        ) : (
          <div className="mb-1.5">
            <IconPicker value={icon} onSelect={handleIconSelect}>
              <button
                type="button"
                aria-label="Add icon"
                className="inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium text-muted-foreground opacity-60 transition-opacity hover:bg-accent hover:text-foreground hover:opacity-100 group-hover/header:opacity-100 cursor-pointer"
              >
                <SmilePlus className="h-3.5 w-3.5" />
                Add icon
              </button>
            </IconPicker>
          </div>
        )}

        <input
          ref={titleInputRef}
          type="text"
          value={title}
          maxLength={200}
          onChange={(e) => handleTitleChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              editor.focus()
            }
          }}
          placeholder="Untitled"
          aria-label="Document title"
          className="w-full bg-transparent text-3xl font-bold tracking-tight text-foreground outline-none placeholder:text-muted-foreground/50 sm:text-4xl"
        />
      </div>
      <div ref={editorContainerRef} className="folio-editor">
        <PageLinkContext.Provider value={pageLinkContextValue}>
          <BlockNoteView
            editor={editor}
            theme={theme}
            slashMenu={false}
            onChange={handleEditorChange}
          >
            <SuggestionMenuController
              triggerCharacter="/"
              getItems={getSlashMenuItems}
            />
          </BlockNoteView>
        </PageLinkContext.Provider>
      </div>

      <PageLinkPickerModal
        open={pageLinkPickerOpen}
        onOpenChange={setPageLinkPickerOpen}
        treeItems={treeItems}
        currentDocId={doc.id}
        onInsert={handleInsertPageLink}
      />
    </div>
  )
}
