import { useCallback, useEffect, useMemo, useState } from 'react'
import {
  AlertTriangle,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  KeyRound,
  Lock,
  LogOut,
  Monitor,
  Moon,
  Plus,
  Settings,
  Shield,
  Sun,
  Trash2,
} from 'lucide-react'
import { api, type ApiKey, type User, type Workspace } from '@/api/client'
import type { ThemePreference } from '@/hooks/useTheme'
import { Dialog } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

interface UserSettingsDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  user: User
  workspaces: Workspace[]
  themePreference: ThemePreference
  onThemePreferenceChange: (pref: ThemePreference) => void
  onLogout: () => Promise<void>
  onDeleteAccount: () => Promise<void>
}

type SettingsTab = 'general' | 'api-mcp' | 'danger'
type AccessScope = 'both' | 'api' | 'mcp'
type PermissionLevel = 'read' | 'write'

const THEME_OPTIONS: Array<{
  id: ThemePreference
  label: string
  Icon: typeof Sun
}> = [
  { id: 'light', label: 'Light', Icon: Sun },
  { id: 'dark', label: 'Dark', Icon: Moon },
  { id: 'system', label: 'System', Icon: Monitor },
]

function formatShortDate(raw?: string): string {
  if (!raw) return 'Never'
  const d = new Date(raw.includes('T') ? raw : raw.replace(' ', 'T') + 'Z')
  if (Number.isNaN(d.getTime())) return raw
  return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' })
}

