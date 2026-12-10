import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate, useParams } from 'react-router'
import {
  AlertCircle,
  Check,
  ChevronRight,
  Loader2,
  PanelLeft,
  PanelLeftClose,
  Plus,
  Search,
  Settings,
  Trash2,
} from 'lucide-react'
import {
  api,
  ApiError,
  type DocumentDetail,
  type DocumentTreeItem,
  type User,
  type Workspace,
} from '@/api/client'
import { WorkspaceSwitcher } from '@/components/WorkspaceSwitcher'
import { DocumentTree } from '@/components/DocumentTree'
import { DocumentEditor, type SaveState } from '@/components/DocumentEditor'
import { DocumentIcon } from '@/components/DocumentIcon'
import { QuickSearchModal } from '@/components/QuickSearchModal'
import { TrashModal } from '@/components/TrashModal'
import { UserSettingsDialog } from '@/components/UserSettingsDialog'
import { Button } from '@/components/ui/button'
import type { Theme, ThemePreference } from '@/hooks/useTheme'
import { cn } from '@/lib/utils'

interface WorkspacePageProps {
  user: User
  theme: Theme
  themePreference: ThemePreference
  onThemePreferenceChange: (pref: ThemePreference) => void
  onLogout: () => Promise<void>
  onDeleteAccount: () => Promise<void>
}

