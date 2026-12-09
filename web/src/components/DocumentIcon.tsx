import { useEffect, useMemo, useRef, useState } from 'react'
import { Icon, addCollection } from '@iconify/react/offline'
import type { IconifyJSON } from '@iconify/types'
import { FileText, Home, Loader2, Search, X } from 'lucide-react'
import { cn } from '@/lib/utils'

export type IconCollectionId = 'emoji' | 'fluent' | 'lucide' | 'streamline' | 'logos'
export type IconTabId = 'emoji' | 'fluent' | 'lucide' | 'tech'

export interface IconEntry {
  collection: IconCollectionId
  name: string
  label: string
  searchKey: string
  emoji?: string
  group?: string
}

interface IconTabMeta {
  id: IconTabId
  label: string
  collections: IconCollectionId[]
  placeholder: string
}

const ICON_TABS: IconTabMeta[] = [
  {
    id: 'emoji',
    label: 'Emoji',
    collections: ['emoji'],
    placeholder: 'Search emojis (e.g. rocket, fire, folder, heart)…',
  },
  {
    id: 'fluent',
    label: 'Fluent',
    collections: ['fluent'],
    placeholder: 'Search color icons (e.g. books, rocket, folder)…',
  },
  {
    id: 'lucide',
    label: 'Simple',
    collections: ['lucide'],
    placeholder: 'Search simple icons (e.g. server, motherboard, star)…',
  },
  {
    id: 'tech',
    label: 'Tech',
    collections: ['streamline', 'logos'],
    placeholder: 'Search hardware & logos (e.g. ethernet, server, motherboard, docker)…',
  },
]

const EMOJI_FONT_FAMILY =
  "'Apple Color Emoji', 'Segoe UI Emoji', 'Segoe UI Symbol', 'Noto Color Emoji', sans-serif"

const EMOJI_CATEGORIES = [
  { id: 'all', label: 'All emojis', glyph: '★' },
  { id: 'smileys_emotion', label: 'Smileys & Emotion', glyph: '😀' },
  { id: 'people_body', label: 'People & Body', glyph: '👋' },
  { id: 'animals_nature', label: 'Animals & Nature', glyph: '🌿' },
  { id: 'food_drink', label: 'Food & Drink', glyph: '🍕' },
  { id: 'travel_places', label: 'Travel & Places', glyph: '🚀' },
  { id: 'activities', label: 'Activities', glyph: '⚽' },
  { id: 'objects', label: 'Objects', glyph: '💡' },
  { id: 'symbols', label: 'Symbols', glyph: '❤️' },
  { id: 'flags', label: 'Flags', glyph: '🏁' },
] as const

type EmojiCategoryId = (typeof EMOJI_CATEGORIES)[number]['id']

const COLLECTION_PREFIX: Record<Exclude<IconCollectionId, 'emoji'>, string> = {
  fluent: 'fluent-emoji-flat',
  lucide: 'lucide',
  streamline: 'streamline-ultimate-color',
  logos: 'logos',
}

export const SIMPLE_COLORS = [
  { id: 'default', label: 'Default', className: 'text-foreground', swatch: 'bg-foreground' },
  { id: 'gray', label: 'Gray', className: 'text-zinc-500 dark:text-zinc-400', swatch: 'bg-zinc-500' },
  { id: 'red', label: 'Red', className: 'text-red-500', swatch: 'bg-red-500' },
  { id: 'orange', label: 'Orange', className: 'text-orange-500', swatch: 'bg-orange-500' },
  { id: 'amber', label: 'Yellow', className: 'text-amber-500', swatch: 'bg-amber-500' },
  { id: 'green', label: 'Green', className: 'text-emerald-500', swatch: 'bg-emerald-500' },
  { id: 'blue', label: 'Blue', className: 'text-blue-500', swatch: 'bg-blue-500' },
  { id: 'purple', label: 'Purple', className: 'text-purple-500', swatch: 'bg-purple-500' },
] as const

type SimpleColorId = (typeof SIMPLE_COLORS)[number]['id']

const COLOR_CLASS_MAP: Record<string, string> = Object.fromEntries(
  SIMPLE_COLORS.map((c) => [c.id, c.className]),
)

