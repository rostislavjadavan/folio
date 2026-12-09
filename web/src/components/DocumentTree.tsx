import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  DndContext,
  DragOverlay,
  PointerSensor,
  pointerWithin,
  useDraggable,
  useDroppable,
  useSensor,
  useSensors,
  type CollisionDetection,
  type DragEndEvent,
  type DragMoveEvent,
  type DragOverEvent,
  type DragStartEvent,
} from '@dnd-kit/core'
import {
  ChevronDown,
  ChevronRight,
  Plus,
  Trash2,
} from 'lucide-react'
import type { DocumentTreeItem } from '@/api/client'
import { cn } from '@/lib/utils'
import { Dialog } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { DocumentIcon } from '@/components/DocumentIcon'

interface DocumentTreeProps {
  workspaceId: string
  items: DocumentTreeItem[]
  activeDocId?: string
  onSelect: (docId: string) => void
  onCreateChild: (parentId: string) => void
  onDelete: (doc: DocumentTreeItem) => void
  onMove: (docId: string, newParentId: string, position: number) => void
}

type DropKind = 'before' | 'inside' | 'after'

interface DropTarget {
  targetId: string
  kind: DropKind
}

// Pointer-first collision detection with small vertical gap snapping so moving
// smoothly across tree rows never loses the drop indicator between rows.
const treeCollisionDetection: CollisionDetection = (args) => {
  const pointerHits = pointerWithin(args)
  if (pointerHits.length > 0) {
    return pointerHits
  }
  const { pointerCoordinates, droppableContainers, droppableRects } = args
  if (!pointerCoordinates) return []

  let bestId: (typeof droppableContainers)[number]['id'] | null = null
  let bestContainer: (typeof droppableContainers)[number] | null = null
  let bestDist = 20 // max vertical gap snap in px

  for (const container of droppableContainers) {
    if (container.disabled) continue
    const rect = droppableRects.get(container.id)
    if (!rect) continue
    if (
      pointerCoordinates.x < rect.left - 24 ||
      pointerCoordinates.x > rect.right + 24
    ) {
      continue
    }
    const dist =
      pointerCoordinates.y < rect.top
        ? rect.top - pointerCoordinates.y
        : pointerCoordinates.y > rect.bottom
          ? pointerCoordinates.y - rect.bottom
          : 0
    if (dist < bestDist) {
      bestDist = dist
      bestId = container.id
      bestContainer = container
    }
  }

  return bestId && bestContainer
    ? [{ id: bestId, data: { droppableContainer: bestContainer, value: bestDist } }]
    : []
}

function loadExpanded(workspaceId: string): Record<string, boolean> {
  try {
    const raw = window.localStorage.getItem(`kibinotes:expanded:${workspaceId}`)
    return raw ? (JSON.parse(raw) as Record<string, boolean>) : {}
  } catch {
    return {}
  }
}

