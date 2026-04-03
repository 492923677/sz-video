import {
  createContext,
  type ReactNode,
  useContext,
  useEffect,
  useMemo,
  useState,
} from "react"

import { apiRequest } from "@/lib/api"
import type { DepartmentOption, SessionSnapshot, SessionUser } from "@/types/api"

type AuthContextValue = {
  loading: boolean
  authenticated: boolean
  user: SessionUser | null
  registerDepartments: DepartmentOption[]
  refreshSession: () => Promise<void>
  setSessionFromPayload: (payload: SessionSnapshot) => void
  clearSession: () => void
}

const AuthContext = createContext<AuthContextValue | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [loading, setLoading] = useState(true)
  const [authenticated, setAuthenticated] = useState(false)
  const [user, setUser] = useState<SessionUser | null>(null)
  const [registerDepartments, setRegisterDepartments] = useState<DepartmentOption[]>([])

  async function refreshSession() {
    setLoading(true)

    try {
      const { response, payload } = await apiRequest<SessionSnapshot>("/api/auth/session")

      if (!response.ok || !payload) {
        setAuthenticated(false)
        setUser(null)
        setRegisterDepartments([])
        return
      }

      setSessionFromPayload(payload)
    } finally {
      setLoading(false)
    }
  }

  function setSessionFromPayload(payload: SessionSnapshot) {
    setAuthenticated(!!payload.authenticated && !!payload.user)
    setUser(payload.user ?? null)
    setRegisterDepartments(payload.registerDepartments ?? [])
  }

  function clearSession() {
    setAuthenticated(false)
    setUser(null)
  }

  useEffect(() => {
    void refreshSession()
  }, [])

  const value = useMemo<AuthContextValue>(
    () => ({
      loading,
      authenticated,
      user,
      registerDepartments,
      refreshSession,
      setSessionFromPayload,
      clearSession,
    }),
    [authenticated, loading, registerDepartments, user]
  )

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  const context = useContext(AuthContext)

  if (!context) {
    throw new Error("useAuth must be used within AuthProvider")
  }

  return context
}