const SKIN_TONE_SUFFIX_RE = /-(light|medium-light|medium|medium-dark|dark)$/

// Extra search aliases so hardware/homelab queries find the right icons effortlessly.
const SEARCH_ALIASES: Record<string, string> = {
  'microchip-board': 'motherboard mainboard pcb circuit hardware',
  'computer-chip-32': 'cpu processor chip hardware',
  'computer-chip-core': 'cpu processor core chip hardware',
  'computer-chip-flash': 'cpu ram memory flash chip hardware',
  'ethernet-port': 'ethernet lan rj45 cable network port',
  'hard-drive-1': 'hdd ssd disk storage drive nas',
  'harddrive-download-2': 'hdd ssd disk storage backup drive',
  'flash-drive': 'usb thumb drive stick storage',
  'desktop-computer-pc': 'pc desktop computer tower workstation',
  'router-signal': 'router wifi gateway network firewall',
  'router-signal-1': 'router wifi gateway network firewall',
  'server-add': 'server rack homelab host',
  'server-refresh-1': 'server rack sync homelab host',
  'server-server-exchange': 'server cluster homelab network',
  'server-share': 'server nas share homelab',
  'server-star-1': 'server homelab host favorite',
  'shield-lock': 'firewall security vpn ssl tls',
  'shield-check-1': 'firewall security antivirus',
  'usb-cable': 'usb cable connector hardware',
  'usb-port-1': 'usb port connector hardware',
  'charging-battery-medium-1': 'ups battery power',
  'circuit-board': 'motherboard mainboard pcb hardware',
  'memory-stick': 'ram memory dimm hardware',
  'hard-drive': 'hdd ssd disk storage nas',
  'pc-case': 'computer desktop tower pc server',
  cpu: 'processor chip core hardware',
}

// Keep Tech tab focused on hardware, networking, servers, storage, dev, security, and cloud icons.
const STREAMLINE_TECH_RE =
  /(server|ethernet|microchip|computer-chip|desktop-computer|hard-drive|harddrive|flash-drive|floppy-disk|router|wifi|usb|network|database|cloud-|shield-|lock-shield|lock-hierarchy|monitor|laptop|keyboard|app-window-|file-code|programming-|charging-battery)/

const loadedCollections = new Map<IconCollectionId, IconEntry[]>()
const loadingPromises = new Map<IconCollectionId, Promise<IconEntry[]>>()
const listeners = new Set<() => void>()

function notifyListeners() {
  for (const fn of listeners) fn()
}

function formatKebabLabel(name: string): string {
  return name
    .split('-')
    .filter(Boolean)
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(' ')
}

function formatEmojiLabel(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(' ')
}

export function emojiToCodepoints(emoji: string): string {
  return Array.from(emoji)
    .map((ch) => ch.codePointAt(0)!.toString(16))
    .join('-')
}

const CODEPOINTS_RE = /^[0-9a-f]+(?:-[0-9a-f]+)*$/i

export function codepointsToEmoji(codepoints: string): string | null {
  if (!CODEPOINTS_RE.test(codepoints)) return null
  const nums = codepoints.split('-').map((hex) => Number.parseInt(hex, 16))
  if (nums.length === 0 || nums.some((n) => !Number.isFinite(n) || n < 0 || n > 0x10ffff)) {
    return null
  }
  try {
    return String.fromCodePoint(...nums)
  } catch {
    return null
  }
}

interface UnicodeEmojiGroup {
  name: string
  slug: string
  emojis: Array<{
    emoji: string
    name: string
    slug: string
  }>
}

async function loadEmojiEntries(): Promise<IconEntry[]> {
  const [groupsMod, keywordsMod] = await Promise.all([
    import('unicode-emoji-json/data-by-group.json'),
    import('emojilib'),
  ])
  const groups = groupsMod.default as UnicodeEmojiGroup[]
  const keywordsMap = keywordsMod.default as Record<string, string[]>
  const entries: IconEntry[] = []

  for (const group of groups) {
    for (const item of group.emojis) {
      const keywords = keywordsMap[item.emoji] ?? []
      const label = formatEmojiLabel(item.name)
      const searchParts = [
        item.emoji,
        item.name.toLowerCase(),
        item.slug.replace(/_/g, ' '),
        group.name.toLowerCase(),
        ...keywords.map((k) => k.toLowerCase().replace(/_/g, ' ')),
      ]
      entries.push({
        collection: 'emoji',
        name: emojiToCodepoints(item.emoji),
        emoji: item.emoji,
        group: group.slug,
        label,
        searchKey: searchParts.join(' '),
      })
    }
  }
  return entries
}