export function DocumentTree({
  workspaceId,
  items,
  activeDocId,
  onSelect,
  onCreateChild,
  onDelete,
  onMove,
}: DocumentTreeProps) {
  const [expanded, setExpanded] = useState<Record<string, boolean>>(() =>
    loadExpanded(workspaceId),
  )
  const [draggingId, setDraggingId] = useState<string | null>(null)
  const [dropTarget, setDropTarget] = useState<DropTarget | null>(null)
  const [pendingDelete, setPendingDelete] = useState<DocumentTreeItem | null>(null)
  const lastRevealedDocRef = useRef<string | null>(null)
  const pointerYRef = useRef<number | null>(null)
  const dropTargetRef = useRef<DropTarget | null>(null)
  const autoExpandTimerRef = useRef<number | null>(null)

  const sensors = useSensors(
    useSensor(PointerSensor, {
      activationConstraint: { distance: 5 },
    }),
  )

  const { root, byId, childrenByParent } = useMemo(() => {
    const map = new Map<string, DocumentTreeItem>()
    const children = new Map<string, DocumentTreeItem[]>()
    let rootNode: DocumentTreeItem | null = null

    for (const item of items) {
      map.set(item.id, item)
      if (item.isRoot) {
        rootNode = item
      } else if (item.parentId) {
        const list = children.get(item.parentId) ?? []
        list.push(item)
        children.set(item.parentId, list)
      }
    }
    for (const list of children.values()) {
      list.sort((a, b) => a.position - b.position || a.id.localeCompare(b.id))
    }
    return { root: rootNode, byId: map, childrenByParent: children }
  }, [items])

  // Auto-expand ancestors whenever navigating to a document (direct URL, Cmd+K, links).
  useEffect(() => {
    if (!activeDocId || lastRevealedDocRef.current === activeDocId) return
    const current = byId.get(activeDocId)
    if (!current) return
    lastRevealedDocRef.current = activeDocId

    const ancestorIds: string[] = []
    let parentId = current.parentId
    let guard = 0
    while (parentId && guard < 64) {
      ancestorIds.push(parentId)
      parentId = byId.get(parentId)?.parentId ?? null
      guard++
    }

    if (ancestorIds.length > 0) {
      setExpanded((prev) => {
        let changed = false
        const next = { ...prev }
        for (const id of ancestorIds) {
          if (next[id] !== true) {
            next[id] = true
            changed = true
          }
        }
        if (!changed) return prev
        try {
          window.localStorage.setItem(`kibinotes:expanded:${workspaceId}`, JSON.stringify(next))
        } catch {
          // ignore storage errors
        }
        return next
      })
    }

    window.requestAnimationFrame(() => {
      const el = document.querySelector(`[data-tree-doc-id="${CSS.escape(activeDocId)}"]`)
      el?.scrollIntoView({ block: 'nearest' })
    })
  }, [activeDocId, byId, workspaceId])

  const blockedDropIds = useMemo(() => {
    const set = new Set<string>()
    if (!draggingId) return set
    const stack = [draggingId]
    while (stack.length > 0) {
      const id = stack.pop()!
      if (set.has(id)) continue
      set.add(id)
      const kids = childrenByParent.get(id) ?? []
      for (const kid of kids) stack.push(kid.id)
    }
    return set
  }, [draggingId, childrenByParent])

  const countDescendants = (docId: string): number => {
    const kids = childrenByParent.get(docId) ?? []
    let total = kids.length
    for (const kid of kids) total += countDescendants(kid.id)
    return total
  }

  const toggleExpand = (node: DocumentTreeItem) => {
    setExpanded((prev) => {
      const current = prev[node.id] ?? node.isRoot
      const next = { ...prev, [node.id]: !current }
      try {
        window.localStorage.setItem(`kibinotes:expanded:${workspaceId}`, JSON.stringify(next))
      } catch {
        // ignore storage errors
      }
      return next
    })
  }

  const ensureExpanded = useCallback(
    (docId: string) => {
      setExpanded((prev) => {
        if (prev[docId] === true) return prev
        const next = { ...prev, [docId]: true }
        try {
          window.localStorage.setItem(`kibinotes:expanded:${workspaceId}`, JSON.stringify(next))
        } catch {
          // ignore
        }
        return next
      })
    },
    [workspaceId],
  )

  // Track live viewport pointer Y in capture phase while dragging so pointerYRef
  // is always updated before dnd-kit's PointerSensor fires onDragMove/onDragOver.
  useEffect(() => {
    if (!draggingId) {
      pointerYRef.current = null
      return
    }
    const onPointerMove = (e: PointerEvent) => {
      pointerYRef.current = e.clientY
    }
    window.addEventListener('pointermove', onPointerMove, { capture: true, passive: true })
    return () => {
      window.removeEventListener('pointermove', onPointerMove, { capture: true })
    }
  }, [draggingId])

  // Auto-expand a collapsed folder if the user hovers inside it for 600ms while dragging.
  useEffect(() => {
    if (autoExpandTimerRef.current !== null) {
      window.clearTimeout(autoExpandTimerRef.current)
      autoExpandTimerRef.current = null
    }
    if (!draggingId || !dropTarget || dropTarget.kind !== 'inside') return
    const targetNode = byId.get(dropTarget.targetId)
    if (!targetNode) return
    const kids = childrenByParent.get(targetNode.id) ?? []
    const isExpanded = expanded[targetNode.id] ?? targetNode.isRoot
    if (kids.length > 0 && !isExpanded) {
      autoExpandTimerRef.current = window.setTimeout(() => {
        ensureExpanded(targetNode.id)
      }, 600)
    }
    return () => {
      if (autoExpandTimerRef.current !== null) {
        window.clearTimeout(autoExpandTimerRef.current)
        autoExpandTimerRef.current = null
      }
    }
  }, [draggingId, dropTarget, byId, childrenByParent, expanded, ensureExpanded])

  const computeDropTarget = useCallback(
    (activeId: string, overId: string | null): DropTarget | null => {
      if (!overId || !activeId) return null
      const target = byId.get(overId)
      if (!target || target.id === activeId || blockedDropIds.has(target.id)) return null

      const rowEl = document.querySelector(
        `[data-tree-doc-id="${CSS.escape(target.id)}"]`,
      ) as HTMLElement | null
      const rect = rowEl?.getBoundingClientRect()
      const pointerY = pointerYRef.current

      const kids = childrenByParent.get(target.id) ?? []
      const isExpanded = expanded[target.id] ?? target.isRoot

      if (!rect || pointerY === null) {
        return { targetId: target.id, kind: 'inside' }
      }

      const ratio = (pointerY - rect.top) / Math.max(rect.height, 1)

      if (target.isRoot) {
        // Bottom edge of root inserts as first child when root is expanded with children.
        if (ratio > 0.72 && isExpanded && kids.length > 0) {
          const firstChild = kids[0]
          if (!blockedDropIds.has(firstChild.id)) {
            return { targetId: firstChild.id, kind: 'before' }
          }
          return null
        }
        return { targetId: target.id, kind: 'inside' }
      }

      if (ratio < 0.28) {
        return { targetId: target.id, kind: 'before' }
      }

      if (ratio > 0.72) {
        // If expanded with visible children, dropping at the bottom edge of the parent
        // lands between the parent and its first child (position 0 inside parent).
        if (isExpanded && kids.length > 0) {
          const firstChild = kids[0]
          if (!blockedDropIds.has(firstChild.id)) {
            return { targetId: firstChild.id, kind: 'before' }
          }
          return null
        }
        return { targetId: target.id, kind: 'after' }
      }

      return { targetId: target.id, kind: 'inside' }
    },
    [byId, blockedDropIds, childrenByParent, expanded],
  )

  const updateDropTarget = useCallback((next: DropTarget | null) => {
    dropTargetRef.current = next
    setDropTarget((prev) => {
      if (prev?.targetId === next?.targetId && prev?.kind === next?.kind) {
        return prev
      }
      return next
    })
  }, [])

  const handleDragStart = (event: DragStartEvent) => {
    const ev = event.activatorEvent
    if (ev && 'clientY' in ev && typeof ev.clientY === 'number') {
      pointerYRef.current = ev.clientY
    }
    setDraggingId(String(event.active.id))
    updateDropTarget(null)
  }

  const handleDragOver = (event: DragOverEvent) => {
    const overId = event.over ? String(event.over.id) : null
    updateDropTarget(computeDropTarget(String(event.active.id), overId))
  }

  const handleDragMove = (event: DragMoveEvent) => {
    const overId = event.over ? String(event.over.id) : null
    updateDropTarget(computeDropTarget(String(event.active.id), overId))
  }

  const handleDragCancel = () => {
    setDraggingId(null)
    updateDropTarget(null)
  }

  const handleDragEnd = (event: DragEndEvent) => {
    const activeId = String(event.active.id)
    const overId = event.over ? String(event.over.id) : null
    const resolved = dropTargetRef.current ?? computeDropTarget(activeId, overId)
    setDraggingId(null)
    updateDropTarget(null)

    if (!resolved) return

    const dragged = byId.get(activeId)
    const target = byId.get(resolved.targetId)
    if (!dragged || !target || dragged.isRoot) return
    if (blockedDropIds.has(target.id)) return

    if (resolved.kind === 'inside') {
      const targetKids = (childrenByParent.get(target.id) ?? []).filter(
        (c) => c.id !== dragged.id,
      )
      ensureExpanded(target.id)
      onMove(dragged.id, target.id, targetKids.length)
      return
    }

    // Reorder before or after target within target.parentId.
    if (!target.parentId) return
    const currentSiblings = childrenByParent.get(target.parentId) ?? []
    const siblingsWithoutDragged = currentSiblings.filter((c) => c.id !== dragged.id)
    const targetIdx = siblingsWithoutDragged.findIndex((c) => c.id === target.id)
    if (targetIdx === -1) return
    const position = resolved.kind === 'before' ? targetIdx : targetIdx + 1

    // Skip no-op drop when already in the exact same parent & position.
    if (dragged.parentId === target.parentId) {
      const currentIdx = currentSiblings.findIndex((c) => c.id === dragged.id)
      if (currentIdx === position) return
    }

    onMove(dragged.id, target.parentId, position)
  }

  const draggingItem = draggingId ? byId.get(draggingId) : null
  const pendingDescendantCount = pendingDelete ? countDescendants(pendingDelete.id) : 0

  if (!root) {
    return (
      <div className="px-3 py-4 text-xs text-muted-foreground">Loading pages…</div>
    )
  }

  return (
    <>
      <DndContext
        sensors={sensors}
        collisionDetection={treeCollisionDetection}
        onDragStart={handleDragStart}
        onDragOver={handleDragOver}
        onDragMove={handleDragMove}
        onDragEnd={handleDragEnd}
        onDragCancel={handleDragCancel}
      >
        <div className="space-y-0.5 px-2 pb-6">
          <TreeNode
            node={root}
            depth={0}
            childrenByParent={childrenByParent}
            expanded={expanded}
            activeDocId={activeDocId}
            draggingId={draggingId}
            dropTarget={dropTarget}
            blockedDropIds={blockedDropIds}
            onToggle={toggleExpand}
            onSelect={onSelect}
            onCreateChild={(parentId) => {
              ensureExpanded(parentId)
              onCreateChild(parentId)
            }}
            onRequestDelete={(doc) => {
              const kidsCount = countDescendants(doc.id)
              if (kidsCount > 0) {
                setPendingDelete(doc)
              } else {
                onDelete(doc)
              }
            }}
          />
        </div>

        <DragOverlay dropAnimation={null}>
          {draggingItem ? (
            <div className="pointer-events-none flex items-center gap-1.5 rounded-md border bg-popover/75 px-2.5 py-1.5 text-sm font-medium text-popover-foreground opacity-60 shadow-md">
              <DocumentIcon icon={draggingItem.icon} isRoot={draggingItem.isRoot} />
              <span className="max-w-[180px] truncate">{draggingItem.title}</span>
            </div>
          ) : null}
        </DragOverlay>
      </DndContext>

      <Dialog
        open={Boolean(pendingDelete)}
        onOpenChange={(open) => {
          if (!open) setPendingDelete(null)
        }}
        title="Move page and subpages to Trash?"
        description={
          pendingDelete
            ? `"${pendingDelete.title}" has ${pendingDescendantCount} nested ${pendingDescendantCount === 1 ? 'page' : 'pages'}. They will be moved to Trash and permanently deleted after 30 days.`
            : undefined
        }
      >
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={() => setPendingDelete(null)}>
            Cancel
          </Button>
          <Button
            variant="destructive"
            onClick={() => {
              if (pendingDelete) {
                onDelete(pendingDelete)
                setPendingDelete(null)
              }
            }}
          >
            Move to Trash
          </Button>
        </div>
      </Dialog>
    </>
  )
}

