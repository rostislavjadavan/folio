import { useEffect, useRef, useState } from 'react'
import { Check, ChevronsUpDown, Plus, Settings, SmilePlus, Trash2, Type } from 'lucide-react'
import type { Workspace } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog } from '@/components/ui/dialog'
import { DocumentIcon, hasCustomIcon, IconPicker } from '@/components/DocumentIcon'
import { cn } from '@/lib/utils'

export const WORKSPACE_COLORS = [
  { id: '', label: 'Default', badge: 'bg-primary text-primary-foreground', swatch: 'bg-primary' },
  { id: 'slate', label: 'Slate', badge: 'bg-slate-600 text-white', swatch: 'bg-slate-600' },
  { id: 'red', label: 'Red', badge: 'bg-red-600 text-white', swatch: 'bg-red-600' },
  { id: 'orange', label: 'Orange', badge: 'bg-orange-500 text-white', swatch: 'bg-orange-500' },
  { id: 'amber', label: 'Amber', badge: 'bg-amber-500 text-white', swatch: 'bg-amber-500' },
  { id: 'green', label: 'Green', badge: 'bg-emerald-600 text-white', swatch: 'bg-emerald-600' },
  { id: 'teal', label: 'Teal', badge: 'bg-teal-600 text-white', swatch: 'bg-teal-600' },
  { id: 'blue', label: 'Blue', badge: 'bg-blue-600 text-white', swatch: 'bg-blue-600' },
  { id: 'indigo', label: 'Indigo', badge: 'bg-indigo-600 text-white', swatch: 'bg-indigo-600' },
  { id: 'purple', label: 'Purple', badge: 'bg-purple-600 text-white', swatch: 'bg-purple-600' },
  { id: 'pink', label: 'Pink', badge: 'bg-pink-600 text-white', swatch: 'bg-pink-600' },
] as const

const WORKSPACE_COLOR_MAP: Record<string, string> = Object.fromEntries(
  WORKSPACE_COLORS.map((c) => [c.id, c.badge]),
)

interface WorkspaceAvatarProps {
  name: string
  icon?: string
  color?: string
  size?: 'sm' | 'md' | 'lg'
  className?: string
}

export function WorkspaceAvatar({
  name,
  icon,
  color = '',
  size = 'md',
  className,
}: WorkspaceAvatarProps) {
  const sizeClasses = {
    sm: 'h-5 w-5 rounded text-[11px]',
    md: 'h-6 w-6 rounded-md text-xs',
    lg: 'h-12 w-12 rounded-xl text-xl',
  }[size]

  const iconSizeClasses =
    color === 'none'
      ? {
          sm: 'h-4 w-4',
          md: 'h-5 w-5',
          lg: 'h-9 w-9',
        }[size]
      : {
          sm: 'h-3.5 w-3.5',
          md: 'h-4 w-4',
          lg: 'h-7 w-7',
        }[size]

  const badgeColor =
    color === 'none'
      ? 'bg-transparent text-foreground'
      : (WORKSPACE_COLOR_MAP[color] ?? WORKSPACE_COLOR_MAP[''])

  if (hasCustomIcon(icon)) {
    return (
      <span
        className={cn(
          'flex shrink-0 items-center justify-center',
          sizeClasses,
          badgeColor,
          className,
        )}
      >
        <DocumentIcon
          icon={icon}
          inheritDefaultColor={color !== 'none'}
          className={iconSizeClasses}
        />
      </span>
    )
  }

  const initial = (name.trim() || 'F').slice(0, 1).toUpperCase()
  const letterBadgeColor = WORKSPACE_COLOR_MAP[color] ?? WORKSPACE_COLOR_MAP['']

  return (
    <span
      className={cn(
        'flex shrink-0 items-center justify-center font-bold select-none',
        sizeClasses,
        letterBadgeColor,
        className,
      )}
    >
      {initial}
    </span>
  )
}

interface WorkspaceSwitcherProps {
  workspaces: Workspace[]
  activeWorkspace: Workspace | null
  onSwitch: (ws: Workspace) => void
  onCreate: (name: string) => Promise<void>
  onUpdate: (
    workspaceId: string,
    patch: { name?: string; icon?: string; color?: string },
  ) => Promise<void>
  onDelete: (workspaceId: string) => Promise<void>
}

