import type { ReactElement } from "react"
import { Navigate, Route, Routes } from "react-router-dom"

import { useAuth } from "@/components/auth-provider"
import { AdminPage } from "@/pages/admin-page"
import { AuthPage } from "@/pages/auth-page"
import { DownloadsPage } from "@/pages/downloads-page"
import { HomePage } from "@/pages/home-page"
import { UploadPage } from "@/pages/upload-page"

function RequireAuth({
  children,
  adminOnly = false,
}: {
  children: ReactElement
  adminOnly?: boolean
}) {
  const { authenticated, loading, user } = useAuth()

  if (loading) {
    return <div className="min-h-screen bg-background" />
  }

  if (!authenticated || !user) {
    return <Navigate to="/auth" replace />
  }

  if (adminOnly && user.role !== "admin") {
    return <Navigate to="/" replace />
  }

  return children
}

export default function App() {
  return (
    <Routes>
      <Route path="/" element={<HomePage />} />
      <Route path="/auth" element={<AuthPage />} />
      <Route
        path="/upload"
        element={
          <RequireAuth>
            <UploadPage />
          </RequireAuth>
        }
      />
      <Route
        path="/downloads"
        element={
          <RequireAuth>
            <DownloadsPage />
          </RequireAuth>
        }
      />
      <Route
        path="/admin"
        element={
          <RequireAuth adminOnly>
            <AdminPage />
          </RequireAuth>
        }
      />
    </Routes>
  )
}
