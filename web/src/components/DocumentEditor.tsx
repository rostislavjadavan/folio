import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Link2, ListTree, RectangleHorizontal, SmilePlus } from 'lucide-react'
import { filterSuggestionItems, insertOrUpdateBlockForSlashMenu } from '@blocknote/core'
import { en as coreEn } from '@blocknote/core/locales'
import {
  getDefaultReactSlashMenuItems,
  SuggestionMenuController,
  useCreateBlockNote,
  type DefaultReactSuggestionItem,
} from '@blocknote/react'
import { BlockNoteView } from '@blocknote/shadcn'
import { syntaxHighlighter } from '@blocknote/code-block'
import {
  getMultiColumnSlashMenuItems,
  locales as multiColumnLocales,
  multiColumnDropCursor,
} from '@blocknote/xl-multi-column'
import { api, type DocumentDetail, type DocumentTreeItem } from '@/api/client'
import { extractPlainText, kibinotesSchema, parseInitialBlocks } from '@/lib/blocks'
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
  onCreateChild: (parentId: string) => void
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
  onCreateChild,
}: DocumentEditorProps) {
  const [title, setTitle] = useState(doc.title)
  const [icon, setIcon] = useState(doc.icon)
  const [pageLinkPickerOpen, setPageLinkPickerOpen] = useState(false)
  const titleInputRef = useRef<HTMLTextAreaElement>(null)
  const editorContainerRef = useRef<HTMLDivElement>(null)
  const initialContent = useMemo(() => parseInitialBlocks(doc.contentJson), [doc.contentJson])

  const editor = useCreateBlockNote({
    schema: kibinotesSchema,
    initialContent,
    extensions: [syntaxHighlighter],
    dropCursor: multiColumnDropCursor,
    dictionary: {
      ...coreEn,
      multi_column: {
        ...multiColumnLocales.en,
        slash_menu: {
          two_columns: {
            ...multiColumnLocales.en.slash_menu.two_columns,
            aliases: ['columns', '2col', '2 columns', 'two', 'row', 'split'],
          },
          three_columns: {
            ...multiColumnLocales.en.slash_menu.three_columns,
            aliases: ['columns', '3col', '3 columns', 'three', 'row', 'split'],
          },
        },
      },
    },
  })

  const pendingRef = useRef<{
    title?: string
    icon?: string
    contentJson?: string
    contentText?: string
  } | null>(null)
  const timerRef = useRef<number | null>(null)
  const savingRef = useRef(false)

  // Auto-resize title textarea to fit wrapped lines smoothly.
  useEffect(() => {
    const el = titleInputRef.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${el.scrollHeight}px`
  }, [title])

  // Auto-focus title on freshly created untitled docs.
  useEffect(() => {
    if (doc.title === 'Untitled' && doc.contentText === '' && !doc.isRoot) {
      titleInputRef.current?.focus()
      titleInputRef.current?.select()
    }
  }, [doc.id, doc.title, doc.contentText, doc.isRoot])

  useEffect(() => {
    document.title = `${title.trim() || 'Untitled'} — kibinotes`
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

  // Intercept left-clicks on internal kibinotes links in capture phase before BlockNote opens a new tab.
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
    const singleLine = value.replace(/[\r\n]+/g, ' ')
    setTitle(singleLine)
    const normalized = singleLine.trim() || 'Untitled'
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
    () => ({
      currentDocId: doc.id,
      treeItems,
      treeById,
      onNavigateDoc,
      onCreateChild,
    }),
    [doc.id, treeItems, treeById, onNavigateDoc, onCreateChild],
  )

  const getSlashMenuItems = useCallback(
    async (query: string): Promise<DefaultReactSuggestionItem[]> => {
      const defaults = getDefaultReactSlashMenuItems(editor)
      const multiColumnItems = getMultiColumnSlashMenuItems(editor)
      const calloutItem: DefaultReactSuggestionItem = {
        title: 'Callout',
        subtext: 'Highlighted box with selectable background color',
        aliases: ['callout', 'box', 'card', 'highlight', 'note', 'panel', 'banner', 'bg'],
        group: 'Basic blocks',
        icon: <RectangleHorizontal size={18} />,
        onItemClick: () => {
          insertOrUpdateBlockForSlashMenu(editor, {
            type: 'callout',
            props: { backgroundColor: 'gray' },
            children: [{ type: 'paragraph' }],
          })
        },
      }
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
      const childPagesItem: DefaultReactSuggestionItem = {
        title: 'Child pages',
        subtext: 'Live list of subpages with optional source page & background',
        aliases: ['subpages', 'children', 'childpages', 'child', 'pages', 'index', 'toc'],
        group: 'Navigation',
        icon: <ListTree size={18} />,
        onItemClick: () => {
          insertOrUpdateBlockForSlashMenu(editor, {
            type: 'childPages',
            props: {
              sourceDocId: '',
              backgroundColor: 'transparent',
              excludedDocIds: '',
            },
          })
        },
      }
      return filterSuggestionItems(
        [...defaults, calloutItem, ...multiColumnItems, linkToPageItem, childPagesItem],
        query,
      )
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
    <div className="mx-auto w-full max-w-[900px] px-6 pb-28 pt-10 sm:px-14 sm:pt-14 md:px-20 md:pt-16">
      <div className="group/header mb-6">
        {hasIcon ? (
          <div className="mb-3">
            <IconPicker value={icon} onSelect={handleIconSelect}>
              <button
                type="button"
                title="Change icon"
                aria-label="Change document icon"
                className="-ml-1.5 flex h-14 w-14 items-center justify-center rounded-xl transition-colors hover:bg-accent/80 cursor-pointer"
              >
                <DocumentIcon icon={icon} className="h-11 w-11" />
              </button>
            </IconPicker>
          </div>
        ) : (
          <div className="mb-1.5 h-6">
            <IconPicker value={icon} onSelect={handleIconSelect}>
              <button
                type="button"
                aria-label="Add icon"
                className="-ml-2 inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium text-muted-foreground opacity-0 transition-opacity hover:bg-accent/80 hover:text-foreground hover:opacity-100 group-hover/header:opacity-100 focus-visible:opacity-100 cursor-pointer"
              >
                <SmilePlus className="h-3.5 w-3.5" />
                Add icon
              </button>
            </IconPicker>
          </div>
        )}

        <textarea
          ref={titleInputRef}
          rows={1}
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
          className="block w-full resize-none overflow-hidden bg-transparent text-[2rem] font-bold leading-[1.18] tracking-[-0.03em] text-foreground outline-none placeholder:text-muted-foreground/40 sm:text-[2.35rem]"
        />
      </div>
      <div ref={editorContainerRef} className="kibinotes-editor">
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
