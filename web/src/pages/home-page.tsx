import { useEffect, useState } from "react"
import { ArrowRight } from "lucide-react"
import { Link } from "react-router-dom"

import { useAuth } from "@/components/auth-provider"
import { AppShell } from "@/components/app-shell"
import { BrandLogo } from "@/components/brand-logo"
import { Badge } from "@/components/ui/badge"
import { buttonVariants } from "@/components/ui/button-variants"
import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { apiRequest } from "@/lib/api"
import { formatBytes, formatDate } from "@/lib/format"
import { cn } from "@/lib/utils"
import type { DashboardSnapshot } from "@/types/api"

const emptySnapshot: DashboardSnapshot = {
  availableCount: 0,
  deletedCount: 0,
  totalBytes: 0,
  recentVideos: [],
}

export function HomePage() {
  const { authenticated, user } = useAuth()
  const [snapshot, setSnapshot] = useState<DashboardSnapshot>(emptySnapshot)

  useEffect(() => {
    if (!authenticated) {
      setSnapshot(emptySnapshot)
      return
    }

    let active = true

    void apiRequest<DashboardSnapshot>("/api/dashboard").then(({ response, payload }) => {
      if (!active || !response.ok || !payload) {
        return
      }

      setSnapshot(payload)
    })

    return () => {
      active = false
    }
  }, [authenticated])

  return (
    <AppShell currentPath="/">
      <div className="grid gap-6 xl:grid-cols-[minmax(0,1.2fr)_minmax(360px,0.8fr)]">
        <section className="rounded-[2rem] border border-border/60 bg-card/85 px-7 py-8 shadow-[0_30px_120px_-60px_rgba(15,23,42,0.4)] backdrop-blur md:px-10 md:py-10">
          <Badge variant="secondary" className="mb-5">
            Business · Modern · Minimal
          </Badge>
          <div className="max-w-3xl space-y-6">
            <div className="flex flex-col gap-4 sm:flex-row sm:items-center">
              <BrandLogo size={78} className="rounded-[1.8rem]" />
              <div className="space-y-2">
                <h2 className="text-4xl font-semibold tracking-[-0.04em]">
                  抖汇聚视频号分发平台
                </h2>
                {authenticated && user ? (
                  <p className="text-sm text-muted-foreground">
                    欢迎回来，{user.displayName}
                  </p>
                ) : null}
              </div>
            </div>
            <p className="text-base leading-7 text-muted-foreground">
              {authenticated
                ? "上传时可投递到本部门或公共池，下载时会立即从可见列表中移除。"
                : "系统采用持久化登录，会按部门隔离视频访问权限，并保留公共池给所有已登录成员使用。"}
            </p>
            <div className="flex flex-wrap gap-3">
              {authenticated ? (
                <>
                  <Link to="/upload" className={cn(buttonVariants({ size: "lg" }))}>
                    进入上传中心
                    <ArrowRight data-icon="inline-end" />
                  </Link>
                  <Link
                    to="/downloads"
                    className={cn(buttonVariants({ size: "lg", variant: "outline" }))}
                  >
                    查看下载列表
                  </Link>
                </>
              ) : (
                <Link to="/auth" className={cn(buttonVariants({ size: "lg" }))}>
                  登录 / 注册
                  <ArrowRight data-icon="inline-end" />
                </Link>
              )}
            </div>
          </div>
        </section>

        <section className="grid gap-4">
          <Card className="border-border/60 bg-card/85">
            <CardHeader className="gap-2">
              <CardDescription>当前可见资源</CardDescription>
              <CardTitle className="text-3xl tracking-[-0.04em]">
                {snapshot.availableCount}
              </CardTitle>
            </CardHeader>
          </Card>
          <Card className="border-border/60 bg-card/85">
            <CardHeader className="gap-2">
              <CardDescription>等待物理清理</CardDescription>
              <CardTitle className="text-3xl tracking-[-0.04em]">
                {snapshot.deletedCount}
              </CardTitle>
            </CardHeader>
          </Card>
          <Card className="border-border/60 bg-card/85">
            <CardHeader className="gap-2">
              <CardDescription>最近 3 条总大小</CardDescription>
              <CardTitle className="text-3xl tracking-[-0.04em]">
                {formatBytes(snapshot.totalBytes)}
              </CardTitle>
            </CardHeader>
          </Card>
        </section>
      </div>

      <section className="mt-10 rounded-[2rem] border border-border/60 bg-card/85 p-6 md:p-8">
        <div className="flex flex-col gap-2 md:flex-row md:items-end md:justify-between">
          <div>
            <p className="text-sm text-muted-foreground">最近上传</p>
            <h3 className="text-2xl font-semibold tracking-[-0.03em]">
              最新可见视频
            </h3>
          </div>
          {authenticated ? (
            <Link to="/downloads" className={cn(buttonVariants({ variant: "outline" }))}>
              打开完整列表
            </Link>
          ) : null}
        </div>

        <div className="mt-6 grid gap-4 lg:grid-cols-3">
          {snapshot.recentVideos.length > 0 ? (
            snapshot.recentVideos.map((video) => (
              <div
                key={video.id}
                className="rounded-[1.5rem] border border-border/60 bg-background/90 p-5"
              >
                <div className="mb-4 aspect-video overflow-hidden rounded-[1.2rem] bg-muted/30">
                  {video.coverUrl ? (
                    <img
                      src={video.coverUrl}
                      alt={video.title}
                      className="h-full w-full object-cover"
                    />
                  ) : (
                    <div className="flex h-full items-center justify-center text-sm text-muted-foreground">
                      暂无封面
                    </div>
                  )}
                </div>
                <div className="space-y-2">
                  <p className="text-xs uppercase tracking-[0.24em] text-muted-foreground">
                    {video.scopeLabel}
                  </p>
                  <h4 className="text-lg font-medium">{video.title}</h4>
                  <p className="text-sm text-muted-foreground">
                    {video.description || "暂无说明"}
                  </p>
                  <p className="text-sm text-muted-foreground">
                    {formatBytes(video.sizeBytes)} · {formatDate(video.createdAt)}
                  </p>
                </div>
              </div>
            ))
          ) : (
            <div className="rounded-[1.5rem] border border-dashed border-border/70 bg-muted/20 p-6 text-sm text-muted-foreground lg:col-span-3">
              {authenticated
                ? "还没有可见视频，先去上传中心放入第一条素材。"
                : "登录后即可查看你的部门视频和公共池内容。"}
            </div>
          )}
        </div>
      </section>
    </AppShell>
  )
}
