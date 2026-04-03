import type { ReactNode } from "react"
import { Link, useNavigate } from "react-router-dom"
import { LogOut } from "lucide-react"
import { toast } from "sonner"

import { useAuth } from "@/components/auth-provider"
import { BrandLogo } from "@/components/brand-logo"
import { Button } from "@/components/ui/button"
import { apiRequest } from "@/lib/api"
import { cn } from "@/lib/utils"

export function AppShell({
  children,
  currentPath,
}: {
  children: ReactNode
  currentPath: string
}) {
  const navigate = useNavigate()
  const { authenticated, user, clearSession } = useAuth()

  const navigation = authenticated
    ? [
        { to: "/", label: "概览" },
        { to: "/upload", label: "上传中心" },
        { to: "/downloads", label: "下载列表" },
        ...(user?.role === "admin" ? [{ to: "/admin", label: "后台管理" }] : []),
      ]
    : [{ to: "/", label: "概览" }, { to: "/auth", label: "登录 / 注册" }]

  async function handleLogout() {
    await apiRequest("/api/auth/logout", { method: "POST" })
    clearSession()
    toast.success("已退出登录")
    navigate("/auth", { replace: true })
  }

  return (
    <div className="relative min-h-screen overflow-hidden bg-background text-foreground">
      <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(circle_at_top_left,rgba(47,87,255,0.12),transparent_28%),radial-gradient(circle_at_bottom_right,rgba(12,15,20,0.08),transparent_34%)]" />
      <div className="pointer-events-none absolute inset-0 bg-[linear-gradient(rgba(15,23,42,0.035)_1px,transparent_1px),linear-gradient(90deg,rgba(15,23,42,0.035)_1px,transparent_1px)] bg-[size:72px_72px] [mask-image:linear-gradient(to_bottom,white,rgba(255,255,255,0.2))]" />
      <div className="relative mx-auto flex min-h-screen w-full max-w-7xl flex-col px-6 pb-14 pt-6 md:px-8">
        <header className="flex flex-col gap-5 border-b border-border/70 pb-6 md:flex-row md:items-center md:justify-between">
          <div className="space-y-2">
            <p className="text-xs font-semibold uppercase tracking-[0.28em] text-muted-foreground">
              Video Distribution Platform
            </p>
            <div className="flex items-center gap-4">
              <BrandLogo size={56} className="rounded-[1.5rem]" />
              <div>
                <h1 className="text-2xl font-semibold tracking-[-0.03em] text-balance md:text-3xl">
                  抖汇聚视频号分发平台
                </h1>
              </div>
            </div>
            <div>
              <p className="max-w-2xl text-sm text-muted-foreground md:text-base">
                登录后按部门隔离访问，公共池面向所有已登录成员开放。
              </p>
            </div>
          </div>

          <div className="flex flex-col gap-3 md:items-end">
            <nav className="flex flex-wrap items-center gap-2">
              {navigation.map((item) => {
                const active = currentPath === item.to

                return (
                  <Link
                    key={item.to}
                    to={item.to}
                    className={cn(
                      "rounded-full border px-4 py-2 text-sm font-medium transition",
                      active
                        ? "border-foreground bg-foreground text-background"
                        : "border-border/80 bg-background/80 text-muted-foreground hover:border-foreground/20 hover:text-foreground"
                    )}
                  >
                    {item.label}
                  </Link>
                )
              })}
            </nav>

            {authenticated && user ? (
              <div className="flex items-center gap-3">
                <div className="text-right">
                  <p className="text-sm font-medium">{user.displayName}</p>
                  <p className="text-xs text-muted-foreground">
                    {user.role === "admin" ? "管理员" : user.departmentName || "未分配部门"}
                  </p>
                </div>
                <Button type="button" variant="outline" onClick={handleLogout}>
                  <LogOut data-icon="inline-start" />
                  退出
                </Button>
              </div>
            ) : null}
          </div>
        </header>

        <main className="flex-1 py-10">{children}</main>
      </div>
    </div>
  )
}