function loadCollectionModule(
  id: Exclude<IconCollectionId, 'emoji'>,
): Promise<{ default: IconifyJSON }> {
  switch (id) {
    case 'fluent':
      return import('@iconify-json/fluent-emoji-flat/icons.json') as Promise<{ default: IconifyJSON }>
    case 'lucide':
      return import('@iconify-json/lucide/icons.json') as Promise<{ default: IconifyJSON }>
    case 'streamline':
      return import('@iconify-json/streamline-ultimate-color/icons.json') as Promise<{ default: IconifyJSON }>
    case 'logos':
      return import('@iconify-json/logos/icons.json') as Promise<{ default: IconifyJSON }>
  }
}

export function ensureCollectionLoaded(id: IconCollectionId): Promise<IconEntry[]> {
  const existing = loadedCollections.get(id)
  if (existing) return Promise.resolve(existing)

  const inFlight = loadingPromises.get(id)
  if (inFlight) return inFlight

  const promise = (
    id === 'emoji'
      ? loadEmojiEntries()
      : loadCollectionModule(id).then((mod) => {
          const data = mod.default
          addCollection(data)
          const names = Object.keys(data.icons)
          const entries: IconEntry[] = []

          for (const name of names) {
            if (id === 'fluent' && SKIN_TONE_SUFFIX_RE.test(name)) {
              continue
            }
            if (id === 'streamline' && !STREAMLINE_TECH_RE.test(name)) {
              continue
            }
            const label = formatKebabLabel(name)
            const aliases = SEARCH_ALIASES[name] ?? ''
            entries.push({
              collection: id,
              name,
              label,
              searchKey: `${name.toLowerCase()} ${label.toLowerCase()} ${aliases}`.trim(),
            })
          }

          if (id === 'logos') {
            entries.sort((a, b) => {
              const aIcon = a.name.endsWith('-icon') ? 0 : 1
              const bIcon = b.name.endsWith('-icon') ? 0 : 1
              if (aIcon !== bIcon) return aIcon - bIcon
              return a.label.localeCompare(b.label)
            })
          } else {
            entries.sort((a, b) => a.label.localeCompare(b.label))
          }

          return entries
        })
  )
    .then((entries) => {
      loadedCollections.set(id, entries)
      loadingPromises.delete(id)
      notifyListeners()
      return entries
    })
    .catch((err) => {
      loadingPromises.delete(id)
      throw err
    })

  loadingPromises.set(id, promise)
  return promise
}

function useCollections(ids: IconCollectionId[]): {
  entries: IconEntry[] | null
  loading: boolean
} {
  const [, setTick] = useState(0)
  const key = ids.join(',')

  useEffect(() => {
    if (ids.length === 0) return
    const onUpdate = () => setTick((t) => t + 1)
    listeners.add(onUpdate)
    for (const id of ids) {
      if (!loadedCollections.has(id)) {
        void ensureCollectionLoaded(id)
      }
    }
    return () => {
      listeners.delete(onUpdate)
    }
  }, [key])

  if (ids.length === 0) return { entries: null, loading: false }
  const allLoaded = ids.every((id) => loadedCollections.has(id))
  if (!allLoaded) return { entries: null, loading: true }

  const combined: IconEntry[] = []
  for (const id of ids) {
    const list = loadedCollections.get(id)
    if (list) combined.push(...list)
  }
  return { entries: combined, loading: false }
}

export interface ParsedIcon {
  collection: IconCollectionId
  name: string
  color?: SimpleColorId
}

export function parseDocumentIcon(raw?: string | null): ParsedIcon | null {
  if (!raw) return null
  const parts = raw.split(':')
  if (parts.length < 2) return null
  const [collection, name, color] = parts
  if (collection === 'emoji' && name && codepointsToEmoji(name) !== null) {
    return { collection: 'emoji', name }
  }
  if (
    (collection === 'fluent' ||
      collection === 'lucide' ||
      collection === 'streamline' ||
      collection === 'logos') &&
    name
  ) {
    return {
      collection,
      name,
      color: color && color in COLOR_CLASS_MAP ? (color as SimpleColorId) : undefined,
    }
  }
  return null
}

