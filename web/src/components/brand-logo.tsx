import { cn } from "@/lib/utils"

export function BrandLogo({
  className,
  imageClassName,
  size = 48,
}: {
  className?: string
  imageClassName?: string
  size?: number
}) {
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center justify-center overflow-hidden rounded-[1.4rem] border border-border/60 bg-white shadow-[0_18px_45px_-28px_rgba(15,23,42,0.35)]",
        className
      )}
      style={{ width: size, height: size }}
    >
      <img
        src="/web/video/logo.png"
        alt="抖汇聚视频号分发平台"
        className={cn("h-full w-full object-cover", imageClassName)}
      />
    </span>
  )
}