export function WorkspaceSwitcher({
  workspaces,
  activeWorkspace,
  onSwitch,
  onCreate,
  onUpdate,
  onDelete,
}: WorkspaceSwitcherProps) {
  const [menuOpen, setMenuOpen] = useState(false)
  const [createOpen, setCreateOpen] = useState(false)
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [confirmingDelete, setConfirmingDelete] = useState(false)

  const [createName, setCreateName] = useState('')
  const [editName, setEditName] = useState('')
  const [editIcon, setEditIcon] = useState('')
  const [editColor, setEditColor] = useState('')

  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)
  const containerRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!menuOpen) return
    const handleOutside = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setMenuOpen(false)
      }
    }
    document.addEventListener('mousedown', handleOutside)
    return () => document.removeEventListener('mousedown', handleOutside)
  }, [menuOpen])

  const canDelete = workspaces.length > 1

  const openSettings = () => {
    if (!activeWorkspace) return
    setMenuOpen(false)
    setEditName(activeWorkspace.name)
    setEditIcon(activeWorkspace.icon || '')
    setEditColor(activeWorkspace.color || '')
    setConfirmingDelete(false)
    setError(null)
    setSettingsOpen(true)
  }

  const submitCreate = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!createName.trim()) return
    setSubmitting(true)
    setError(null)
    try {
      await onCreate(createName.trim())
      setCreateOpen(false)
      setCreateName('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create workspace')
    } finally {
      setSubmitting(false)
    }
  }

  const hasSettingsChanges = Boolean(
    activeWorkspace &&
      (editName.trim() !== activeWorkspace.name ||
        editIcon !== (activeWorkspace.icon || '') ||
        editColor !== (activeWorkspace.color || '')),
  )

  const submitSettings = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!activeWorkspace || !editName.trim()) return
    setSubmitting(true)
    setError(null)
    try {
      await onUpdate(activeWorkspace.id, {
        name: editName.trim(),
        icon: editIcon,
        color: editColor,
      })
      setSettingsOpen(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to save workspace settings')
    } finally {
      setSubmitting(false)
    }
  }

  const handleDelete = async () => {
    if (!activeWorkspace) return
    setSubmitting(true)
    setError(null)
    try {
      await onDelete(activeWorkspace.id)
      setSettingsOpen(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete workspace')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div ref={containerRef} className="relative">
      <button
        type="button"
        onClick={() => setMenuOpen((o) => !o)}
        className="flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-left text-sm font-semibold hover:bg-accent cursor-pointer"
      >
        <span className="flex min-w-0 items-center gap-2">
          <WorkspaceAvatar
            name={activeWorkspace?.name ?? 'kibinotes'}
            icon={activeWorkspace?.icon}
            color={activeWorkspace?.color}
            size="md"
          />
          <span className="truncate">{activeWorkspace?.name ?? 'Workspace'}</span>
        </span>
        <ChevronsUpDown className="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
      </button>

      {menuOpen && (
        <div className="absolute left-0 right-0 top-full z-40 mt-1 rounded-lg border bg-popover p-1.5 text-popover-foreground shadow-lg">
          <div className="px-2 py-1 text-[11px] font-medium uppercase tracking-wider text-muted-foreground">
            Workspaces
          </div>
          <div className="max-h-48 space-y-0.5 overflow-y-auto">
            {workspaces.map((ws) => {
              const selected = ws.id === activeWorkspace?.id
              return (
                <button
                  key={ws.id}
                  type="button"
                  onClick={() => {
                    setMenuOpen(false)
                    if (!selected) onSwitch(ws)
                  }}
                  className={cn(
                    'flex w-full items-center justify-between gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-accent cursor-pointer',
                    selected && 'bg-accent/70 font-medium',
                  )}
                >
                  <span className="flex min-w-0 items-center gap-2">
                    <WorkspaceAvatar
                      name={ws.name}
                      icon={ws.icon}
                      color={ws.color}
                      size="sm"
                    />
                    <span className="truncate">{ws.name}</span>
                  </span>
                  {selected && <Check className="h-3.5 w-3.5 shrink-0 text-foreground" />}
                </button>
              )
            })}
          </div>

          <div className="my-1.5 border-t" />

          {activeWorkspace && (
            <button
              type="button"
              onClick={openSettings}
              className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-accent cursor-pointer"
            >
              <Settings className="h-3.5 w-3.5 text-muted-foreground" />
              Workspace settings
            </button>
          )}

          <button
            type="button"
            onClick={() => {
              setMenuOpen(false)
              setCreateName('')
              setError(null)
              setCreateOpen(true)
            }}
            className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-accent cursor-pointer"
          >
            <Plus className="h-3.5 w-3.5 text-muted-foreground" />
            New workspace
          </button>
        </div>
      )}

      {/* New workspace dialog */}
      <Dialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title="New workspace"
        description="Workspaces keep separate document trees with their own root page."
      >
        <form onSubmit={submitCreate} className="space-y-4">
          <Input
            autoFocus
            value={createName}
            onChange={(e) => setCreateName(e.target.value)}
            placeholder="e.g. Engineering, Journal, Side Projects"
            maxLength={80}
          />
          {error && <p className="text-sm text-destructive">{error}</p>}
          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>
              Cancel
            </Button>
            <Button type="submit" disabled={submitting || !createName.trim()}>
              {submitting ? 'Creating…' : 'Create'}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* Unified Workspace Settings dialog */}
      <Dialog
        open={settingsOpen}
        onOpenChange={setSettingsOpen}
        title="Workspace settings"
        description="Customize appearance, rename, or delete this workspace."
      >
        <form onSubmit={submitSettings} className="space-y-5">
          {/* Icon & Letter Color section */}
          <div className="space-y-3">
            <label className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
              Icon &amp; badge
            </label>
            <div className="flex items-center gap-3">
              <IconPicker value={editIcon} onSelect={(next) => setEditIcon(next)}>
                <button
                  type="button"
                  title="Choose workspace icon"
                  aria-label="Choose workspace icon"
                  className="rounded-xl p-0.5 transition-opacity hover:opacity-85 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring cursor-pointer"
                >
                  <WorkspaceAvatar
                    name={editName || activeWorkspace?.name || 'kibinotes'}
                    icon={editIcon}
                    color={editColor}
                    size="lg"
                  />
                </button>
              </IconPicker>

              <div className="flex flex-wrap items-center gap-2">
                <IconPicker value={editIcon} onSelect={(next) => setEditIcon(next)}>
                  <Button type="button" variant="outline" size="sm">
                    <SmilePlus className="h-3.5 w-3.5" />
                    {editIcon ? 'Change icon' : 'Choose icon'}
                  </Button>
                </IconPicker>
                {editIcon && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    onClick={() => {
                      setEditIcon('')
                      if (editColor === 'none') setEditColor('')
                    }}
                  >
                    <Type className="h-3.5 w-3.5" />
                    Use letter
                  </Button>
                )}
              </div>
            </div>

            <div className="space-y-1.5">
              <span className="text-xs text-muted-foreground">
                Background color
              </span>
              <div className="flex flex-wrap items-center gap-2">
                {editIcon && (
                  <button
                    type="button"
                    title="No background"
                    aria-label="Workspace color None"
                    onClick={() => setEditColor('none')}
                    className={cn(
                      'relative h-6 w-6 rounded-full border border-border bg-background transition-transform cursor-pointer overflow-hidden',
                      editColor === 'none'
                        ? 'scale-110 ring-2 ring-ring ring-offset-2 ring-offset-popover'
                        : 'opacity-80 hover:scale-105 hover:opacity-100',
                    )}
                  >
                    <span className="absolute inset-0 flex items-center justify-center">
                      <span className="h-0.5 w-6 -rotate-45 bg-destructive/75" />
                    </span>
                  </button>
                )}
                {WORKSPACE_COLORS.map((c) => {
                  const selected = editColor === c.id
                  return (
                    <button
                      key={c.id || 'default'}
                      type="button"
                      title={c.label}
                      aria-label={`Workspace color ${c.label}`}
                      onClick={() => setEditColor(c.id)}
                      className={cn(
                        'h-6 w-6 rounded-full transition-transform cursor-pointer',
                        c.swatch,
                        selected
                          ? 'scale-110 ring-2 ring-ring ring-offset-2 ring-offset-popover'
                          : 'opacity-80 hover:scale-105 hover:opacity-100',
                      )}
                    />
                  )
                })}
              </div>
            </div>
          </div>

          {/* Name section */}
          <div className="space-y-1.5">
            <label htmlFor="workspace-name-input" className="text-sm font-medium">
              Name
            </label>
            <Input
              id="workspace-name-input"
              value={editName}
              onChange={(e) => setEditName(e.target.value)}
              maxLength={80}
              placeholder="Workspace name"
            />
          </div>

          {error && <p className="text-sm text-destructive">{error}</p>}

          <div className="flex justify-end gap-2">
            <Button type="button" variant="outline" onClick={() => setSettingsOpen(false)}>
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={submitting || !editName.trim() || !hasSettingsChanges}
            >
              {submitting ? 'Saving…' : 'Save changes'}
            </Button>
          </div>

          {/* Danger zone */}
          <div className="border-t pt-4">
            <div className="flex items-center justify-between gap-3">
              <div>
                <div className="text-sm font-medium text-destructive">Delete workspace</div>
                <p className="text-xs text-muted-foreground">
                  {canDelete
                    ? 'Permanently delete this workspace and all its documents.'
                    : 'You cannot delete your last remaining workspace.'}
                </p>
              </div>
              {!confirmingDelete ? (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={!canDelete || submitting}
                  onClick={() => setConfirmingDelete(true)}
                  className="shrink-0 border-destructive/30 text-destructive hover:bg-destructive/10 hover:text-destructive"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  Delete
                </Button>
              ) : (
                <div className="flex shrink-0 items-center gap-1.5">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={submitting}
                    onClick={() => setConfirmingDelete(false)}
                  >
                    Cancel
                  </Button>
                  <Button
                    type="button"
                    variant="destructive"
                    size="sm"
                    disabled={submitting}
                    onClick={() => void handleDelete()}
                  >
                    {submitting ? 'Deleting…' : 'Confirm'}
                  </Button>
                </div>
              )}
            </div>
          </div>
        </form>
      </Dialog>
    </div>
  )
}
