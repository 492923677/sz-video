import { useCallback, useEffect, useState } from "react"
import { ShieldCheck } from "lucide-react"

import { AppShell } from "@/components/app-shell"
import { AdminDashboard } from "@/components/admin-dashboard"
import { apiRequest } from "@/lib/api"
import type { AdminOverview, DepartmentOption } from "@/types/api"

const emptyOverview: AdminOverview = {
  departments: [],
  users: [],
  pendingUsers: [],
  videos: [],
}

export function AdminPage() {
  const [loading, setLoading] = useState(true)
  const [overview, setOverview] = useState<AdminOverview>(emptyOverview)
  const [departments, setDepartments] = useState<DepartmentOption[]>([])

  const refreshAdminState = useCallback(async () => {
    setLoading(true)

    const [overviewResult, sessionResult] = await Promise.all([
      apiRequest<AdminOverview>("/api/admin/overview"),
      apiRequest<{ registerDepartments?: DepartmentOption[] }>("/api/auth/session"),
    ])

    setOverview(overviewResult.response.ok && overviewResult.payload ? overviewResult.payload : emptyOverview)
    setDepartments(sessionResult.payload?.registerDepartments ?? [])
    setLoading(false)
  }, [])

  useEffect(() => {
    void refreshAdminState()
  }, [refreshAdminState])

  return (
    <AppShell currentPath="/admin">
      <section className="mb-8 max-w-3xl">
        <p className="text-sm uppercase tracking-[0.24em] text-muted-foreground">
          Admin Console
        </p>
        <div className="mt-3 flex items-center gap-3">
          <span className="inline-flex size-12 items-center justify-center rounded-2xl bg-foreground text-background">
            <ShieldCheck className="size-5" />
          </span>
          <div>
            <h2 className="text-4xl font-semibold tracking-[-0.04em]">后台管理员</h2>
            <p className="mt-2 text-base leading-7 text-muted-foreground">
              管理部门、人员、注册审批和所有视频资源。
            </p>
          </div>
        </div>
      </section>

      {!loading ? (
        <AdminDashboard
          overview={overview}
          departments={departments}
          onRefresh={refreshAdminState}
        />
      ) : null}
    </AppShell>
  )
}
