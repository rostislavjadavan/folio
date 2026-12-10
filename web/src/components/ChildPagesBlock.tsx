import { useContext, useEffect, useMemo, useRef, useState } from 'react'
import { createReactBlockSpec } from '@blocknote/react'
import {
  ArrowLeft,
  Check,
  Palette,
  Plus,
  Search,
  SlidersHorizontal,
} from 'lucide-react'
import { CALLOUT_COLORS } from '@/components/CalloutBlock'
import { DocumentIcon } from '@/components/DocumentIcon'
import { PageLinkContext } from '@/components/PageLinkInline'
import { filterAndRankPages } from '@/lib/pageSearch'
import { cn } from '@/lib/utils'

export const CHILD_PAGES_COLORS = [
  { id: 'transparent', label: 'Transparent', swatch: 'transparent' },
  ...CALLOUT_COLORS,
] as const

export type ChildPagesColorId = (typeof CHILD_PAGES_COLORS)[number]['id']

const CHILD_PAGES_COLOR_VALUES = [
  'transparent',
  'gray',
  'default',
  'brown',
  'red',
  'orange',
  'yellow',
  'green',
  'blue',
  'purple',
  'pink',
] as const

const VALID_CHILD_PAGES_COLORS = new Set<string>(CHILD_PAGES_COLOR_VALUES)

function parseExcludedIds(raw: string): Set<string> {
  if (!raw) return new Set()
  return new Set(
    raw
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean),
  )
}

function serializeExcludedIds(ids: Set<string>): string {
  return Array.from(ids).filter(Boolean).join(',')
}