function tabForCollection(collection?: IconCollectionId): IconTabId {
  if (collection === 'fluent') return 'fluent'
  if (collection === 'lucide') return 'lucide'
  if (collection === 'streamline' || collection === 'logos') return 'tech'
  return 'emoji'
}

export function formatDocumentIcon(
  collection: IconCollectionId,
  name: string,
  color?: SimpleColorId,
): string {
  if (collection === 'lucide' && color && color !== 'default') {
    return `lucide:${name}:${color}`
  }
  return `${collection}:${name}`
}

export function hasCustomIcon(raw?: string | null): boolean {
  return parseDocumentIcon(raw) !== null
}

interface DocumentIconProps {
  icon?: string | null
  isRoot?: boolean
  inheritDefaultColor?: boolean
  className?: string
}

export function DocumentIcon({
  icon,
  isRoot = false,
  inheritDefaultColor = false,
  className,
}: DocumentIconProps) {
  const parsed = parseDocumentIcon(icon)
  const collectionIds = useMemo(
    () => (parsed && parsed.collection !== 'emoji' ? [parsed.collection] : []),
    [parsed?.collection],
  )
  const { entries } = useCollections(collectionIds)

  if (parsed?.collection === 'emoji') {
    const glyph = codepointsToEmoji(parsed.name)
    if (glyph) {
      return (
        <span
          role="img"
          aria-hidden="true"
          style={{ containerType: 'size' }}
          className={cn(
            'inline-flex h-4 w-4 shrink-0 items-center justify-center select-none',
            className,
          )}
        >
          <span
            style={{
              fontSize: '86cqh',
              lineHeight: 1,
              fontFamily: EMOJI_FONT_FAMILY,
            }}
          >
            {glyph}
          </span>
        </span>
      )
    }
  }

  if (parsed && parsed.collection !== 'emoji' && entries) {
    const fullName = `${COLLECTION_PREFIX[parsed.collection]}:${parsed.name}`
    const colorClass =
      parsed.collection === 'lucide'
        ? parsed.color && parsed.color !== 'default'
          ? (COLOR_CLASS_MAP[parsed.color] ?? '')
          : inheritDefaultColor
            ? 'text-current'
            : COLOR_CLASS_MAP.default
        : ''
    return (
      <Icon
        icon={fullName}
        className={cn('h-4 w-4 shrink-0', colorClass, className)}
      />
    )
  }

  const Fallback = isRoot ? Home : FileText
  return <Fallback className={cn('h-3.5 w-3.5 shrink-0 text-muted-foreground', className)} />
}

const PAGE_SIZE = 176

interface IconPickerProps {
  value?: string
  onSelect: (iconValue: string) => void
  children: React.ReactNode
}