export function UserSettingsDialog({
  open,
  onOpenChange,
  user,
  workspaces,
  themePreference,
  onThemePreferenceChange,
  onLogout,
  onDeleteAccount,
}: UserSettingsDialogProps) {
  const [activeTab, setActiveTab] = useState<SettingsTab>('general')

  // General tab state
  const [changingPassword, setChangingPassword] = useState(false)
  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [passwordSubmitting, setPasswordSubmitting] = useState(false)
  const [passwordError, setPasswordError] = useState<string | null>(null)
  const [passwordSuccess, setPasswordSuccess] = useState(false)

  const [confirmingDelete, setConfirmingDelete] = useState(false)
  const [confirmUsername, setConfirmUsername] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  // API & MCP tab state
  const [keys, setKeys] = useState<ApiKey[]>([])
  const [keysLoading, setKeysLoading] = useState(false)
  const [keysError, setKeysError] = useState<string | null>(null)

  const [creatingKey, setCreatingKey] = useState(false)
  const [keyName, setKeyName] = useState('')
  const [accessScope, setAccessScope] = useState<AccessScope>('both')
  const [permission, setPermission] = useState<PermissionLevel>('write')
  const [allWorkspaces, setAllWorkspaces] = useState(true)
  const [selectedWorkspaceIds, setSelectedWorkspaceIds] = useState<string[]>([])
  const [keySubmitting, setKeySubmitting] = useState(false)

  const [revealedSecret, setRevealedSecret] = useState<{
    name: string
    secret: string
    allowMcp: boolean
  } | null>(null)
  const [confirmRevokeId, setConfirmRevokeId] = useState<string | null>(null)
  const [copiedId, setCopiedId] = useState<string | null>(null)
  const [showMcpConfig, setShowMcpConfig] = useState(false)

  const origin = typeof window !== 'undefined' ? window.location.origin : ''
  const mcpUrl = `${origin}/mcp`
  const apiUrl = `${origin}/api`
  const schemaUrl = `${origin}/api/schema/blocks`

  const workspaceNameMap = useMemo(() => {
    const map = new Map<string, string>()
    for (const ws of workspaces) {
      map.set(ws.id, ws.name)
    }
    return map
  }, [workspaces])

  const loadKeys = useCallback(async () => {
    setKeysLoading(true)
    setKeysError(null)
    try {
      const res = await api.keys.list()
      setKeys(res.keys)
    } catch (err) {
      setKeysError(err instanceof Error ? err.message : 'Failed to load keys')
    } finally {
      setKeysLoading(false)
    }
  }, [])

  useEffect(() => {
    if (open) {
      setChangingPassword(false)
      setCurrentPassword('')
      setNewPassword('')
      setConfirmPassword('')
      setPasswordError(null)
      setPasswordSuccess(false)
      setConfirmingDelete(false)
      setConfirmUsername('')
      setError(null)
      setCreatingKey(false)
      setRevealedSecret(null)
      setConfirmRevokeId(null)
      setKeysError(null)
    }
  }, [open])

  useEffect(() => {
    if (open && activeTab === 'api-mcp') {
      void loadKeys()
    }
  }, [open, activeTab, loadKeys])

  const copyText = async (id: string, text: string) => {
    let copied = false
    if (navigator.clipboard?.writeText) {
      try {
        await navigator.clipboard.writeText(text)
        copied = true
      } catch {
        // Fall through to execCommand fallback (e.g. non-HTTPS LAN/Tailscale origins).
      }
    }
    if (!copied) {
      const textarea = document.createElement('textarea')
      textarea.value = text
      textarea.setAttribute('readonly', '')
      textarea.style.position = 'fixed'
      textarea.style.top = '0'
      textarea.style.left = '0'
      textarea.style.opacity = '0'
      textarea.style.pointerEvents = 'none'
      document.body.appendChild(textarea)
      try {
        textarea.focus()
        textarea.select()
        textarea.setSelectionRange(0, text.length)
        copied = document.execCommand('copy')
      } catch {
        copied = false
      } finally {
        document.body.removeChild(textarea)
      }
    }
    if (copied) {
      setCopiedId(id)
      window.setTimeout(() => {
        setCopiedId((prev) => (prev === id ? null : prev))
      }, 1800)
    }
  }

  const handleUpdatePassword = async (e: React.FormEvent) => {
    e.preventDefault()
    setPasswordError(null)
    setPasswordSuccess(false)

    if (!currentPassword) {
      setPasswordError('Enter your current password.')
      return
    }
    if (newPassword.length < 8 || newPassword.length > 72) {
      setPasswordError('New password must be between 8 and 72 characters.')
      return
    }
    if (newPassword !== confirmPassword) {
      setPasswordError('New passwords do not match.')
      return
    }
    if (newPassword === currentPassword) {
      setPasswordError('New password must be different from current password.')
      return
    }

    setPasswordSubmitting(true)
    try {
      await api.auth.updatePassword(currentPassword, newPassword)
      setCurrentPassword('')
      setNewPassword('')
      setConfirmPassword('')
      setChangingPassword(false)
      setPasswordSuccess(true)
    } catch (err) {
      setPasswordError(err instanceof Error ? err.message : 'Failed to update password')
    } finally {
      setPasswordSubmitting(false)
    }
  }

  const handleLogout = async () => {
    setSubmitting(true)
    setError(null)
    try {
      onOpenChange(false)
      await onLogout()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to sign out')
      setSubmitting(false)
    }
  }

  const handleDeleteEverything = async (e: React.FormEvent) => {
    e.preventDefault()
    if (confirmUsername.trim() !== user.username) return
    setSubmitting(true)
    setError(null)
    try {
      await onDeleteAccount()
      onOpenChange(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete account')
      setSubmitting(false)
    }
  }

  const openCreateForm = () => {
    setCreatingKey(true)
    setKeyName('')
    setAccessScope('both')
    setPermission('write')
    setAllWorkspaces(true)
    setSelectedWorkspaceIds(workspaces[0] ? [workspaces[0].id] : [])
    setKeysError(null)
  }

  const toggleWorkspaceSelection = (workspaceId: string) => {
    setSelectedWorkspaceIds((prev) =>
      prev.includes(workspaceId) ? prev.filter((id) => id !== workspaceId) : [...prev, workspaceId],
    )
  }

  const handleCreateKey = async (e: React.FormEvent) => {
    e.preventDefault()
    const trimmed = keyName.trim()
    if (!trimmed) {
      setKeysError('Please enter a name for this key.')
      return
    }
    if (!allWorkspaces && selectedWorkspaceIds.length === 0) {
      setKeysError('Select at least one workspace or choose All workspaces.')
      return
    }
    setKeySubmitting(true)
    setKeysError(null)
    try {
      const res = await api.keys.create({
        name: trimmed,
        allowApi: accessScope === 'both' || accessScope === 'api',
        allowMcp: accessScope === 'both' || accessScope === 'mcp',
        permission,
        allWorkspaces,
        workspaceIds: allWorkspaces ? [] : selectedWorkspaceIds,
      })
      setKeys((prev) => [res.key, ...prev])
      setRevealedSecret({
        name: res.key.name,
        secret: res.secret,
        allowMcp: res.key.allowMcp,
      })
      if (res.key.allowMcp) {
        setShowMcpConfig(true)
      }
      setCreatingKey(false)
    } catch (err) {
      setKeysError(err instanceof Error ? err.message : 'Failed to create key')
    } finally {
      setKeySubmitting(false)
    }
  }

  const handleRevokeKey = async (keyId: string) => {
    setKeySubmitting(true)
    setKeysError(null)
    try {
      await api.keys.delete(keyId)
      setKeys((prev) => prev.filter((k) => k.id !== keyId))
      setConfirmRevokeId(null)
    } catch (err) {
      setKeysError(err instanceof Error ? err.message : 'Failed to revoke key')
    } finally {
      setKeySubmitting(false)
    }
  }

  const mcpSnippetToken =
    revealedSecret && revealedSecret.allowMcp ? revealedSecret.secret : '<YOUR_KIBINOTES_KEY>'

  const mcpConfigJson = useMemo(
    () =>
      JSON.stringify(
        {
          mcpServers: {
            kibinotes: {
              url: mcpUrl,
              headers: {
                Authorization: `Bearer ${mcpSnippetToken}`,
              },
            },
          },
        },
        null,
        2,
      ),
    [mcpUrl, mcpSnippetToken],
  )

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title="User settings"
      description={`Signed in as @${user.username}`}
      className="max-w-3xl"
    >
      {/* Tabs */}
      <div className="mb-5 flex gap-1 border-b pb-2.5" role="tablist" aria-label="Settings tabs">
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'general'}
          onClick={() => setActiveTab('general')}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium transition-colors cursor-pointer',
            activeTab === 'general'
              ? 'bg-accent text-foreground'
              : 'text-muted-foreground hover:bg-accent/50 hover:text-foreground',
          )}
        >
          <Settings className="h-3.5 w-3.5" />
          General
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'api-mcp'}
          onClick={() => setActiveTab('api-mcp')}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium transition-colors cursor-pointer',
            activeTab === 'api-mcp'
              ? 'bg-accent text-foreground'
              : 'text-muted-foreground hover:bg-accent/50 hover:text-foreground',
          )}
        >
          <KeyRound className="h-3.5 w-3.5" />
          API &amp; MCP
        </button>
        <button
          type="button"
          role="tab"
          aria-selected={activeTab === 'danger'}
          onClick={() => setActiveTab('danger')}
          className={cn(
            'inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium transition-colors cursor-pointer',
            activeTab === 'danger'
              ? 'bg-destructive/15 text-destructive'
              : 'text-muted-foreground hover:bg-destructive/10 hover:text-destructive',
          )}
        >
          <AlertTriangle className="h-3.5 w-3.5" />
          Danger zone
        </button>
      </div>

      {activeTab === 'general' && (
        <div className="space-y-6">
          {/* Appearance */}
          <section className="space-y-2.5">
            <div>
              <h3 className="text-sm font-medium">Appearance</h3>
              <p className="text-xs text-muted-foreground">
                Choose how kibinotes looks on this browser.
              </p>
            </div>
            <div
              role="radiogroup"
              aria-label="Theme preference"
              className="grid grid-cols-3 gap-2"
            >
              {THEME_OPTIONS.map(({ id, label, Icon }) => {
                const selected = themePreference === id
                return (
                  <button
                    key={id}
                    type="button"
                    role="radio"
                    aria-checked={selected}
                    onClick={() => onThemePreferenceChange(id)}
                    className={cn(
                      'flex items-center justify-center gap-2 rounded-md border px-3 py-2 text-sm font-medium transition-colors cursor-pointer',
                      selected
                        ? 'border-foreground bg-accent text-foreground'
                        : 'border-border bg-background text-muted-foreground hover:bg-accent/50 hover:text-foreground',
                    )}
                  >
                    <Icon className="h-4 w-4" />
                    {label}
                  </button>
                )
              })}
            </div>
          </section>

          {/* Password */}
          <section className="space-y-3 border-t pt-5">
            <div className="flex items-center justify-between gap-4">
              <div>
                <h3 className="text-sm font-medium">Password</h3>
                <p className="text-xs text-muted-foreground">
                  Update your account password. Other active sessions will be signed out.
                </p>
              </div>
              {!changingPassword && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => {
                    setChangingPassword(true)
                    setCurrentPassword('')
                    setNewPassword('')
                    setConfirmPassword('')
                    setPasswordError(null)
                    setPasswordSuccess(false)
                  }}
                  className="shrink-0"
                >
                  <Lock className="h-3.5 w-3.5" />
                  Change password
                </Button>
              )}
            </div>

            {passwordSuccess && !changingPassword && (
              <p className="flex items-center gap-1.5 text-xs text-green-600 dark:text-green-400">
                <Check className="h-3.5 w-3.5" />
                Password updated. Other sessions have been signed out.
              </p>
            )}

            {changingPassword && (
              <form
                onSubmit={handleUpdatePassword}
                className="space-y-3 rounded-md border bg-muted/20 p-4"
              >
                <input
                  type="text"
                  autoComplete="username"
                  value={user.username}
                  readOnly
                  tabIndex={-1}
                  aria-hidden="true"
                  className="hidden"
                />
                <div className="space-y-1.5">
                  <label htmlFor="current-password" className="text-xs font-medium">
                    Current password
                  </label>
                  <Input
                    id="current-password"
                    type="password"
                    autoComplete="current-password"
                    autoFocus
                    required
                    value={currentPassword}
                    onChange={(e) => setCurrentPassword(e.target.value)}
                    placeholder="••••••••"
                  />
                </div>
                <div className="grid gap-3 sm:grid-cols-2">
                  <div className="space-y-1.5">
                    <label htmlFor="new-password" className="text-xs font-medium">
                      New password
                    </label>
                    <Input
                      id="new-password"
                      type="password"
                      autoComplete="new-password"
                      required
                      minLength={8}
                      maxLength={72}
                      value={newPassword}
                      onChange={(e) => setNewPassword(e.target.value)}
                      placeholder="8–72 characters"
                    />
                  </div>
                  <div className="space-y-1.5">
                    <label htmlFor="confirm-new-password" className="text-xs font-medium">
                      Confirm new password
                    </label>
                    <Input
                      id="confirm-new-password"
                      type="password"
                      autoComplete="new-password"
                      required
                      minLength={8}
                      maxLength={72}
                      value={confirmPassword}
                      onChange={(e) => setConfirmPassword(e.target.value)}
                      placeholder="Repeat new password"
                    />
                  </div>
                </div>

                {passwordError && <p className="text-xs text-destructive">{passwordError}</p>}

                <div className="flex justify-end gap-2 pt-1">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={passwordSubmitting}
                    onClick={() => {
                      setChangingPassword(false)
                      setCurrentPassword('')
                      setNewPassword('')
                      setConfirmPassword('')
                      setPasswordError(null)
                    }}
                  >
                    Cancel
                  </Button>
                  <Button type="submit" size="sm" disabled={passwordSubmitting}>
                    {passwordSubmitting ? 'Updating…' : 'Update password'}
                  </Button>
                </div>
              </form>
            )}
          </section>

          {/* Session / Logout */}
          <section className="flex items-center justify-between gap-4 border-t pt-5">
            <div>
              <h3 className="text-sm font-medium">Session</h3>
              <p className="text-xs text-muted-foreground">
                Sign out of kibinotes on this browser.
              </p>
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={submitting}
              onClick={() => void handleLogout()}
            >
              <LogOut className="h-3.5 w-3.5" />
              Log out
            </Button>
          </section>

          {error && <p className="text-sm text-destructive">{error}</p>}
        </div>
      )}

      {activeTab === 'api-mcp' && (
        <div className="space-y-6">
          {/* Endpoints & MCP Connection Info */}
          <section className="space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div>
                <h3 className="text-sm font-medium">Endpoints</h3>
                <p className="text-xs text-muted-foreground">
                  Connect MCP clients or call the REST API using a Bearer key.
                </p>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setShowMcpConfig((v) => !v)}
                className="shrink-0"
              >
                {showMcpConfig ? (
                  <ChevronDown className="h-3.5 w-3.5" />
                ) : (
                  <ChevronRight className="h-3.5 w-3.5" />
                )}
                MCP config
              </Button>
            </div>

            <div className="divide-y rounded-md border">
              {(
                [
                  {
                    id: 'mcp-url',
                    label: 'MCP URL',
                    badge: 'MCP',
                    badgeClass: 'bg-purple-500/15 text-purple-600 dark:text-purple-400',
                    url: mcpUrl,
                  },
                  {
                    id: 'api-url',
                    label: 'API URL',
                    badge: 'API',
                    badgeClass: 'bg-blue-500/15 text-blue-600 dark:text-blue-400',
                    url: apiUrl,
                  },
                  {
                    id: 'schema-url',
                    label: 'Schema URL',
                    badge: 'JSON Schema',
                    badgeClass: 'bg-muted text-muted-foreground',
                    url: schemaUrl,
                  },
                ] as const
              ).map((ep) => (
                <div
                  key={ep.id}
                  className="flex flex-col gap-2 p-3 sm:flex-row sm:items-center sm:justify-between"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex items-center gap-1.5">
                      <span className="text-sm font-medium">{ep.label}</span>
                      <span
                        className={cn(
                          'rounded-full px-2 py-0.5 text-[10px] font-medium',
                          ep.badgeClass,
                        )}
                      >
                        {ep.badge}
                      </span>
                    </div>
                    <code className="block truncate font-mono text-xs text-muted-foreground">
                      {ep.url}
                    </code>
                  </div>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => void copyText(ep.id, ep.url)}
                    className="shrink-0 self-start sm:self-center"
                  >
                    {copiedId === ep.id ? (
                      <Check className="h-3.5 w-3.5 text-green-600" />
                    ) : (
                      <Copy className="h-3.5 w-3.5" />
                    )}
                    {copiedId === ep.id ? 'Copied' : 'Copy'}
                  </Button>
                </div>
              ))}
            </div>

            {showMcpConfig && (
              <div className="space-y-2 rounded-md border bg-muted/20 p-3">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-xs text-muted-foreground">
                    Streamable HTTP MCP config (Claude Code, Cursor, Antigravity, etc.):
                  </span>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => void copyText('mcp-config', mcpConfigJson)}
                    className="shrink-0"
                  >
                    {copiedId === 'mcp-config' ? (
                      <Check className="h-3.5 w-3.5 text-green-600" />
                    ) : (
                      <Copy className="h-3.5 w-3.5" />
                    )}
                    {copiedId === 'mcp-config' ? 'Copied' : 'Copy JSON'}
                  </Button>
                </div>
                <pre className="overflow-x-auto rounded border bg-background p-2.5 font-mono text-[11px] leading-relaxed text-foreground">
                  {mcpConfigJson}
                </pre>
              </div>
            )}
          </section>

          {/* One-time secret banner */}
          {revealedSecret && (
            <section className="space-y-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-3.5">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <h4 className="text-sm font-medium text-foreground">
                    Key created: {revealedSecret.name}
                  </h4>
                  <p className="text-xs text-muted-foreground">
                    Copy this key now — for security, it will not be shown again.
                  </p>
                </div>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setRevealedSecret(null)}
                >
                  Done
                </Button>
              </div>
              <div className="flex items-center gap-2 rounded border bg-background px-2.5 py-2">
                <code className="min-w-0 flex-1 select-all break-all font-mono text-xs text-foreground">
                  {revealedSecret.secret}
                </code>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => void copyText('new-secret', revealedSecret.secret)}
                  className="shrink-0"
                >
                  {copiedId === 'new-secret' ? (
                    <Check className="h-3.5 w-3.5 text-green-600" />
                  ) : (
                    <Copy className="h-3.5 w-3.5" />
                  )}
                  {copiedId === 'new-secret' ? 'Copied' : 'Copy'}
                </Button>
              </div>
            </section>
          )}

          {/* Keys header & create form */}
          <section className="space-y-3 border-t pt-5">
            <div className="flex items-center justify-between gap-2">
              <div>
                <h3 className="text-sm font-medium">Access keys</h3>
                <p className="text-xs text-muted-foreground">
                  Create Bearer keys scoped to REST API, MCP, or both, with workspace and
                  read/write restrictions.
                </p>
              </div>
              {!creatingKey && (
                <Button type="button" size="sm" onClick={openCreateForm} className="shrink-0">
                  <Plus className="h-3.5 w-3.5" />
                  New key
                </Button>
              )}
            </div>

            {creatingKey && (
              <form
                onSubmit={handleCreateKey}
                className="space-y-4 rounded-md border bg-muted/20 p-4"
              >
                <div className="space-y-1.5">
                  <label htmlFor="api-key-name" className="text-xs font-medium">
                    Key name
                  </label>
                  <Input
                    id="api-key-name"
                    autoFocus
                    value={keyName}
                    onChange={(e) => setKeyName(e.target.value)}
                    placeholder="e.g. Claude Code, Homelab sync"
                    maxLength={80}
                  />
                </div>

                <div className="grid gap-3 sm:grid-cols-2">
                  {/* Service scope */}
                  <div className="space-y-1.5">
                    <span className="block text-xs font-medium">Access scope</span>
                    <div className="grid grid-cols-3 gap-1" role="radiogroup" aria-label="Access scope">
                      {(
                        [
                          { id: 'both', label: 'Both' },
                          { id: 'api', label: 'API' },
                          { id: 'mcp', label: 'MCP' },
                        ] as const
                      ).map((opt) => (
                        <button
                          key={opt.id}
                          type="button"
                          role="radio"
                          aria-checked={accessScope === opt.id}
                          onClick={() => setAccessScope(opt.id)}
                          className={cn(
                            'rounded-md border px-2 py-1.5 text-xs font-medium transition-colors cursor-pointer',
                            accessScope === opt.id
                              ? 'border-foreground bg-accent text-foreground'
                              : 'border-border bg-background text-muted-foreground hover:bg-accent/50',
                          )}
                        >
                          {opt.label}
                        </button>
                      ))}
                    </div>
                  </div>

                  {/* Permission */}
                  <div className="space-y-1.5">
                    <span className="block text-xs font-medium">Permission</span>
                    <div className="grid grid-cols-2 gap-1" role="radiogroup" aria-label="Permission">
                      {(
                        [
                          { id: 'read', label: 'Read-only' },
                          { id: 'write', label: 'Read & write' },
                        ] as const
                      ).map((opt) => (
                        <button
                          key={opt.id}
                          type="button"
                          role="radio"
                          aria-checked={permission === opt.id}
                          onClick={() => setPermission(opt.id)}
                          className={cn(
                            'rounded-md border px-2 py-1.5 text-xs font-medium transition-colors cursor-pointer',
                            permission === opt.id
                              ? 'border-foreground bg-accent text-foreground'
                              : 'border-border bg-background text-muted-foreground hover:bg-accent/50',
                          )}
                        >
                          {opt.label}
                        </button>
                      ))}
                    </div>
                  </div>
                </div>

                {/* Workspace scope */}
                <div className="space-y-2">
                  <span className="block text-xs font-medium">Workspace access</span>
                  <div className="grid grid-cols-2 gap-1.5" role="radiogroup" aria-label="Workspace scope">
                    <button
                      type="button"
                      role="radio"
                      aria-checked={allWorkspaces}
                      onClick={() => setAllWorkspaces(true)}
                      className={cn(
                        'rounded-md border px-2.5 py-1.5 text-left text-xs font-medium transition-colors cursor-pointer',
                        allWorkspaces
                          ? 'border-foreground bg-accent text-foreground'
                          : 'border-border bg-background text-muted-foreground hover:bg-accent/50',
                      )}
                    >
                      All workspaces (incl. future)
                    </button>
                    <button
                      type="button"
                      role="radio"
                      aria-checked={!allWorkspaces}
                      onClick={() => setAllWorkspaces(false)}
                      className={cn(
                        'rounded-md border px-2.5 py-1.5 text-left text-xs font-medium transition-colors cursor-pointer',
                        !allWorkspaces
                          ? 'border-foreground bg-accent text-foreground'
                          : 'border-border bg-background text-muted-foreground hover:bg-accent/50',
                      )}
                    >
                      Selected workspaces
                    </button>
                  </div>

                  {!allWorkspaces && (
                    <div className="max-h-36 space-y-1 overflow-y-auto rounded-md border bg-background p-2">
                      {workspaces.map((ws) => {
                        const checked = selectedWorkspaceIds.includes(ws.id)
                        return (
                          <label
                            key={ws.id}
                            className="flex cursor-pointer items-center gap-2 rounded px-2 py-1 text-xs hover:bg-accent/50"
                          >
                            <input
                              type="checkbox"
                              checked={checked}
                              onChange={() => toggleWorkspaceSelection(ws.id)}
                              className="h-3.5 w-3.5 rounded border-border accent-foreground"
                            />
                            <span className="truncate font-medium">{ws.name}</span>
                          </label>
                        )
                      })}
                    </div>
                  )}
                </div>

                <div className="flex justify-end gap-2 pt-1">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={keySubmitting}
                    onClick={() => {
                      setCreatingKey(false)
                      setKeysError(null)
                    }}
                  >
                    Cancel
                  </Button>
                  <Button type="submit" size="sm" disabled={keySubmitting}>
                    {keySubmitting ? 'Creating…' : 'Create key'}
                  </Button>
                </div>
              </form>
            )}

            {keysError && <p className="text-xs text-destructive">{keysError}</p>}

            {/* Existing keys list */}
            {keysLoading ? (
              <p className="py-4 text-center text-xs text-muted-foreground">Loading keys…</p>
            ) : keys.length === 0 ? (
              <div className="rounded-md border border-dashed py-6 text-center text-xs text-muted-foreground">
                No API or MCP keys yet. Click <strong>New key</strong> to create one.
              </div>
            ) : (
              <div className="divide-y rounded-md border">
                {keys.map((k) => {
                  const wsSummary = k.allWorkspaces
                    ? 'All workspaces (incl. future)'
                    : k.workspaceIds.length === 0
                      ? 'No active workspaces'
                      : k.workspaceIds
                          .map((id) => workspaceNameMap.get(id) ?? 'Deleted workspace')
                          .join(', ')

                  return (
                    <div
                      key={k.id}
                      className="flex flex-col gap-2 p-3 sm:flex-row sm:items-center sm:justify-between"
                    >
                      <div className="min-w-0 space-y-1">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="truncate text-sm font-medium">{k.name}</span>
                          <code className="rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
                            {k.keyPrefix}…
                          </code>
                          {k.allowApi && (
                            <span className="rounded-full bg-blue-500/15 px-2 py-0.5 text-[10px] font-medium text-blue-600 dark:text-blue-400">
                              API
                            </span>
                          )}
                          {k.allowMcp && (
                            <span className="rounded-full bg-purple-500/15 px-2 py-0.5 text-[10px] font-medium text-purple-600 dark:text-purple-400">
                              MCP
                            </span>
                          )}
                          <span className="inline-flex items-center gap-0.5 rounded-full bg-muted px-2 py-0.5 text-[10px] font-medium text-muted-foreground">
                            <Shield className="h-2.5 w-2.5" />
                            {k.permission === 'write' ? 'Read & write' : 'Read-only'}
                          </span>
                        </div>
                        <p className="text-xs text-muted-foreground">
                          Workspaces: <span className="text-foreground/80">{wsSummary}</span>
                        </p>
                        <p className="text-[11px] text-muted-foreground">
                          Created {formatShortDate(k.createdAt)} · Last used{' '}
                          {formatShortDate(k.lastUsedAt)}
                        </p>
                      </div>

                      <div className="flex shrink-0 items-center gap-1.5">
                        {confirmRevokeId === k.id ? (
                          <>
                            <Button
                              type="button"
                              variant="ghost"
                              size="sm"
                              disabled={keySubmitting}
                              onClick={() => setConfirmRevokeId(null)}
                            >
                              Cancel
                            </Button>
                            <Button
                              type="button"
                              variant="destructive"
                              size="sm"
                              disabled={keySubmitting}
                              onClick={() => void handleRevokeKey(k.id)}
                            >
                              Revoke
                            </Button>
                          </>
                        ) : (
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={keySubmitting}
                            onClick={() => setConfirmRevokeId(k.id)}
                            className="border-destructive/30 text-destructive hover:bg-destructive/10 hover:text-destructive"
                          >
                            <Trash2 className="h-3.5 w-3.5" />
                            Revoke
                          </Button>
                        )}
                      </div>
                    </div>
                  )
                })}
              </div>
            )}
          </section>
        </div>
      )}

      {activeTab === 'danger' && (
        <div className="space-y-4">
          <section className="space-y-3 rounded-md border border-destructive/30 bg-destructive/5 p-4">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
              <div>
                <h3 className="text-sm font-medium text-destructive">Delete everything</h3>
                <p className="text-xs text-muted-foreground">
                  Permanently delete your account, all workspaces, API keys, and every document.
                  This action cannot be undone.
                </p>
              </div>
              {!confirmingDelete && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={submitting}
                  onClick={() => setConfirmingDelete(true)}
                  className="shrink-0 self-start border-destructive/30 text-destructive hover:bg-destructive/10 hover:text-destructive sm:self-center"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  Delete everything
                </Button>
              )}
            </div>

            {confirmingDelete && (
              <form
                onSubmit={handleDeleteEverything}
                className="space-y-3 border-t border-destructive/20 pt-3.5"
              >
                <p className="text-xs text-foreground">
                  Type <span className="font-mono font-semibold">{user.username}</span> to
                  permanently delete everything:
                </p>
                <Input
                  autoFocus
                  value={confirmUsername}
                  onChange={(e) => setConfirmUsername(e.target.value)}
                  placeholder={user.username}
                  aria-label="Confirm username to delete everything"
                />
                <div className="flex justify-end gap-2">
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={submitting}
                    onClick={() => {
                      setConfirmingDelete(false)
                      setConfirmUsername('')
                    }}
                  >
                    Cancel
                  </Button>
                  <Button
                    type="submit"
                    variant="destructive"
                    size="sm"
                    disabled={submitting || confirmUsername.trim() !== user.username}
                  >
                    {submitting ? 'Deleting…' : 'Confirm delete everything'}
                  </Button>
                </div>
              </form>
            )}
          </section>

          {error && <p className="text-sm text-destructive">{error}</p>}
        </div>
      )}
    </Dialog>
  )
}
