import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { BookOpen } from 'lucide-react'
import { api, ApiError, type User } from '@/api/client'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

interface AuthPageProps {
  mode: 'login' | 'signup'
  onAuthenticated: (user: User) => void
}

export function AuthPage({ mode, onAuthenticated }: AuthPageProps) {
  const navigate = useNavigate()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [submitting, setSubmitting] = useState(false)

  const isSignup = mode === 'signup'

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      if (isSignup) {
        const res = await api.auth.signup(username, password)
        onAuthenticated(res.user)
        navigate(`/w/${res.defaultWorkspaceId}/d/${res.defaultDocumentId}`, {
          replace: true,
        })
      } else {
        const res = await api.auth.login(username, password)
        onAuthenticated(res.user)
        navigate('/', { replace: true })
      }
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message)
      } else {
        setError('Something went wrong. Please try again.')
      }
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="flex min-h-screen items-center justify-center bg-sidebar px-4 py-12">
      <div className="w-full max-w-sm rounded-xl border bg-card p-7 shadow-sm">
        <div className="mb-6 flex flex-col items-center text-center">
          <div className="mb-3 flex h-10 w-10 items-center justify-center rounded-lg bg-primary text-primary-foreground">
            <BookOpen className="h-5 w-5" />
          </div>
          <h1 className="text-xl font-semibold tracking-tight">
            {isSignup ? 'Create your kibinotes account' : 'Sign in to kibinotes'}
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            {isSignup
              ? 'Start organizing your notes in workspaces.'
              : 'Welcome back. Enter your credentials to continue.'}
          </p>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="space-y-1.5">
            <label htmlFor="username" className="text-sm font-medium">
              Username
            </label>
            <Input
              id="username"
              name="username"
              autoComplete="username"
              autoFocus
              required
              minLength={3}
              maxLength={32}
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              placeholder="alex"
            />
            {isSignup && (
              <p className="text-xs text-muted-foreground">
                3–32 characters: letters, numbers, hyphens, or underscores.
              </p>
            )}
          </div>

          <div className="space-y-1.5">
            <label htmlFor="password" className="text-sm font-medium">
              Password
            </label>
            <Input
              id="password"
              name="password"
              type="password"
              autoComplete={isSignup ? 'new-password' : 'current-password'}
              required
              minLength={8}
              maxLength={72}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="••••••••"
            />
            {isSignup && (
              <p className="text-xs text-muted-foreground">At least 8 characters.</p>
            )}
          </div>

          {error && (
            <div className="rounded-md border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
              {error}
            </div>
          )}

          <Button type="submit" className="w-full" disabled={submitting}>
            {submitting
              ? isSignup
                ? 'Creating account…'
                : 'Signing in…'
              : isSignup
                ? 'Create account'
                : 'Sign in'}
          </Button>
        </form>

        <div className="mt-6 text-center text-sm text-muted-foreground">
          {isSignup ? (
            <>
              Already have an account?{' '}
              <Link to="/login" className="font-medium text-foreground hover:underline">
                Sign in
              </Link>
            </>
          ) : (
            <>
              New to kibinotes?{' '}
              <Link to="/signup" className="font-medium text-foreground hover:underline">
                Create an account
              </Link>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