export const ChildPagesBlock = createReactBlockSpec(
  {
    type: 'childPages',
    propSchema: {
      sourceDocId: { default: '' },
      backgroundColor: {
        default: 'transparent' as const,
        values: CHILD_PAGES_COLOR_VALUES,
      },
      excludedDocIds: { default: '' },
    },
    content: 'none',
  },
  {
    parse: (el) => {
      const container = el.classList.contains('kibinotes-child-pages')
        ? el
        : el.querySelector('.kibinotes-child-pages')
      if (!container) return undefined
      const rawBg = container.getAttribute('data-background-color') ?? 'transparent'
      const backgroundColor = VALID_CHILD_PAGES_COLORS.has(rawBg)
        ? (rawBg as ChildPagesColorId)
        : 'transparent'
      const sourceDocId = container.getAttribute('data-source-doc-id') ?? ''
      const excludedDocIds = container.getAttribute('data-excluded-doc-ids') ?? ''
      return { sourceDocId, backgroundColor, excludedDocIds }
    },
    render: ({ block, editor }) => {
      const { currentDocId, treeItems, treeById, onNavigateDoc, onCreateChild } =
        useContext(PageLinkContext)

      const [openMenu, setOpenMenu] = useState<'none' | 'settings' | 'color'>('none')
      const [pickingSource, setPickingSource] = useState(false)
      const [sourceQuery, setSourceQuery] = useState('')
      const controlsRef = useRef<HTMLDivElement>(null)
      const searchInputRef = useRef<HTMLInputElement>(null)

      const rawSourceId = (block.props.sourceDocId || '').trim()
      const effectiveSourceId = rawSourceId || currentDocId
      const isCustomSource = Boolean(rawSourceId && rawSourceId !== currentDocId)
      const bgColor = (block.props.backgroundColor || 'transparent') as ChildPagesColorId
      const isTransparent = bgColor === 'transparent'

      const sourceDoc = effectiveSourceId ? treeById.get(effectiveSourceId) : undefined
      const sourceMissing = Boolean(isCustomSource && treeItems.length > 0 && !sourceDoc)

      const excludedSet = useMemo(
        () => parseExcludedIds(block.props.excludedDocIds || ''),
        [block.props.excludedDocIds],
      )

      const directChildren = useMemo(() => {
        if (!effectiveSourceId || sourceMissing) return []
        return treeItems
          .filter((item) => item.parentId === effectiveSourceId)
          .sort((a, b) => a.position - b.position || a.title.localeCompare(b.title))
      }, [treeItems, effectiveSourceId, sourceMissing])

      const visibleChildren = useMemo(
        () => directChildren.filter((child) => !excludedSet.has(child.id)),
        [directChildren, excludedSet],
      )

      const sourceCandidates = useMemo(() => {
        if (!pickingSource) return []
        return filterAndRankPages(treeItems, treeById, sourceQuery, currentDocId)
      }, [pickingSource, sourceQuery, treeItems, currentDocId, treeById])

      const showThisPageCandidate = useMemo(() => {
        if (!pickingSource) return false
        const terms = sourceQuery
          .trim()
          .toLowerCase()
          .split(/\s+/)
          .filter(Boolean)
        if (terms.length === 0) return true
        const currentTitle = treeById.get(currentDocId)?.title ?? ''
        const searchKey = `this page current ${currentTitle}`.toLowerCase()
        return terms.every((t) => searchKey.includes(t))
      }, [pickingSource, sourceQuery, treeById, currentDocId])

      useEffect(() => {
        if (openMenu === 'none') return
        const onMouseDown = (e: MouseEvent) => {
          if (controlsRef.current && !controlsRef.current.contains(e.target as Node)) {
            setOpenMenu('none')
            setPickingSource(false)
            setSourceQuery('')
          }
        }
        const onKeyDown = (e: KeyboardEvent) => {
          if (e.key === 'Escape') {
            if (pickingSource) {
              setPickingSource(false)
              setSourceQuery('')
            } else {
              setOpenMenu('none')
            }
          }
        }
        document.addEventListener('mousedown', onMouseDown)
        window.addEventListener('keydown', onKeyDown)
        return () => {
          document.removeEventListener('mousedown', onMouseDown)
          window.removeEventListener('keydown', onKeyDown)
        }
      }, [openMenu, pickingSource])

      useEffect(() => {
        if (openMenu === 'settings' && pickingSource) {
          window.setTimeout(() => searchInputRef.current?.focus(), 0)
        }
      }, [openMenu, pickingSource])

      const selectColor = (next: ChildPagesColorId) => {
        editor.updateBlock(block, {
          props: { backgroundColor: next },
        })
        setOpenMenu('none')
      }

      const toggleChildVisibility = (childId: string) => {
        const next = new Set(excludedSet)
        if (next.has(childId)) {
          next.delete(childId)
        } else {
          next.add(childId)
        }
        editor.updateBlock(block, {
          props: { excludedDocIds: serializeExcludedIds(next) },
        })
      }

      const showAllChildren = () => {
        const next = new Set(excludedSet)
        for (const child of directChildren) {
          next.delete(child.id)
        }
        editor.updateBlock(block, {
          props: { excludedDocIds: serializeExcludedIds(next) },
        })
      }

      const hideAllChildren = () => {
        const next = new Set(excludedSet)
        for (const child of directChildren) {
          next.add(child.id)
        }
        editor.updateBlock(block, {
          props: { excludedDocIds: serializeExcludedIds(next) },
        })
      }

      const selectSourceDoc = (nextSourceDocId: string) => {
        const normalized = nextSourceDocId === currentDocId ? '' : nextSourceDocId
        const changed = normalized !== rawSourceId
        editor.updateBlock(block, {
          props: {
            sourceDocId: normalized,
            ...(changed ? { excludedDocIds: '' } : {}),
          },
        })
        setPickingSource(false)
        setSourceQuery('')
      }

      const openSettings = (startPickingSource = false) => {
        setOpenMenu('settings')
        setPickingSource(startPickingSource)
        setSourceQuery('')
      }

      const hasHiddenChildren = visibleChildren.length < directChildren.length

      return (
        <div
          contentEditable={false}
          className="kibinotes-child-pages-wrap group/childpages relative w-fit max-w-full select-none"
        >
          {editor.isEditable && (
            <div
              ref={controlsRef}
              onMouseDown={(e) => e.stopPropagation()}
              className={cn(
                'bn-drag-exclude absolute bottom-full left-0 z-20 pb-1 transition-opacity',
                openMenu !== 'none'
                  ? 'opacity-100'
                  : 'pointer-events-none opacity-0 group-hover/childpages:pointer-events-auto group-hover/childpages:opacity-100 focus-within:pointer-events-auto focus-within:opacity-100',
              )}
            >
              <div className="flex items-center gap-0.5 rounded-md border border-border/75 bg-background/95 p-0.5 shadow-xs backdrop-blur-xs">
                {effectiveSourceId && !sourceMissing && (
                  <button
                    type="button"
                    title={
                      isCustomSource && sourceDoc
                        ? `New subpage under ${sourceDoc.title || 'Untitled'}`
                        : 'New subpage'
                    }
                    aria-label="Add new subpage"
                    onClick={(e) => {
                      e.stopPropagation()
                      setOpenMenu('none')
                      onCreateChild(effectiveSourceId)
                    }}
                    className="flex h-6 w-6 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-accent hover:text-foreground cursor-pointer"
                  >
                    <Plus className="h-3.5 w-3.5" />
                  </button>
                )}

                <button
                  type="button"
                  title="Configure pages & source"
                  aria-label="Configure child pages"
                  aria-expanded={openMenu === 'settings'}
                  onClick={(e) => {
                    e.stopPropagation()
                    if (openMenu === 'settings') {
                      setOpenMenu('none')
                      setPickingSource(false)
                      setSourceQuery('')
                    } else {
                      openSettings(false)
                    }
                  }}
                  className={cn(
                    'flex h-6 w-6 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-accent hover:text-foreground cursor-pointer',
                    openMenu === 'settings' && 'bg-accent text-foreground',
                  )}
                >
                  <SlidersHorizontal className="h-3.5 w-3.5" />
                </button>

                <button
                  type="button"
                  title="Change background color"
                  aria-label="Change child pages background color"
                  aria-expanded={openMenu === 'color'}
                  onClick={(e) => {
                    e.stopPropagation()
                    setPickingSource(false)
                    setOpenMenu((prev) => (prev === 'color' ? 'none' : 'color'))
                  }}
                  className={cn(
                    'flex h-6 w-6 items-center justify-center rounded text-muted-foreground transition-colors hover:bg-accent hover:text-foreground cursor-pointer',
                    openMenu === 'color' && 'bg-accent text-foreground',
                  )}
                >
                  <Palette className="h-3.5 w-3.5" />
                </button>
              </div>

              {openMenu === 'color' && (
                <div
                  role="radiogroup"
                  aria-label="Child pages background color"
                  className="absolute left-0 top-full mt-1 grid w-max grid-cols-6 gap-2 rounded-lg border bg-popover p-2 shadow-md"
                >
                  {CHILD_PAGES_COLORS.map((c) => {
                    const selected = bgColor === c.id
                    const isNone = c.id === 'transparent'
                    return (
                      <button
                        key={c.id}
                        type="button"
                        role="radio"
                        aria-checked={selected}
                        title={c.label}
                        aria-label={`${c.label} background`}
                        onClick={(e) => {
                          e.stopPropagation()
                          selectColor(c.id)
                        }}
                        style={isNone ? undefined : { backgroundColor: c.swatch }}
                        className={cn(
                          'relative h-5 w-5 rounded-full border border-foreground/20 transition-transform cursor-pointer overflow-hidden',
                          isNone && 'bg-background',
                          selected
                            ? 'scale-110 ring-2 ring-ring ring-offset-2 ring-offset-popover'
                            : 'hover:scale-105',
                        )}
                      >
                        {isNone && (
                          <span className="absolute inset-0 flex items-center justify-center">
                            <span className="h-0.5 w-6 -rotate-45 bg-destructive/75" />
                          </span>
                        )}
                      </button>
                    )
                  })}
                </div>
              )}

              {openMenu === 'settings' && (
                <div className="absolute left-0 top-full mt-1 w-72 max-w-[min(18rem,calc(100vw-2rem))] rounded-lg border bg-popover text-popover-foreground shadow-md">
                  {pickingSource ? (
                    <div className="p-2">
                      <div className="mb-2 flex items-center gap-1.5">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation()
                            setPickingSource(false)
                            setSourceQuery('')
                          }}
                          aria-label="Back to settings"
                          className="flex h-6 w-6 items-center justify-center rounded text-muted-foreground hover:bg-accent hover:text-foreground cursor-pointer"
                        >
                          <ArrowLeft className="h-3.5 w-3.5" />
                        </button>
                        <span className="text-xs font-medium">Source page</span>
                      </div>

                      <div className="relative mb-2">
                        <Search className="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
                        <input
                          ref={searchInputRef}
                          type="text"
                          value={sourceQuery}
                          onChange={(e) => setSourceQuery(e.target.value)}
                          placeholder="Search pages…"
                          className="h-7 w-full rounded-md border border-input bg-background pl-7 pr-2 text-xs text-foreground outline-none placeholder:text-muted-foreground focus:border-ring"
                        />
                      </div>

                      <div className="max-h-52 overflow-y-auto space-y-0.5">
                        {showThisPageCandidate && (
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation()
                              selectSourceDoc('')
                            }}
                            className={cn(
                              'flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors hover:bg-accent cursor-pointer',
                              !isCustomSource && 'bg-accent/60 font-medium',
                            )}
                          >
                            <span className="flex min-w-0 items-center gap-1.5">
                              <DocumentIcon
                                icon={treeById.get(currentDocId)?.icon}
                                isRoot={treeById.get(currentDocId)?.isRoot}
                                className="size-3.5 shrink-0"
                              />
                              <span className="truncate">This page</span>
                            </span>
                            {!isCustomSource && (
                              <Check className="h-3.5 w-3.5 shrink-0 text-foreground" />
                            )}
                          </button>
                        )}

                        {sourceCandidates.map(({ item, path }) => {
                          const isSelected = isCustomSource && rawSourceId === item.id
                          return (
                            <button
                              key={item.id}
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation()
                                selectSourceDoc(item.id)
                              }}
                              className={cn(
                                'flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-xs transition-colors hover:bg-accent cursor-pointer',
                                isSelected && 'bg-accent/60 font-medium',
                              )}
                            >
                              <span className="flex min-w-0 items-start gap-1.5">
                                <DocumentIcon
                                  icon={item.icon}
                                  isRoot={item.isRoot}
                                  className="mt-0.5 size-3.5 shrink-0"
                                />
                                <span className="min-w-0">
                                  <span className="block truncate">
                                    {item.title || 'Untitled'}
                                  </span>
                                  {path && (
                                    <span className="block truncate text-[10px] text-muted-foreground">
                                      {path}
                                    </span>
                                  )}
                                </span>
                              </span>
                              {isSelected && (
                                <Check className="h-3.5 w-3.5 shrink-0 text-foreground" />
                              )}
                            </button>
                          )
                        })}

                        {!showThisPageCandidate && sourceCandidates.length === 0 && (
                          <div className="px-2 py-4 text-center text-xs text-muted-foreground">
                            No matching pages
                          </div>
                        )}
                      </div>
                    </div>
                  ) : (
                    <div>
                      <div className="flex items-center justify-between gap-2 border-b border-border/70 px-2.5 py-2">
                        <div className="min-w-0">
                          <div className="text-[10px] font-medium uppercase tracking-wider text-muted-foreground">
                            Source page
                          </div>
                          <div className="mt-0.5 flex items-center gap-1.5 text-xs font-medium text-foreground">
                            {sourceMissing ? (
                              <span className="truncate text-muted-foreground italic">
                                Missing page
                              </span>
                            ) : (
                              <>
                                <DocumentIcon
                                  icon={sourceDoc?.icon}
                                  isRoot={sourceDoc?.isRoot}
                                  className="size-3.5 shrink-0"
                                />
                                <span className="truncate">
                                  {isCustomSource
                                    ? sourceDoc?.title || 'Untitled'
                                    : 'This page'}
                                </span>
                              </>
                            )}
                          </div>
                        </div>
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation()
                            setPickingSource(true)
                            setSourceQuery('')
                          }}
                          className="shrink-0 rounded-md border border-border px-2 py-1 text-[11px] font-medium text-muted-foreground transition-colors hover:bg-accent hover:text-foreground cursor-pointer"
                        >
                          Change
                        </button>
                      </div>

                      <div className="p-2">
                        <div className="mb-1.5 flex items-center justify-between px-1">
                          <span className="text-[11px] font-medium text-muted-foreground">
                            Pages
                            {directChildren.length > 0 && (
                              <span className="ml-1 font-normal">
                                ({visibleChildren.length}/{directChildren.length})
                              </span>
                            )}
                          </span>
                          {directChildren.length > 0 && (
                            <button
                              type="button"
                              onClick={(e) => {
                                e.stopPropagation()
                                if (hasHiddenChildren) {
                                  showAllChildren()
                                } else {
                                  hideAllChildren()
                                }
                              }}
                              className="text-[11px] text-muted-foreground transition-colors hover:text-foreground cursor-pointer"
                            >
                              {hasHiddenChildren ? 'Show all' : 'Hide all'}
                            </button>
                          )}
                        </div>

                        {sourceMissing ? (
                          <div className="px-1 py-2 text-xs text-muted-foreground">
                            Selected source page was deleted or moved to Trash.
                          </div>
                        ) : directChildren.length === 0 ? (
                          <div className="px-1 py-2 text-xs text-muted-foreground">
                            No subpages under this page yet.
                          </div>
                        ) : (
                          <div className="max-h-56 overflow-y-auto space-y-0.5">
                            {directChildren.map((child) => {
                              const checked = !excludedSet.has(child.id)
                              return (
                                <label
                                  key={child.id}
                                  className="flex items-center gap-2 rounded-md px-1.5 py-1 text-xs transition-colors hover:bg-accent/70 cursor-pointer"
                                >
                                  <input
                                    type="checkbox"
                                    checked={checked}
                                    onChange={() => toggleChildVisibility(child.id)}
                                    className="h-3.5 w-3.5 shrink-0 accent-primary cursor-pointer"
                                  />
                                  <DocumentIcon
                                    icon={child.icon}
                                    isRoot={child.isRoot}
                                    className="size-3.5 shrink-0"
                                  />
                                  <span
                                    className={cn(
                                      'truncate',
                                      !checked && 'text-muted-foreground',
                                    )}
                                  >
                                    {child.title || 'Untitled'}
                                  </span>
                                </label>
                              )
                            })}
                          </div>
                        )}
                      </div>
                    </div>
                  )}
                </div>
              )}
            </div>
          )}

          <div
            className={cn(
              'kibinotes-child-pages w-fit max-w-full transition-colors',
              isTransparent ? 'py-0.5' : 'rounded-lg px-2.5 py-2',
            )}
            data-background-color={bgColor}
            data-source-doc-id={rawSourceId}
            data-excluded-doc-ids={block.props.excludedDocIds || ''}
          >
            {sourceMissing ? (
              <div className="flex items-center gap-2 text-sm text-muted-foreground">
                <span>Source page not found</span>
                {editor.isEditable && (
                  <button
                    type="button"
                    onMouseDown={(e) => e.stopPropagation()}
                    onClick={(e) => {
                      e.stopPropagation()
                      openSettings(true)
                    }}
                    className="rounded px-1.5 py-0.5 text-xs font-medium text-foreground underline underline-offset-2 hover:bg-accent cursor-pointer"
                  >
                    Choose page
                  </button>
                )}
              </div>
            ) : directChildren.length === 0 ? (
              <div className="flex items-center gap-2 text-sm text-muted-foreground">
                <span>No subpages yet</span>
                {editor.isEditable && effectiveSourceId && (
                  <button
                    type="button"
                    onMouseDown={(e) => e.stopPropagation()}
                    onClick={(e) => {
                      e.stopPropagation()
                      onCreateChild(effectiveSourceId)
                    }}
                    className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-xs font-medium text-foreground/80 transition-colors hover:bg-foreground/[0.06] hover:text-foreground cursor-pointer"
                  >
                    <Plus className="h-3 w-3" />
                    New subpage
                  </button>
                )}
              </div>
            ) : visibleChildren.length === 0 ? (
              <div className="flex items-center gap-2 text-sm text-muted-foreground">
                <span>
                  All {directChildren.length}{' '}
                  {directChildren.length === 1 ? 'subpage' : 'subpages'} hidden
                </span>
                {editor.isEditable && (
                  <button
                    type="button"
                    onMouseDown={(e) => e.stopPropagation()}
                    onClick={(e) => {
                      e.stopPropagation()
                      openSettings(false)
                    }}
                    className="rounded px-1.5 py-0.5 text-xs font-medium text-foreground underline underline-offset-2 hover:bg-accent cursor-pointer"
                  >
                    Manage
                  </button>
                )}
              </div>
            ) : (
              <ul className="flex flex-col gap-0.5 list-none m-0 p-0">
                {visibleChildren.map((child) => (
                  <li key={child.id} className="m-0 p-0 max-w-full">
                    <button
                      type="button"
                      onMouseDown={(e) => e.stopPropagation()}
                      onClick={(e) => {
                        e.preventDefault()
                        e.stopPropagation()
                        onNavigateDoc(child.id)
                      }}
                      title={`Open ${child.title || 'Untitled'}`}
                      className={cn(
                        'flex max-w-full items-center gap-2 rounded-md px-1.5 py-1 text-left text-[0.95rem] leading-snug text-foreground/90 transition-colors hover:bg-foreground/[0.06] hover:text-foreground cursor-pointer',
                        isTransparent && '-mx-1.5',
                      )}
                    >
                      <DocumentIcon
                        icon={child.icon}
                        isRoot={child.isRoot}
                        className="size-4 shrink-0"
                      />
                      <span className="truncate">{child.title || 'Untitled'}</span>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      )
    },
  },
)
