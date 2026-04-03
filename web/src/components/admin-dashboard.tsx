/* eslint-disable @next/next/no-img-element */

import { useMemo, useState } from "react"
import { Check, LoaderCircle, PencilLine, Trash2, UserPlus, Wrench } from "lucide-react"
import { toast } from "sonner"

import { apiRequest, buildJSONRequest } from "@/lib/api"
import { formatBytes, formatDate } from "@/lib/format"
import type { AdminOverview, DepartmentOption } from "@/types/api"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"

export function AdminDashboard({
  overview,
  departments,
  onRefresh,
}: {
  overview: AdminOverview
  departments: DepartmentOption[]
  onRefresh: () => Promise<void>
}) {
  const [pendingAction, setPendingAction] = useState<string | null>(null)
  const [newDepartmentName, setNewDepartmentName] = useState("")
  const [departmentNames, setDepartmentNames] = useState<Record<string, string>>({})
  const [newUser, setNewUser] = useState({
    username: "",
    displayName: "",
    password: "",
    departmentId: "",
  })

  const summary = useMemo(() => {
    return {
      activeUsers: overview.users.length,
      pendingUsers: overview.pendingUsers.length,
      departments: overview.departments.length,
      activeVideos: overview.videos.filter((item) => item.status === "active").length,
    }
  }, [overview])

  async function refreshPage() {
    await onRefresh()
  }

  async function runAction(actionKey: string, callback: () => Promise<void>) {
    setPendingAction(actionKey)

    try {
      await callback()
      await refreshPage()
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "操作失败")
    } finally {
      setPendingAction(null)
    }
  }

  return (
    <div className="space-y-6">
      <div className="grid gap-4 md:grid-cols-4">
        <Card className="border-border/60 bg-card/85">
          <CardHeader className="gap-2">
            <CardDescription>部门数</CardDescription>
            <CardTitle className="text-3xl tracking-[-0.04em]">{summary.departments}</CardTitle>
          </CardHeader>
        </Card>
        <Card className="border-border/60 bg-card/85">
          <CardHeader className="gap-2">
            <CardDescription>已生效人员</CardDescription>
            <CardTitle className="text-3xl tracking-[-0.04em]">{summary.activeUsers}</CardTitle>
          </CardHeader>
        </Card>
        <Card className="border-border/60 bg-card/85">
          <CardHeader className="gap-2">
            <CardDescription>待审核注册</CardDescription>
            <CardTitle className="text-3xl tracking-[-0.04em]">{summary.pendingUsers}</CardTitle>
          </CardHeader>
        </Card>
        <Card className="border-border/60 bg-card/85">
          <CardHeader className="gap-2">
            <CardDescription>当前可用视频</CardDescription>
            <CardTitle className="text-3xl tracking-[-0.04em]">{summary.activeVideos}</CardTitle>
          </CardHeader>
        </Card>
      </div>

      <section className="grid gap-6 xl:grid-cols-2">
        <Card className="border-border/60 bg-card/90">
          <CardHeader>
            <CardTitle>新增部门</CardTitle>
            <CardDescription>初始四个部门之外，可继续扩展新的业务部门。</CardDescription>
          </CardHeader>
          <div className="px-6 pb-6">
            <div className="flex gap-3">
              <Input
                value={newDepartmentName}
                onChange={(event) => setNewDepartmentName(event.target.value)}
                placeholder="部门名称"
              />
              <Button
                type="button"
                disabled={!newDepartmentName || pendingAction === "create-department"}
                onClick={() =>
                  void runAction("create-department", async () => {
                    const { response, payload } = await apiRequest<{ message?: string }>(
                      "/api/admin/departments",
                      buildJSONRequest({ name: newDepartmentName })
                    )
                    if (!response.ok) {
                      throw new Error(payload?.message ?? "新增部门失败")
                    }
                    setNewDepartmentName("")
                    toast.success("部门已创建")
                  })
                }
              >
                {pendingAction === "create-department" ? (
                  <LoaderCircle className="animate-spin" data-icon="inline-start" />
                ) : null}
                新建部门
              </Button>
            </div>
          </div>
        </Card>

        <Card className="border-border/60 bg-card/90">
          <CardHeader>
            <CardTitle>新增人员</CardTitle>
            <CardDescription>管理员可直接创建已生效的部门账号。</CardDescription>
          </CardHeader>
          <div className="grid gap-3 px-6 pb-6 md:grid-cols-2">
            <Input
              value={newUser.displayName}
              onChange={(event) =>
                setNewUser((current) => ({ ...current, displayName: event.target.value }))
              }
              placeholder="姓名 / 昵称"
            />
            <Input
              value={newUser.username}
              onChange={(event) =>
                setNewUser((current) => ({ ...current, username: event.target.value }))
              }
              placeholder="登录用户名"
            />
            <Input
              type="password"
              value={newUser.password}
              onChange={(event) =>
                setNewUser((current) => ({ ...current, password: event.target.value }))
              }
              placeholder="初始密码"
            />
            <select
              value={newUser.departmentId}
              onChange={(event) =>
                setNewUser((current) => ({ ...current, departmentId: event.target.value }))
              }
              className="h-10 rounded-lg border border-input bg-transparent px-3 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
            >
              <option value="">选择部门</option>
              {departments.map((department) => (
                <option key={department.id} value={department.id}>
                  {department.name}
                </option>
              ))}
            </select>
            <div className="md:col-span-2">
              <Button
                type="button"
                disabled={
                  !newUser.displayName ||
                  !newUser.username ||
                  !newUser.password ||
                  !newUser.departmentId ||
                  pendingAction === "create-user"
                }
                onClick={() =>
                  void runAction("create-user", async () => {
                    const { response, payload } = await apiRequest<{ message?: string }>(
                      "/api/admin/users",
                      buildJSONRequest(newUser)
                    )
                    if (!response.ok) {
                      throw new Error(payload?.message ?? "新增人员失败")
                    }
                    setNewUser({ username: "", displayName: "", password: "", departmentId: "" })
                    toast.success("人员已创建")
                  })
                }
              >
                {pendingAction === "create-user" ? (
                  <LoaderCircle className="animate-spin" data-icon="inline-start" />
                ) : (
                  <UserPlus data-icon="inline-start" />
                )}
                创建账号
              </Button>
            </div>
          </div>
        </Card>
      </section>

      <section className="grid gap-6 xl:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)]">
        <Card className="border-border/60 bg-card/90">
          <CardHeader>
            <CardTitle>待审核注册</CardTitle>
            <CardDescription>只有管理员审核通过后，注册账号才能正式登录。</CardDescription>
          </CardHeader>
          <div className="space-y-3 px-6 pb-6">
            {overview.pendingUsers.length > 0 ? (
              overview.pendingUsers.map((user) => (
                <div key={user.id} className="rounded-[1.4rem] border border-border/60 bg-background/80 p-4">
                  <div className="flex items-center justify-between gap-4">
                    <div>
                      <p className="font-medium">{user.displayName}</p>
                      <p className="text-sm text-muted-foreground">
                        {user.username} · {user.departmentName || "未分配部门"}
                      </p>
                    </div>
                    <div className="flex gap-2">
                      <Button
                        type="button"
                        size="sm"
                        disabled={pendingAction === `approve-${user.id}`}
                        onClick={() =>
                          void runAction(`approve-${user.id}`, async () => {
                            const { response, payload } = await apiRequest<{ message?: string }>(
                              `/api/admin/users/${user.id}/approve`,
                              { method: "POST" }
                            )
                            if (!response.ok) {
                              throw new Error(payload?.message ?? "审核失败")
                            }
                            toast.success("账号已审核通过")
                          })
                        }
                      >
                        <Check data-icon="inline-start" />
                        通过
                      </Button>
                      <Button
                        type="button"
                        size="sm"
                        variant="outline"
                        disabled={pendingAction === `delete-pending-${user.id}`}
                        onClick={() =>
                          void runAction(`delete-pending-${user.id}`, async () => {
                            const { response, payload } = await apiRequest<{ message?: string }>(
                              `/api/admin/users/${user.id}/delete`,
                              { method: "POST" }
                            )
                            if (!response.ok) {
                              throw new Error(payload?.message ?? "移除失败")
                            }
                            toast.success("待审核账号已移除")
                          })
                        }
                      >
                        <Trash2 data-icon="inline-start" />
                        移除
                      </Button>
                    </div>
                  </div>
                </div>
              ))
            ) : (
              <p className="text-sm text-muted-foreground">当前没有待审核注册申请。</p>
            )}
          </div>
        </Card>

        <Card className="border-border/60 bg-card/90">
          <CardHeader>
            <CardTitle>部门列表</CardTitle>
            <CardDescription>删除部门前，请先移除该部门下的人员和视频。</CardDescription>
          </CardHeader>
          <div className="space-y-3 px-6 pb-6">
            {overview.departments.map((department) => (
              <div key={department.id} className="rounded-[1.4rem] border border-border/60 bg-background/80 p-4">
                <div className="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
                  <div className="min-w-0">
                    <Input
                      value={departmentNames[department.id] ?? department.name}
                      onChange={(event) =>
                        setDepartmentNames((current) => ({
                          ...current,
                          [department.id]: event.target.value,
                        }))
                      }
                      className="h-9 max-w-xs border-none bg-transparent px-0 text-base font-medium shadow-none"
                    />
                  <p className="text-sm text-muted-foreground">
                    {department.userCount} 人 · {department.videoCount} 条视频 · {formatDate(department.createdAt)}
                  </p>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={
                        !((departmentNames[department.id] ?? department.name).trim()) ||
                        (departmentNames[department.id] ?? department.name).trim() === department.name ||
                        pendingAction === `rename-dept-${department.id}`
                      }
                      onClick={() =>
                        void runAction(`rename-dept-${department.id}`, async () => {
                          const { response, payload } = await apiRequest<{ message?: string }>(
                            `/api/admin/departments/${department.id}/rename`,
                            buildJSONRequest({
                              name: (departmentNames[department.id] ?? department.name).trim(),
                            })
                          )
                          if (!response.ok) {
                            throw new Error(payload?.message ?? "部门改名失败")
                          }
                          toast.success("部门名称已更新")
                        })
                      }
                    >
                      <PencilLine data-icon="inline-start" />
                      改名
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={pendingAction === `delete-dept-${department.id}`}
                      onClick={() =>
                        void runAction(`delete-dept-${department.id}`, async () => {
                          const { response, payload } = await apiRequest<{ message?: string }>(
                            `/api/admin/departments/${department.id}/delete`,
                            { method: "POST" }
                          )
                          if (!response.ok) {
                            throw new Error(payload?.message ?? "删除部门失败")
                          }
                          toast.success("部门已删除")
                        })
                      }
                    >
                      <Trash2 data-icon="inline-start" />
                      删除部门
                    </Button>
                  </div>
                </div>
              </div>
            ))}
          </div>
        </Card>
      </section>

      <Card className="border-border/60 bg-card/90">
        <CardHeader>
          <CardTitle>人员列表</CardTitle>
          <CardDescription>部门账号只能上传到本部门或公共池，并且只能下载本部门与公共池视频。</CardDescription>
        </CardHeader>
        <div className="space-y-3 px-6 pb-6">
          {overview.users.map((user) => (
            <div key={user.id} className="flex items-center justify-between gap-4 rounded-[1.4rem] border border-border/60 bg-background/80 p-4">
              <div>
                <div className="flex items-center gap-2">
                  <p className="font-medium">{user.displayName}</p>
                  <Badge variant={user.role === "admin" ? "default" : "secondary"}>
                    {user.role}
                  </Badge>
                </div>
                <p className="text-sm text-muted-foreground">
                  {user.username} · {user.departmentName || "管理员"} · {formatDate(user.createdAt)}
                </p>
              </div>
              {user.role !== "admin" ? (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={pendingAction === `delete-user-${user.id}`}
                  onClick={() =>
                    void runAction(`delete-user-${user.id}`, async () => {
                      const { response, payload } = await apiRequest<{ message?: string }>(
                        `/api/admin/users/${user.id}/delete`,
                        { method: "POST" }
                      )
                      if (!response.ok) {
                        throw new Error(payload?.message ?? "移除失败")
                      }
                      toast.success("人员已移除")
                    })
                  }
                >
                  <Trash2 data-icon="inline-start" />
                  移除
                </Button>
              ) : null}
            </div>
          ))}
        </div>
      </Card>

      <Card className="border-border/60 bg-card/90">
        <CardHeader className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
          <div>
            <CardTitle>全部视频资源</CardTitle>
            <CardDescription>管理员可删除所有部门视频，并执行废弃资源清理。</CardDescription>
          </div>
          <Button
            type="button"
            variant="outline"
            disabled={pendingAction === "cleanup"}
            onClick={() =>
              void runAction("cleanup", async () => {
                const { response, payload } = await apiRequest<{ message?: string; cleanedCount?: number }>(
                  "/api/admin/cleanup",
                  { method: "POST" }
                )
                if (!response.ok) {
                  throw new Error(payload?.message ?? "清理失败")
                }
                toast.success(`已清理 ${payload?.cleanedCount ?? 0} 条废弃资源`)
              })
            }
          >
            {pendingAction === "cleanup" ? (
              <LoaderCircle className="animate-spin" data-icon="inline-start" />
            ) : (
              <Wrench data-icon="inline-start" />
            )}
            清理废弃资源
          </Button>
        </CardHeader>
        <div className="space-y-4 px-6 pb-6">
          {overview.videos.map((video) => (
            <div
              key={video.id}
              className="flex items-center gap-4 overflow-hidden rounded-[1.5rem] border border-border/60 bg-background/85 px-4 py-3"
            >
              <div className="h-[84px] w-[144px] shrink-0 overflow-hidden rounded-[1rem] bg-muted/30">
                {video.coverUrl ? (
                  <img
                    src={video.coverUrl}
                    alt={video.title}
                    className="h-full w-full object-cover"
                  />
                ) : (
                  <div className="flex h-full items-center justify-center text-xs text-muted-foreground">
                    暂无封面
                  </div>
                )}
              </div>

              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant={video.status === "active" ? "secondary" : "outline"}>
                    {video.status}
                  </Badge>
                  <Badge variant="outline">
                    {video.visibilityScope === "public" ? "公共池" : video.departmentName || "部门"}
                  </Badge>
                  <span className="text-xs text-muted-foreground">
                    上传者：{video.uploadedByName || "未知"}
                  </span>
                </div>
                <p className="mt-2 truncate text-sm font-semibold text-foreground">{video.title}</p>
                <p className="truncate text-xs text-muted-foreground">
                  {video.originalFilename} · {formatBytes(video.sizeBytes)}
                </p>
                <p className="truncate text-xs text-muted-foreground">
                  {video.description || "未填写说明"} · {formatDate(video.createdAt)}
                </p>
              </div>

              <Button
                type="button"
                variant="outline"
                disabled={pendingAction === `delete-video-${video.id}`}
                onClick={() =>
                  void runAction(`delete-video-${video.id}`, async () => {
                    const { response, payload } = await apiRequest<{ message?: string }>(
                      `/api/admin/videos/${video.id}/delete`,
                      { method: "POST" }
                    )
                    if (!response.ok) {
                      throw new Error(payload?.message ?? "删除失败")
                    }
                    toast.success("视频已彻底删除")
                  })
                }
              >
                {pendingAction === `delete-video-${video.id}` ? (
                  <LoaderCircle className="animate-spin" data-icon="inline-start" />
                ) : (
                  <Trash2 data-icon="inline-start" />
                )}
                彻底删除
              </Button>
            </div>
          ))}
        </div>
      </Card>
    </div>
  )
}
