import { useEffect, useState } from "react"
import { Link, useNavigate } from "react-router-dom"
import { LoaderCircle, LockKeyhole, UserPlus } from "lucide-react"
import { toast } from "sonner"

import { useAuth } from "@/components/auth-provider"
import { AppShell } from "@/components/app-shell"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { apiRequest, buildJSONRequest } from "@/lib/api"

type Mode = "login" | "register"

export function AuthPage() {
  const navigate = useNavigate()
  const { authenticated, loading, registerDepartments, setSessionFromPayload, refreshSession } = useAuth()
  const [mode, setMode] = useState<Mode>("login")
  const [submitting, setSubmitting] = useState(false)
  const [loginForm, setLoginForm] = useState({ username: "", password: "" })
  const [registerForm, setRegisterForm] = useState({
    username: "",
    displayName: "",
    password: "",
    departmentId: "",
  })

  useEffect(() => {
    if (!loading && authenticated) {
      void navigate("/", { replace: true })
    }
  }, [authenticated, loading, navigate])

  async function handleLogin(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSubmitting(true)

    try {
      const { response, payload } = await apiRequest<{
        message?: string
        success?: boolean
        user?: unknown
      }>("/api/auth/login", buildJSONRequest(loginForm))

      if (!response.ok) {
        throw new Error(payload?.message ?? "登录失败")
      }

      await refreshSession()
      toast.success("登录成功，欢迎回来")
      navigate("/", { replace: true })
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "登录失败")
    } finally {
      setSubmitting(false)
    }
  }

  async function handleRegister(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setSubmitting(true)

    try {
      const { response, payload } = await apiRequest<{ message?: string }>(
        "/api/auth/register",
        buildJSONRequest({
          username: registerForm.username,
          displayName: registerForm.displayName,
          password: registerForm.password,
          departmentId: registerForm.departmentId,
        })
      )

      if (!response.ok) {
        throw new Error(payload?.message ?? "注册失败")
      }

      toast.success(payload?.message ?? "注册申请已提交")
      setMode("login")
      setRegisterForm({
        username: "",
        displayName: "",
        password: "",
        departmentId: "",
      })
      setSessionFromPayload({
        authenticated: false,
        registerDepartments,
      })
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "注册失败")
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <AppShell currentPath="/auth">
      <section className="mx-auto grid max-w-6xl gap-6 lg:grid-cols-[minmax(0,1.05fr)_minmax(420px,0.95fr)]">
        <div className="rounded-[2rem] border border-border/60 bg-card/85 px-8 py-10 shadow-[0_30px_120px_-60px_rgba(15,23,42,0.4)]">
          <p className="text-sm uppercase tracking-[0.24em] text-muted-foreground">
            Secure Access
          </p>
          <h2 className="mt-4 text-4xl font-semibold tracking-[-0.04em]">
            登录后进入部门视频工作台
          </h2>
          <div className="mt-6 space-y-4 text-sm leading-7 text-muted-foreground">
            <p>部门账号只能看到自己部门和公共池的内容，管理员可以统一管理部门、人员和视频资源。</p>
            <p>注册申请提交后，需要管理员在后台审核通过，账号才会正式生效。</p>
          </div>
          <div className="mt-8 grid gap-4 md:grid-cols-2">
            <Card className="border-border/60 bg-background/80">
              <CardHeader className="gap-2">
                <CardDescription>公共池</CardDescription>
                <CardTitle className="text-xl">所有登录成员可下载</CardTitle>
              </CardHeader>
            </Card>
            <Card className="border-border/60 bg-background/80">
              <CardHeader className="gap-2">
                <CardDescription>部门池</CardDescription>
                <CardTitle className="text-xl">严格按部门隔离</CardTitle>
              </CardHeader>
            </Card>
          </div>
        </div>

        <Card className="border-border/60 bg-card/90 shadow-[0_30px_120px_-60px_rgba(15,23,42,0.42)]">
          <CardHeader className="gap-4">
            <div className="inline-flex rounded-full border border-border/70 bg-background p-1">
              <button
                type="button"
                onClick={() => setMode("login")}
                className={`rounded-full px-4 py-2 text-sm transition ${mode === "login" ? "bg-foreground text-background" : "text-muted-foreground"}`}
              >
                登录
              </button>
              <button
                type="button"
                onClick={() => setMode("register")}
                className={`rounded-full px-4 py-2 text-sm transition ${mode === "register" ? "bg-foreground text-background" : "text-muted-foreground"}`}
              >
                注册
              </button>
            </div>

            <div>
              <CardTitle className="text-2xl tracking-[-0.03em]">
                {mode === "login" ? "账号登录" : "提交注册申请"}
              </CardTitle>
              <CardDescription className="mt-2 leading-6">
                {mode === "login"
                  ? "管理员和部门账号都从这里登录，登录态会持久保留在当前浏览器。"
                  : "注册只能申请部门账号，提交后等待管理员后台审批。"}
              </CardDescription>
            </div>
          </CardHeader>

          <CardContent>
            {mode === "login" ? (
              <form className="flex flex-col gap-4" onSubmit={handleLogin}>
                <Input
                  value={loginForm.username}
                  onChange={(event) =>
                    setLoginForm((current) => ({ ...current, username: event.target.value }))
                  }
                  placeholder="用户名"
                />
                <Input
                  type="password"
                  value={loginForm.password}
                  onChange={(event) =>
                    setLoginForm((current) => ({ ...current, password: event.target.value }))
                  }
                  placeholder="密码"
                />
                <Button type="submit" disabled={submitting || !loginForm.username || !loginForm.password}>
                  {submitting ? (
                    <LoaderCircle className="animate-spin" data-icon="inline-start" />
                  ) : (
                    <LockKeyhole data-icon="inline-start" />
                  )}
                  登录并进入
                </Button>
              </form>
            ) : (
              <form className="flex flex-col gap-4" onSubmit={handleRegister}>
                <Input
                  value={registerForm.displayName}
                  onChange={(event) =>
                    setRegisterForm((current) => ({ ...current, displayName: event.target.value }))
                  }
                  placeholder="姓名 / 昵称"
                />
                <Input
                  value={registerForm.username}
                  onChange={(event) =>
                    setRegisterForm((current) => ({ ...current, username: event.target.value }))
                  }
                  placeholder="登录用户名"
                />
                <Input
                  type="password"
                  value={registerForm.password}
                  onChange={(event) =>
                    setRegisterForm((current) => ({ ...current, password: event.target.value }))
                  }
                  placeholder="登录密码"
                />
                <select
                  value={registerForm.departmentId}
                  onChange={(event) =>
                    setRegisterForm((current) => ({ ...current, departmentId: event.target.value }))
                  }
                  className="h-10 rounded-lg border border-input bg-transparent px-3 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
                >
                  <option value="">选择所属部门</option>
                  {registerDepartments.map((department) => (
                    <option key={department.id} value={department.id}>
                      {department.name}
                    </option>
                  ))}
                </select>
                <Button
                  type="submit"
                  disabled={
                    submitting ||
                    !registerForm.displayName ||
                    !registerForm.username ||
                    !registerForm.password ||
                    !registerForm.departmentId
                  }
                >
                  {submitting ? (
                    <LoaderCircle className="animate-spin" data-icon="inline-start" />
                  ) : (
                    <UserPlus data-icon="inline-start" />
                  )}
                  提交注册申请
                </Button>
              </form>
            )}

            <p className="mt-5 text-xs leading-6 text-muted-foreground">
              返回 <Link to="/" className="underline underline-offset-4">首页</Link>
            </p>
          </CardContent>
        </Card>
      </section>
    </AppShell>
  )
}
