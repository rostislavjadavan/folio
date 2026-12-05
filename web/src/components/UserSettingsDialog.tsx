import { useEffect, useState } from 'react'
import { LogOut, Monitor, Moon, Sun, Trash2 } from 'lucide-react'
import type { User } from '@/api/client'
import type { ThemePreference } from '@/hooks/useTheme'
import { Dialog } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

interface UserSettingsDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  user: User
  themePreference: ThemePreference
  onThemePreferenceChange: (pref: ThemePreference) => void
  onLogout: () => Promise<void>
  onDeleteAccount: () => Promise<void>
}

const THEME_OPTIONS: Array<{
  id: ThemePreference
  label: string
  Icon: typeof Sun
}> = [
  { id: 'light', label: 'Light', Icon: Sun },
  { id: 'dark', label: 'Dark', Icon: Moon },
  { id: 'system', label: 'System', Icon: Monitor },
]

export function UserSettingsDialog({
  open,
  onOpenChange,
  user,
  themePreference,
  onThemePreferenceChange,
  onLogout,
  onDeleteAccount,
}: UserSettingsDialogProps) {
  const [confirmingDelete, setConfirmingDelete] = useState(false)
  const [confirmUsername, setConfirmUsername] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (open) {
      setConfirmingDelete(false)
      setConfirmUsername('')
      setError(null)
    }
  }, [open])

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

  return (
    <Dialog
      open={open}
      onOpenChange={onOpenChange}
      title="User settings"
      description={`Signed in as @${user.username}`}
      className="max-w-lg"
    >
      <div className="space-y-6">
        {/* Appearance */}
        <section className="space-y-2.5">
          <div>
            <h3 className="text-sm font-medium">Appearance</h3>
            <p className="text-xs text-muted-foreground">
              Choose how Folio looks on this browser.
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

        {/* Session / Logout */}
        <section className="flex items-center justify-between gap-4 border-t pt-5">
          <div>
            <h3 className="text-sm font-medium">Session</h3>
            <p className="text-xs text-muted-foreground">
              Sign out of Folio on this browser.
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

        {/* Danger Zone: Delete Everything */}
        <section className="space-y-3 border-t pt-5">
          <div className="flex items-center justify-between gap-4">
            <div>
              <h3 className="text-sm font-medium text-destructive">Delete everything</h3>
              <p className="text-xs text-muted-foreground">
                Permanently delete your account, all workspaces, and every document.
              </p>
            </div>
            {!confirmingDelete && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={submitting}
                onClick={() => setConfirmingDelete(true)}
                className="shrink-0 border-destructive/30 text-destructive hover:bg-destructive/10 hover:text-destructive"
              >
                <Trash2 className="h-3.5 w-3.5" />
                Delete everything
              </Button>
            )}
          </div>

          {confirmingDelete && (
            <form
              onSubmit={handleDeleteEverything}
              className="space-y-3 rounded-md border border-destructive/30 bg-destructive/5 p-3.5"
            >
              <p className="text-xs text-foreground">
                This cannot be undone. Type{' '}
                <span className="font-mono font-semibold">{user.username}</span> to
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
    </Dialog>
  )
}
