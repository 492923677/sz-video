import { useAuth } from "@/components/auth-provider"
import { AppShell } from "@/components/app-shell"
import { VideoLibrary } from "@/components/video-library"

export function DownloadsPage() {
  const { user } = useAuth()

  return (
    <AppShell currentPath="/downloads">
      <section className="mb-8 max-w-3xl">
        <p className="text-sm uppercase tracking-[0.24em] text-muted-foreground">
          Downloads
        </p>
        <h2 className="mt-3 text-4xl font-semibold tracking-[-0.04em]">
          视频下载列表
        </h2>
        <p className="mt-4 text-base leading-7 text-muted-foreground">
          {user?.role === "admin"
            ? "管理员默认查看全部视频，也可以切换到公共池或某个部门单独筛选。"
            : "默认显示你所在部门的视频，也可以切换到公共池查看共享内容。点击下载后会立刻从可见视图中消失。"}
        </p>
      </section>

      <VideoLibrary initialVideos={[]} />
    </AppShell>
  )
}
