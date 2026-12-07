import { useEffect, useState } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useNavigate } from 'react-router'
import { Loader2 } from 'lucide-react'
import { api, type User } from '@/api/client'
import { AuthPage } from '@/pages/AuthPage'
import { WorkspacePage } from '@/pages/WorkspacePage'
import { useTheme } from '@/hooks/useTheme'

function HomeRedirect() {
  const navigate = useNavigate()
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    let cancelled = false
    api.workspaces
      .list()
      .then((res) => {
        if (cancelled) return
        const list = res.workspaces
        if (list.length === 0) {
          setFailed(true)
          return
        }
        try {
          const saved = window.localStorage.getItem('kibinotes:lastLocation')
          if (saved) {
            const parsed = JSON.parse(saved) as { workspaceId?: string; docId?: string }
            const match = list.find((w) => w.id === parsed.workspaceId)
            if (match && parsed.docId) {
              navigate(`/w/${match.id}/d/${parsed.docId}`, { replace: true })
              return
            }
          }
        } catch {
          // ignore storage errors
        }
        const first = list[0]
        navigate(`/w/${first.id}/d/${first.rootDocumentId}`, { replace: true })
      })
      .catch(() => {
        if (!cancelled) navigate('/login', { replace: true })
      })
    return () => {
      cancelled = true
    }
  }, [navigate])

  if (failed) {
    return (
      <div className="flex h-screen items-center justify-center text-sm text-muted-foreground">
        No workspaces found.
      </div>
    )
  }

  return (
    <div className="flex h-screen items-center justify-center gap-2 text-sm text-muted-foreground">
      <Loader2 className="h-4 w-4 animate-spin" />
      Opening workspace…
    </div>
  )
}

export function App() {
  const [user, setUser] = useState<User | null>(null)
  const [checkingAuth, setCheckingAuth] = useState(true)
  const { theme, preference, setPreference } = useTheme()

  useEffect(() => {
    let cancelled = false
    api.auth
      .me()
      .then((res) => {
        if (!cancelled) {
          setUser(res.user)
          setCheckingAuth(false)
        }
      })
      .catch(() => {
        if (!cancelled) {
          setUser(null)
          setCheckingAuth(false)
        }
      })
    return () => {
      cancelled = true
    }
  }, [])

  const clearLocalUserData = () => {
    try {
      window.localStorage.removeItem('kibinotes:lastLocation')
      for (const key of Object.keys(window.localStorage)) {
        if (key.startsWith('kibinotes:expanded:') || key.startsWith('kibinotes:collapsed:')) {
          window.localStorage.removeItem(key)
        }
      }
    } catch {
      // ignore
    }
  }

  const handleLogout = async () => {
    try {
      await api.auth.logout()
    } finally {
      setUser(null)
      try {
        window.localStorage.removeItem('kibinotes:lastLocation')
      } catch {
        // ignore
      }
    }
  }

  const handleDeleteAccount = async () => {
    await api.auth.deleteAccount()
    setUser(null)
    clearLocalUserData()
  }

  if (checkingAuth) {
    return (
      <div className="flex h-screen items-center justify-center gap-2 text-sm text-muted-foreground">
        <Loader2 className="h-4 w-4 animate-spin" />
        Loading kibinotes…
      </div>
    )
  }

  return (
    <BrowserRouter>
      <Routes>
        <Route
          path="/login"
          element={
            user ? (
              <Navigate to="/" replace />
            ) : (
              <AuthPage mode="login" onAuthenticated={setUser} />
            )
          }
        />
        <Route
          path="/signup"
          element={
            user ? (
              <Navigate to="/" replace />
            ) : (
              <AuthPage mode="signup" onAuthenticated={setUser} />
            )
          }
        />
        <Route
          path="/w/:workspaceId/d/:docId"
          element={
            user ? (
              <WorkspacePage
                user={user}
                theme={theme}
                themePreference={preference}
                onThemePreferenceChange={setPreference}
                onLogout={handleLogout}
                onDeleteAccount={handleDeleteAccount}
              />
            ) : (
              <Navigate to="/login" replace />
            )
          }
        />
        <Route
          path="/w/:workspaceId"
          element={
            user ? (
              <WorkspacePage
                user={user}
                theme={theme}
                themePreference={preference}
                onThemePreferenceChange={setPreference}
                onLogout={handleLogout}
                onDeleteAccount={handleDeleteAccount}
              />
            ) : (
              <Navigate to="/login" replace />
            )
          }
        />
        <Route
          path="/"
          element={user ? <HomeRedirect /> : <Navigate to="/login" replace />}
        />
        <Route
          path="*"
          element={<Navigate to={user ? '/' : '/login'} replace />}
        />
      </Routes>
    </BrowserRouter>
  )
}