export function WorkspacePage({
  user,
  theme,
  themePreference,
  onThemePreferenceChange,
  onLogout,
  onDeleteAccount,
}: WorkspacePageProps) {
  const { workspaceId, docId } = useParams<{ workspaceId: string; docId?: string }>()
  const navigate = useNavigate()
  const navigateRef = useRef(navigate)
  navigateRef.current = navigate
  const docIdRef = useRef(docId)
  docIdRef.current = docId

  const [workspaces, setWorkspaces] = useState<Workspace[]>([])
  const [treeItems, setTreeItems] = useState<DocumentTreeItem[]>([])
  const [activeDoc, setActiveDoc] = useState<DocumentDetail | null>(null)
  const [loadingDoc, setLoadingDoc] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [sidebarOpen, setSidebarOpen] = useState(() =>
    typeof window !== 'undefined' ? window.innerWidth >= 768 : true,
  )
  const [searchOpen, setSearchOpen] = useState(false)
  const [trashOpen, setTrashOpen] = useState(false)
  const [trashCount, setTrashCount] = useState(0)
  const [userSettingsOpen, setUserSettingsOpen] = useState(false)
  const [saveState, setSaveState] = useState<SaveState>('saved')
  const retrySaveRef = useRef<(() => void) | undefined>(undefined)
  const flushEditorRef = useRef<() => Promise<void>>(async () => {})

  const activeWorkspace = useMemo(
    () => workspaces.find((w) => w.id === workspaceId) ?? null,
    [workspaces, workspaceId],
  )
  const activeWorkspaceRef = useRef<Workspace | null>(null)
  activeWorkspaceRef.current = activeWorkspace

  const rootDoc = useMemo(
    () => treeItems.find((item) => item.isRoot) ?? null,
    [treeItems],
  )

  const breadcrumbs = useMemo(() => {
    if (!docId || treeItems.length === 0) return []
    const byId = new Map(treeItems.map((i) => [i.id, i]))
    const trail: DocumentTreeItem[] = []
    let current = byId.get(docId)
    let guard = 0
    while (current && guard < 32) {
      trail.unshift(current)
      current = current.parentId ? byId.get(current.parentId) : undefined
      guard++
    }
    return trail
  }, [treeItems, docId])

  // Global Cmd/Ctrl+K shortcut for quick search.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setSearchOpen((prev) => !prev)
      }
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [])

  // Load user's workspaces once on mount (or user change).
  useEffect(() => {
    let cancelled = false
    api.workspaces
      .list()
      .then((res) => {
        if (cancelled) return
        setWorkspaces(res.workspaces)
      })
      .catch((err) => {
        if (cancelled) return
        if (err instanceof ApiError && err.status === 401) {
          navigateRef.current('/login', { replace: true })
        } else {
          setError('Failed to load workspaces.')
        }
      })
    return () => {
      cancelled = true
    }
  }, [user.id])

  // Ensure URL points to a valid workspace and document once workspaces are loaded.
  useEffect(() => {
    if (workspaces.length === 0) return
    const currentWs = workspaces.find((w) => w.id === workspaceId)
    if (!currentWs) {
      const first = workspaces[0]
      navigateRef.current(`/w/${first.id}/d/${first.rootDocumentId}`, { replace: true })
    } else if (!docId) {
      navigateRef.current(`/w/${currentWs.id}/d/${currentWs.rootDocumentId}`, { replace: true })
    }
  }, [workspaces, workspaceId, docId])

  const loadTree = useCallback(async (wsId: string) => {
    const res = await api.documents.listTree(wsId)
    setTreeItems(res.documents)
    return res.documents
  }, [])

  // Load document tree ONLY when workspaceId changes (never on doc-to-doc navigation).
  useEffect(() => {
    if (!workspaceId) return
    let cancelled = false
    setTreeItems([])
    loadTree(workspaceId)
      .then((items) => {
        if (cancelled) return
        const curDocId = docIdRef.current
        if (curDocId && !items.some((i) => i.id === curDocId)) {
          const root = items.find((i) => i.isRoot)
          if (root) {
            navigateRef.current(`/w/${workspaceId}/d/${root.id}`, { replace: true })
          }
        }
      })
      .catch((err) => {
        if (cancelled) return
        if (err instanceof ApiError && err.status === 401) {
          navigateRef.current('/login', { replace: true })
        }
      })
    api.trash
      .list(workspaceId)
      .then((res) => {
        if (!cancelled) setTrashCount(res.documents.length)
      })
      .catch(() => {
        // ignore non-critical badge count error
      })
    return () => {
      cancelled = true
    }
  }, [workspaceId, loadTree])

  // Load active document whenever workspaceId or docId changes.
  useEffect(() => {
    if (!workspaceId || !docId) return
    let cancelled = false
    setError(null)
    setSaveState('saved')

    // Only show loading placeholder if no document is rendered yet (or switching workspaces).
    setLoadingDoc((prev) => prev || !activeDoc || activeDoc.workspaceId !== workspaceId)

    api.documents
      .get(workspaceId, docId)
      .then((doc) => {
        if (cancelled) return
        setActiveDoc(doc)
        setLoadingDoc(false)
        try {
          window.localStorage.setItem(
            'kibinotes:lastLocation',
            JSON.stringify({ workspaceId, docId }),
          )
        } catch {
          // ignore storage errors
        }
      })
      .catch((err) => {
        if (cancelled) return
        setLoadingDoc(false)
        if (err instanceof ApiError && err.status === 401) {
          navigateRef.current('/login', { replace: true })
          return
        }
        if (err instanceof ApiError && err.status === 404 && activeWorkspaceRef.current) {
          navigateRef.current(
            `/w/${activeWorkspaceRef.current.id}/d/${activeWorkspaceRef.current.rootDocumentId}`,
            { replace: true },
          )
          return
        }
        setError('Could not load this document.')
      })

    return () => {
      cancelled = true
    }
  }, [workspaceId, docId])

  const navigateToDoc = useCallback(
    async (targetWorkspaceId: string, targetDocId: string) => {
      await flushEditorRef.current()
      navigate(`/w/${targetWorkspaceId}/d/${targetDocId}`)
      if (window.innerWidth < 768) {
        setSidebarOpen(false)
      }
    },
    [navigate],
  )

  const navigateToInternalPath = useCallback(
    async (path: string) => {
      await flushEditorRef.current()
      navigate(path)
      if (window.innerWidth < 768) {
        setSidebarOpen(false)
      }
    },
    [navigate],
  )

  const handleCreateChild = useCallback(
    async (parentId: string) => {
      if (!workspaceId) return
      await flushEditorRef.current()
      try {
        const created = await api.documents.create(workspaceId, parentId, 'Untitled')
        await loadTree(workspaceId)
        navigate(`/w/${workspaceId}/d/${created.id}`)
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to create document')
      }
    },
    [workspaceId, loadTree, navigate],
  )

  const handleDeleteDoc = useCallback(
    async (target: DocumentTreeItem) => {
      if (!workspaceId) return
      // Check if activeDoc is target or inside target's subtree.
      const isActiveInSubtree = (() => {
        if (!docId) return false
        const byId = new Map(treeItems.map((i) => [i.id, i]))
        let cur = byId.get(docId)
        while (cur) {
          if (cur.id === target.id) return true
          cur = cur.parentId ? byId.get(cur.parentId) : undefined
        }
        return false
      })()

      if (!isActiveInSubtree) {
        await flushEditorRef.current()
      }

      try {
        await api.documents.delete(workspaceId, target.id)
        const [updatedTree, trashRes] = await Promise.all([
          loadTree(workspaceId),
          api.trash.list(workspaceId),
        ])
        setTrashCount(trashRes.documents.length)
        if (isActiveInSubtree) {
          const fallbackId =
            target.parentId && updatedTree.some((i) => i.id === target.parentId)
              ? target.parentId
              : updatedTree.find((i) => i.isRoot)?.id
          if (fallbackId) {
            navigate(`/w/${workspaceId}/d/${fallbackId}`, { replace: true })
          }
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to delete document')
      }
    },
    [workspaceId, docId, treeItems, loadTree, navigate],
  )

  const handleMoveDoc = useCallback(
    async (movingDocId: string, newParentId: string, position: number) => {
      if (!workspaceId) return
      try {
        await api.documents.move(workspaceId, movingDocId, newParentId, position)
        await loadTree(workspaceId)
      } catch (err) {
        setError(err instanceof Error ? err.message : 'Failed to move document')
      }
    },
    [workspaceId, loadTree],
  )

  const handleCreateWorkspace = async (name: string) => {
    await flushEditorRef.current()
    const created = await api.workspaces.create(name)
    setWorkspaces((prev) => [...prev, created])
    navigate(`/w/${created.id}/d/${created.rootDocumentId}`)
  }

  const handleUpdateWorkspace = async (
    wsId: string,
    patch: { name?: string; icon?: string; color?: string },
  ) => {
    const updated = await api.workspaces.update(wsId, patch)
    setWorkspaces((prev) => prev.map((w) => (w.id === wsId ? updated : w)))
  }

  const handleDeleteWorkspace = async (wsId: string) => {
    await api.workspaces.delete(wsId)
    const remaining = workspaces.filter((w) => w.id !== wsId)
    setWorkspaces(remaining)
    if (remaining[0]) {
      navigate(`/w/${remaining[0].id}/d/${remaining[0].rootDocumentId}`, { replace: true })
    }
  }

  const handleTitleLiveChange = useCallback((updatedDocId: string, title: string) => {
    setTreeItems((prev) =>
      prev.map((item) => (item.id === updatedDocId ? { ...item, title } : item)),
    )
  }, [])

  const handleIconLiveChange = useCallback((updatedDocId: string, icon: string) => {
    setTreeItems((prev) =>
      prev.map((item) => (item.id === updatedDocId ? { ...item, icon } : item)),
    )
    setActiveDoc((prev) => (prev && prev.id === updatedDocId ? { ...prev, icon } : prev))
  }, [])

  const handleSaveStateChange = useCallback((state: SaveState, retry?: () => void) => {
    setSaveState(state)
    retrySaveRef.current = retry
  }, [])

  const handleRegisterFlush = useCallback((fn: () => Promise<void>) => {
    flushEditorRef.current = fn
  }, [])

  const handleSignOut = async () => {
    await flushEditorRef.current()
    await onLogout()
    navigate('/login', { replace: true })
  }

  const handleDeleteEverything = async () => {
    await onDeleteAccount()
    navigate('/login', { replace: true })
  }

  return (
    <div className="flex h-screen w-screen overflow-hidden bg-background text-foreground">
      {/* Mobile sidebar backdrop */}
      {sidebarOpen && (
        <div
          className="fixed inset-0 z-20 bg-black/35 md:hidden"
          onClick={() => setSidebarOpen(false)}
        />
      )}

      {/* Left Sidebar */}
      <aside
        className={cn(
          'fixed inset-y-0 left-0 z-30 flex w-[248px] shrink-0 flex-col border-r border-border/60 bg-sidebar transition-transform duration-150 md:static md:translate-x-0',
          sidebarOpen ? 'translate-x-0' : '-translate-x-full md:hidden',
        )}
      >
        <div className="flex items-center gap-1 px-2.5 pb-1.5 pt-2.5">
          <div className="min-w-0 flex-1">
            <WorkspaceSwitcher
              workspaces={workspaces}
              activeWorkspace={activeWorkspace}
              onSwitch={(ws) => {
                void navigateToDoc(ws.id, ws.rootDocumentId)
              }}
              onCreate={handleCreateWorkspace}
              onUpdate={handleUpdateWorkspace}
              onDelete={handleDeleteWorkspace}
            />
          </div>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="Collapse sidebar"
            title="Collapse sidebar"
            onClick={() => setSidebarOpen(false)}
            className="shrink-0 text-muted-foreground/75 hover:text-foreground"
          >
            <PanelLeftClose className="h-4 w-4" />
          </Button>
        </div>

        <div className="space-y-0.5 px-2.5 py-1.5">
          <button
            type="button"
            onClick={() => setSearchOpen(true)}
            className="flex w-full items-center justify-between rounded-md px-2 py-1.5 text-[13.5px] text-muted-foreground transition-colors hover:bg-accent/70 hover:text-foreground cursor-pointer"
          >
            <span className="flex items-center gap-2">
              <Search className="h-3.5 w-3.5" />
              Search
            </span>
            <kbd className="rounded border border-border/75 bg-background/75 px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground/80">
              ⌘K
            </kbd>
          </button>

          {rootDoc && (
            <button
              type="button"
              onClick={() => void handleCreateChild(rootDoc.id)}
              className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-[13.5px] text-muted-foreground transition-colors hover:bg-accent/70 hover:text-foreground cursor-pointer"
            >
              <Plus className="h-3.5 w-3.5" />
              New page
            </button>
          )}
        </div>

        <div className="px-4 pb-1 pt-3 text-[11px] font-medium uppercase tracking-[0.05em] text-muted-foreground/70">
          Pages
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto">
          {workspaceId && (
            <DocumentTree
              key={workspaceId}
              workspaceId={workspaceId}
              items={treeItems}
              activeDocId={docId}
              onSelect={(targetDocId) => {
                void navigateToDoc(workspaceId, targetDocId)
              }}
              onCreateChild={(parentId) => {
                void handleCreateChild(parentId)
              }}
              onDelete={(doc) => {
                void handleDeleteDoc(doc)
              }}
              onMove={(movingDocId, newParentId, position) => {
                void handleMoveDoc(movingDocId, newParentId, position)
              }}
            />
          )}
        </div>

        <div className="space-y-0.5 border-t border-border/50 p-2">
          <button
            type="button"
            onClick={() => setTrashOpen(true)}
            aria-label="Trash"
            className="flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-xs text-muted-foreground transition-colors hover:bg-accent hover:text-foreground cursor-pointer"
          >
            <span className="flex items-center gap-2">
              <Trash2 className="h-3.5 w-3.5 shrink-0" />
              <span>Trash</span>
            </span>
            {trashCount > 0 && (
              <span className="rounded-full bg-muted px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground">
                {trashCount}
              </span>
            )}
          </button>

          <button
            type="button"
            onClick={() => setUserSettingsOpen(true)}
            aria-label="User settings"
            className="flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-xs text-muted-foreground transition-colors hover:bg-accent hover:text-foreground cursor-pointer"
          >
            <span className="truncate font-medium text-foreground/85">
              @{user.username}
            </span>
            <Settings className="h-3.5 w-3.5 shrink-0" />
          </button>
        </div>
      </aside>

      {/* Main Content Area */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex h-11 shrink-0 items-center justify-between gap-3 bg-background/90 px-3 backdrop-blur-sm sm:px-5">
          <div className="flex min-w-0 items-center gap-1.5">
            {!sidebarOpen && (
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label="Open sidebar"
                title="Open sidebar"
                onClick={() => setSidebarOpen(true)}
                className="shrink-0 text-muted-foreground"
              >
                <PanelLeft className="h-4 w-4" />
              </Button>
            )}

            <nav aria-label="Breadcrumb" className="flex min-w-0 items-center gap-0.5 text-[13px]">
              {breadcrumbs.map((crumb, idx) => {
                const isLast = idx === breadcrumbs.length - 1
                return (
                  <div key={crumb.id} className="flex min-w-0 items-center gap-0.5">
                    {idx > 0 && (
                      <ChevronRight className="h-3.5 w-3.5 shrink-0 text-muted-foreground/45" />
                    )}
                    {isLast ? (
                      <span className="flex min-w-0 items-center gap-1.5 rounded-md px-1.5 py-0.5 font-medium text-foreground/90">
                        {crumb.icon && (
                          <DocumentIcon icon={crumb.icon} isRoot={crumb.isRoot} />
                        )}
                        <span className="truncate">{crumb.title || 'Untitled'}</span>
                      </span>
                    ) : (
                      <button
                        type="button"
                        onClick={() =>
                          workspaceId && void navigateToDoc(workspaceId, crumb.id)
                        }
                        className="flex min-w-0 items-center gap-1.5 rounded-md px-1.5 py-0.5 text-muted-foreground transition-colors hover:bg-accent/70 hover:text-foreground cursor-pointer"
                      >
                        {crumb.icon && (
                          <DocumentIcon icon={crumb.icon} isRoot={crumb.isRoot} />
                        )}
                        <span className="truncate">{crumb.title || 'Untitled'}</span>
                      </button>
                    )}
                  </div>
                )
              })}
            </nav>
          </div>

          <div className="flex shrink-0 items-center gap-2 text-[12px] text-muted-foreground/70">
            {saveState === 'saving' && (
              <span className="flex items-center gap-1.5">
                <Loader2 className="h-3.5 w-3.5 animate-spin" />
                Saving…
              </span>
            )}
            {saveState === 'unsaved' && <span>Unsaved</span>}
            {saveState === 'saved' && activeDoc && (
              <span className="flex items-center gap-1 text-muted-foreground/60">
                <Check className="h-3.5 w-3.5" />
                Saved
              </span>
            )}
            {saveState === 'error' && (
              <button
                type="button"
                onClick={() => retrySaveRef.current?.()}
                className="flex items-center gap-1 rounded px-2 py-0.5 font-medium text-destructive hover:bg-destructive/10 cursor-pointer"
              >
                <AlertCircle className="h-3.5 w-3.5" />
                Save failed — Retry
              </button>
            )}
          </div>
        </header>

        {error && (
          <div className="flex items-center justify-between border-b border-destructive/25 bg-destructive/10 px-4 py-2 text-sm text-destructive">
            <span>{error}</span>
            <button
              type="button"
              onClick={() => setError(null)}
              className="text-xs font-medium underline cursor-pointer"
            >
              Dismiss
            </button>
          </div>
        )}

        <main className="min-h-0 flex-1 overflow-y-auto">
          {loadingDoc ? (
            <div className="mx-auto flex w-full max-w-[900px] items-center gap-2 px-6 py-16 text-sm text-muted-foreground sm:px-14 md:px-20">
              <Loader2 className="h-4 w-4 animate-spin" />
              Loading document…
            </div>
          ) : activeDoc && workspaceId ? (
            <DocumentEditor
              key={activeDoc.id}
              workspaceId={workspaceId}
              document={activeDoc}
              treeItems={treeItems}
              theme={theme}
              onTitleLiveChange={handleTitleLiveChange}
              onIconLiveChange={handleIconLiveChange}
              onSaveStateChange={handleSaveStateChange}
              onRegisterFlush={handleRegisterFlush}
              onNavigateInternal={(path) => {
                void navigateToInternalPath(path)
              }}
              onNavigateDoc={(targetDocId) => {
                void navigateToDoc(workspaceId, targetDocId)
              }}
              onCreateChild={(parentId) => {
                void handleCreateChild(parentId)
              }}
            />
          ) : (
            <div className="mx-auto w-full max-w-[900px] px-6 py-16 text-sm text-muted-foreground sm:px-14 md:px-20">
              Select a document from the sidebar.
            </div>
          )}
        </main>
      </div>

      {workspaceId && (
        <>
          <QuickSearchModal
            open={searchOpen}
            onOpenChange={setSearchOpen}
            workspaceId={workspaceId}
            workspaceName={activeWorkspace?.name ?? 'workspace'}
            treeItems={treeItems}
            onSelectDoc={(targetDocId) => {
              void navigateToDoc(workspaceId, targetDocId)
            }}
          />
          <TrashModal
            open={trashOpen}
            onOpenChange={setTrashOpen}
            workspaceId={workspaceId}
            workspaceName={activeWorkspace?.name ?? 'workspace'}
            onChanged={(remainingCount, restoredDoc) => {
              setTrashCount(remainingCount)
              if (restoredDoc) {
                void loadTree(workspaceId)
              }
            }}
          />
        </>
      )}

      <UserSettingsDialog
        open={userSettingsOpen}
        onOpenChange={setUserSettingsOpen}
        user={user}
        workspaces={workspaces}
        themePreference={themePreference}
        onThemePreferenceChange={onThemePreferenceChange}
        onLogout={handleSignOut}
        onDeleteAccount={handleDeleteEverything}
      />
    </div>
  )
}