export function IconPicker({ value, onSelect, children }: IconPickerProps) {
  const parsedValue = parseDocumentIcon(value)
  const [open, setOpen] = useState(false)
  const [activeTab, setActiveTab] = useState<IconTabId>(tabForCollection(parsedValue?.collection))
  const [simpleColor, setSimpleColor] = useState<SimpleColorId>(parsedValue?.color ?? 'default')
  const [emojiCategory, setEmojiCategory] = useState<EmojiCategoryId>('all')
  const [query, setQuery] = useState('')
  const [visibleCount, setVisibleCount] = useState(PAGE_SIZE)

  const containerRef = useRef<HTMLDivElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  const gridRef = useRef<HTMLDivElement>(null)

  const activeMeta = ICON_TABS.find((s) => s.id === activeTab) ?? ICON_TABS[0]
  const activeCollections = useMemo(
    () => (open ? activeMeta.collections : []),
    [open, activeMeta],
  )
  const { entries, loading } = useCollections(activeCollections)

  useEffect(() => {
    if (!open) return
    const current = parseDocumentIcon(value)
    if (current) {
      setActiveTab(tabForCollection(current.collection))
      if (current.color) setSimpleColor(current.color)
    } else {
      setActiveTab('emoji')
    }
    setEmojiCategory('all')
    setQuery('')
    setVisibleCount(PAGE_SIZE)
    window.setTimeout(() => inputRef.current?.focus(), 0)

    const onMouseDown = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false)
      }
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault()
        e.stopImmediatePropagation()
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', onMouseDown)
    window.addEventListener('keydown', onKeyDown, true)
    return () => {
      document.removeEventListener('mousedown', onMouseDown)
      window.removeEventListener('keydown', onKeyDown, true)
    }
  }, [open, value])

  useEffect(() => {
    setVisibleCount(PAGE_SIZE)
    if (gridRef.current) gridRef.current.scrollTop = 0
  }, [activeTab, emojiCategory, query])

  const filtered = useMemo(() => {
    if (!entries) return []
    const terms = query
      .trim()
      .toLowerCase()
      .split(/\s+/)
      .filter(Boolean)
    if (terms.length === 0) {
      if (activeTab === 'emoji' && emojiCategory !== 'all') {
        return entries.filter((entry) => entry.group === emojiCategory)
      }
      return entries
    }
    return entries.filter((entry) =>
      terms.every((term) => entry.searchKey.includes(term)),
    )
  }, [entries, activeTab, emojiCategory, query])

  const visible = useMemo(() => filtered.slice(0, visibleCount), [filtered, visibleCount])

  const pick = (entry: IconEntry) => {
    onSelect(
      formatDocumentIcon(
        entry.collection,
        entry.name,
        entry.collection === 'lucide' ? simpleColor : undefined,
      ),
    )
    setOpen(false)
  }

  return (
    <div ref={containerRef} className="relative inline-block">
      <div
        onClick={() => setOpen((o) => !o)}
        className="inline-flex items-center"
      >
        {children}
      </div>

      {open && (
        <div
          role="dialog"
          aria-label="Choose document icon"
          className="absolute left-0 top-full z-40 mt-1.5 w-[408px] max-w-[calc(100vw-2rem)] rounded-lg border bg-popover text-popover-foreground shadow-lg"
        >
          {/* Tabs */}
          <div className="flex items-center justify-between border-b px-2 pt-1.5">
            <div role="tablist" className="flex items-center gap-0.5">
              {ICON_TABS.map((tab) => {
                const isActive = tab.id === activeTab
                return (
                  <button
                    key={tab.id}
                    type="button"
                    role="tab"
                    aria-selected={isActive}
                    onClick={() => {
                      setActiveTab(tab.id)
                      inputRef.current?.focus()
                    }}
                    className={cn(
                      'border-b-2 px-2 py-1.5 text-xs font-medium transition-colors cursor-pointer',
                      isActive
                        ? 'border-foreground text-foreground'
                        : 'border-transparent text-muted-foreground hover:text-foreground',
                    )}
                  >
                    {tab.label}
                  </button>
                )
              })}
            </div>
            {value && (
              <button
                type="button"
                onClick={() => {
                  onSelect('')
                  setOpen(false)
                }}
                className="mb-1 rounded px-1.5 py-0.5 text-[11px] font-medium text-muted-foreground hover:bg-destructive/10 hover:text-destructive cursor-pointer"
              >
                Remove
              </button>
            )}
          </div>

          {/* Search input */}
          <div className="flex items-center gap-2 border-b px-3 py-2">
            <Search className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
            <input
              ref={inputRef}
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={activeMeta.placeholder}
              aria-label="Search icons"
              className="min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-muted-foreground"
            />
            {query && (
              <button
                type="button"
                aria-label="Clear search"
                onClick={() => setQuery('')}
                className="rounded-sm p-0.5 text-muted-foreground hover:text-foreground cursor-pointer"
              >
                <X className="h-3 w-3" />
              </button>
            )}
          </div>

          {/* Category filter bar for Emoji tab */}
          {activeTab === 'emoji' && !query.trim() && (
            <div
              role="radiogroup"
              aria-label="Emoji categories"
              className="flex items-center justify-between border-b px-2 py-1.5"
            >
              {EMOJI_CATEGORIES.map((cat) => {
                const selected = emojiCategory === cat.id
                return (
                  <button
                    key={cat.id}
                    type="button"
                    role="radio"
                    aria-checked={selected}
                    title={cat.label}
                    aria-label={cat.label}
                    onClick={() => setEmojiCategory(cat.id)}
                    className={cn(
                      'flex h-7 w-7 items-center justify-center rounded-md text-sm transition-colors cursor-pointer',
                      selected
                        ? 'bg-accent text-foreground ring-1 ring-ring/40'
                        : 'text-muted-foreground opacity-75 hover:bg-accent/60 hover:opacity-100',
                    )}
                    style={cat.id !== 'all' ? { fontFamily: EMOJI_FONT_FAMILY } : undefined}
                  >
                    {cat.glyph}
                  </button>
                )
              })}
            </div>
          )}

          {/* Color swatches for Simple (Lucide) tab */}
          {activeTab === 'lucide' && (
            <div className="flex items-center justify-between border-b px-3 py-1.5">
              <span className="text-[11px] text-muted-foreground">Color</span>
              <div className="flex items-center gap-1.5">
                {SIMPLE_COLORS.map((c) => (
                  <button
                    key={c.id}
                    type="button"
                    title={c.label}
                    aria-label={`Color ${c.label}`}
                    onClick={() => setSimpleColor(c.id)}
                    className={cn(
                      'h-4 w-4 rounded-full transition-transform cursor-pointer',
                      c.swatch,
                      simpleColor === c.id
                        ? 'scale-110 ring-2 ring-ring ring-offset-2 ring-offset-popover'
                        : 'opacity-75 hover:opacity-100',
                    )}
                  />
                ))}
              </div>
            </div>
          )}

          {/* Grid */}
          <div ref={gridRef} className="max-h-80 overflow-y-auto p-1.5">
            {loading ? (
              <div className="flex items-center justify-center gap-2 py-10 text-xs text-muted-foreground">
                <Loader2 className="h-4 w-4 animate-spin" />
                Loading {activeMeta.label} icons…
              </div>
            ) : visible.length === 0 ? (
              <div className="py-10 text-center text-xs text-muted-foreground">
                No icons match &ldquo;{query}&rdquo;
              </div>
            ) : (
              <>
                <div className="grid grid-cols-11 gap-0.5">
                  {visible.map((entry) => {
                    const isSelected =
                      parsedValue?.collection === entry.collection &&
                      parsedValue.name === entry.name
                    if (entry.collection === 'emoji') {
                      return (
                        <button
                          key={`emoji:${entry.name}`}
                          type="button"
                          title={entry.label}
                          aria-label={entry.label}
                          onClick={() => pick(entry)}
                          className={cn(
                            'flex h-8 w-8 items-center justify-center rounded-md text-[20px] leading-none transition-colors hover:bg-accent cursor-pointer',
                            isSelected && 'bg-accent ring-2 ring-ring',
                          )}
                          style={{ fontFamily: EMOJI_FONT_FAMILY }}
                        >
                          {entry.emoji}
                        </button>
                      )
                    }
                    const iconId = `${COLLECTION_PREFIX[entry.collection]}:${entry.name}`
                    const colorClass =
                      entry.collection === 'lucide' ? COLOR_CLASS_MAP[simpleColor] : ''
                    return (
                      <button
                        key={`${entry.collection}:${entry.name}`}
                        type="button"
                        title={entry.label}
                        aria-label={entry.label}
                        onClick={() => pick(entry)}
                        className={cn(
                          'flex h-8 w-8 items-center justify-center rounded-md transition-colors hover:bg-accent cursor-pointer',
                          isSelected && 'bg-accent ring-2 ring-ring',
                        )}
                      >
                        <Icon
                          icon={iconId}
                          className={cn('h-5 w-5 max-h-5 max-w-5', colorClass)}
                        />
                      </button>
                    )
                  })}
                </div>

                {visible.length < filtered.length && (
                  <div className="mt-2 flex justify-center">
                    <button
                      type="button"
                      onClick={() => setVisibleCount((n) => n + PAGE_SIZE)}
                      className="rounded-md px-3 py-1 text-xs font-medium text-muted-foreground hover:bg-accent hover:text-foreground cursor-pointer"
                    >
                      Show more ({filtered.length - visible.length} remaining)
                    </button>
                  </div>
                )}
              </>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