interface TreeNodeProps {
  node: DocumentTreeItem
  depth: number
  childrenByParent: Map<string, DocumentTreeItem[]>
  expanded: Record<string, boolean>
  activeDocId?: string
  draggingId: string | null
  dropTarget: DropTarget | null
  blockedDropIds: Set<string>
  onToggle: (node: DocumentTreeItem) => void
  onSelect: (id: string) => void
  onCreateChild: (parentId: string) => void
  onRequestDelete: (doc: DocumentTreeItem) => void
}

function TreeNode({
  node,
  depth,
  childrenByParent,
  expanded,
  activeDocId,
  draggingId,
  dropTarget,
  blockedDropIds,
  onToggle,
  onSelect,
  onCreateChild,
  onRequestDelete,
}: TreeNodeProps) {
  const kids = childrenByParent.get(node.id) ?? []
  const hasChildren = kids.length > 0
  const isExpanded = expanded[node.id] ?? node.isRoot
  const isActive = activeDocId === node.id
  const isDragging = draggingId === node.id
  const isBlocked = blockedDropIds.has(node.id)

  const { attributes, listeners, setNodeRef: setDragRef } = useDraggable({
    id: node.id,
    disabled: node.isRoot,
  })

  const { setNodeRef: setDropRef } = useDroppable({
    id: node.id,
    disabled: isBlocked,
  })

  const isTarget = Boolean(draggingId) && !isBlocked && dropTarget?.targetId === node.id
  const isOverBefore = isTarget && dropTarget?.kind === 'before'
  const isOverInside = isTarget && dropTarget?.kind === 'inside'
  const isOverAfter = isTarget && dropTarget?.kind === 'after'

  const paddingLeft = 6 + depth * 12

  return (
    <div className={cn(isDragging && 'opacity-40')}>
      <div
        ref={(el) => {
          setDragRef(el)
          setDropRef(el)
        }}
        data-tree-doc-id={node.id}
        style={{ paddingLeft }}
        className={cn(
          'group relative flex items-center gap-1.5 rounded-md py-[5px] pr-1.5 text-[13.5px] leading-[1.35] transition-colors select-none',
          isActive
            ? 'bg-accent/90 font-medium text-foreground'
            : 'text-foreground/78 hover:bg-accent/55 hover:text-foreground',
          isOverInside && 'bg-blue-500/12 ring-2 ring-inset ring-blue-500/80',
        )}
      >
        {isOverBefore && (
          <div
            style={{ left: paddingLeft, right: 6 }}
            className="pointer-events-none absolute top-0 z-20 flex -translate-y-1/2 items-center"
          >
            <span className="-ml-1 h-2 w-2 shrink-0 rounded-full border-2 border-blue-500 bg-background" />
            <span className="h-[2px] flex-1 rounded-full bg-blue-500" />
          </div>
        )}
        {hasChildren ? (
          <button
            type="button"
            onClick={(e) => {
              e.stopPropagation()
              onToggle(node)
            }}
            aria-label={isExpanded ? 'Collapse section' : 'Expand section'}
            title={isExpanded ? 'Collapse' : 'Expand'}
            className="relative flex h-5 w-5 shrink-0 items-center justify-center rounded-sm text-muted-foreground hover:bg-background/80 hover:text-foreground cursor-pointer"
          >
            <DocumentIcon
              icon={node.icon}
              isRoot={node.isRoot}
              className="transition-opacity group-hover:opacity-0"
            />
            {isExpanded ? (
              <ChevronDown className="absolute h-3.5 w-3.5 opacity-0 transition-opacity group-hover:opacity-100" />
            ) : (
              <ChevronRight className="absolute h-3.5 w-3.5 opacity-0 transition-opacity group-hover:opacity-100" />
            )}
          </button>
        ) : (
          <span className="flex h-5 w-5 shrink-0 items-center justify-center text-muted-foreground">
            <DocumentIcon icon={node.icon} isRoot={node.isRoot} />
          </span>
        )}

        <button
          type="button"
          {...(!node.isRoot ? listeners : {})}
          {...(!node.isRoot ? attributes : {})}
          onClick={() => onSelect(node.id)}
          title={node.title || 'Untitled'}
          className={cn(
            'min-w-0 flex-1 truncate text-left cursor-pointer',
            !node.isRoot && 'active:cursor-grabbing',
          )}
        >
          {node.title || 'Untitled'}
        </button>

        <div className="hidden shrink-0 items-center gap-0.5 group-hover:flex group-focus-within:flex">
          <button
            type="button"
            title="Add subpage"
            aria-label={`Add subpage under ${node.title}`}
            onClick={(e) => {
              e.stopPropagation()
              onCreateChild(node.id)
            }}
            className="flex h-5 w-5 items-center justify-center rounded-sm text-muted-foreground hover:bg-background hover:text-foreground cursor-pointer"
          >
            <Plus className="h-3.5 w-3.5" />
          </button>
          {!node.isRoot && (
            <button
              type="button"
              title="Move to Trash"
              aria-label={`Delete ${node.title}`}
              onClick={(e) => {
                e.stopPropagation()
                onRequestDelete(node)
              }}
              className="flex h-5 w-5 items-center justify-center rounded-sm text-muted-foreground hover:bg-destructive/15 hover:text-destructive cursor-pointer"
            >
              <Trash2 className="h-3.5 w-3.5" />
            </button>
          )}
        </div>

        {isOverAfter && (
          <div
            style={{ left: paddingLeft, right: 6 }}
            className="pointer-events-none absolute bottom-0 z-20 flex translate-y-1/2 items-center"
          >
            <span className="-ml-1 h-2 w-2 shrink-0 rounded-full border-2 border-blue-500 bg-background" />
            <span className="h-[2px] flex-1 rounded-full bg-blue-500" />
          </div>
        )}
      </div>

      {hasChildren && isExpanded && (
        <div>
          {kids.map((child) => (
            <TreeNode
              key={child.id}
              node={child}
              depth={depth + 1}
              childrenByParent={childrenByParent}
              expanded={expanded}
              activeDocId={activeDocId}
              draggingId={draggingId}
              dropTarget={dropTarget}
              blockedDropIds={blockedDropIds}
              onToggle={onToggle}
              onSelect={onSelect}
              onCreateChild={onCreateChild}
              onRequestDelete={onRequestDelete}
            />
          ))}
        </div>
      )}
    </div>
  )
}
