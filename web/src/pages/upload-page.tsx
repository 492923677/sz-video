import { AppShell } from "@/components/app-shell"
import { UploadPanel } from "@/components/upload-panel"

export function UploadPage() {
  return (
    <AppShell currentPath="/upload">
      <section className="mb-8 max-w-2xl">
        <p className="text-sm uppercase tracking-[0.24em] text-muted-foreground">
          Upload Center
        </p>
        <h2 className="mt-3 text-4xl font-semibold tracking-[-0.04em]">
          商务视频上传台
        </h2>
        <p className="mt-4 text-base leading-7 text-muted-foreground">
          默认上传到当前部门，也可投递到公共池；管理员可指定任意部门。
        </p>
      </section>

      <UploadPanel />
    </AppShell>
  )
}
