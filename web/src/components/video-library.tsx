/* eslint-disable @next/next/no-img-element */

import { useEffect, useMemo, useState } from "react"
import {
  Copy,
  Download,
  LayoutGrid,
  List,
  LoaderCircle,
  RefreshCw,
  VideoIcon,
  X,
} from "lucide-react"
import { toast } from "sonner"

import { useAuth } from "@/components/auth-provider"
import { claimCopies, getRandomClaimCopy } from "@/lib/claim-copy"
import { apiUrl, buildJSONRequest } from "@/lib/api"
import { formatBytes, formatDate } from "@/lib/format"
import { cn } from "@/lib/utils"
import type { VideoCard } from "@/types/api"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"

type ViewMode = "grid" | "list"
type FilterMode = "all" | "public" | "department"

const SESSION_STORAGE_KEY = "video-platform-session-id"
const SYNC_INTERVAL_MS = 5000
const CLAIM_RENEW_INTERVAL_MS = 30000

function createFallbackSessionId() {
  const timestamp = Date.now().toString(36)
  const randomPart = Array.from({ length: 4 }, () =>
    Math.floor(Math.random() * 0xffffffff)
      .toString(36)
      .padStart(7, "0")
  ).join("")

  return `session-${timestamp}-${randomPart}`
}

function generateBrowserSessionId() {
  if (
    typeof globalThis.crypto !== "undefined" &&
    typeof globalThis.crypto.randomUUID === "function"
  ) {
    return globalThis.crypto.randomUUID()
  }

  return createFallbackSessionId()
}

function getBrowserSessionId() {
  const existing = window.localStorage.getItem(SESSION_STORAGE_KEY)

  if (existing) {
    return existing
  }

  const nextId = generateBrowserSessionId()
  window.localStorage.setItem(SESSION_STORAGE_KEY, nextId)
  return nextId
}

function buildRequestInit(sessionId: string) {
  return buildJSONRequest({ sessionId })
}

function isIgnorableNetworkError(error: unknown) {
  return (
    error instanceof TypeError ||
    (error instanceof Error && /fetch|network|load failed/i.test(error.message))
  )
}

export function VideoLibrary({
  initialVideos,
}: {
  initialVideos: VideoCard[]
}) {
  const { user } = useAuth()
  const [viewMode, setViewMode] = useState<ViewMode>("grid")
  const [filterMode, setFilterMode] = useState<FilterMode>("all")
  const [selectedDepartmentName, setSelectedDepartmentName] = useState<string>("")
  const [sessionId, setSessionId] = useState<string | null>(null)
  const [videos, setVideos] = useState(initialVideos)
  const [syncing, setSyncing] = useState(false)
  const [claimingId, setClaimingId] = useState<string | null>(null)
  const [downloadingId, setDownloadingId] = useState<string | null>(null)
  const [claimingVideoId, setClaimingVideoId] = useState<string | null>(null)
  const [claimCopy, setClaimCopy] = useState<string>(claimCopies[0])

  const claimingVideo = useMemo(
    () => videos.find((video) => video.id === claimingVideoId) ?? null,
    [claimingVideoId, videos]
  )

  const departmentOptions = useMemo(() => {
    const values = new Set<string>()

    for (const video of videos) {
      if (video.visibilityScope === "department" && video.departmentName) {
        values.add(video.departmentName)
      }
    }

    if (user?.role !== "admin" && user?.departmentName) {
      values.add(user.departmentName)
    }

    return Array.from(values)
  }, [user?.departmentName, user?.role, videos])

  const filteredVideos = useMemo(() => {
    if (filterMode === "public") {
      return videos.filter((video) => video.visibilityScope === "public")
    }

    if (filterMode === "department") {
      const fallbackDepartment = user?.departmentName ?? departmentOptions[0] ?? ""
      const targetDepartment = selectedDepartmentName || fallbackDepartment

      return videos.filter(
        (video) =>
          video.visibilityScope === "department" &&
          video.departmentName === targetDepartment
      )
    }

    return videos
  }, [departmentOptions, filterMode, selectedDepartmentName, user?.departmentName, videos])

  async function syncVideos(currentSessionId: string, quiet = false) {
    if (!quiet) {
      setSyncing(true)
    }

    try {
      const response = await fetch(
        apiUrl(`/api/videos?sessionId=${encodeURIComponent(currentSessionId)}`),
        {
          cache: "no-store",
          credentials: "include",
        }
      )
      const payload = (await response.json()) as { videos?: VideoCard[] }

      if (response.ok && payload?.videos) {
        setVideos(payload.videos)
      }
    } catch (error) {
      if (!quiet && !isIgnorableNetworkError(error)) {
        toast.error("列表同步失败，请稍后重试")
      }
    } finally {
      if (!quiet) {
        setSyncing(false)
      }
    }
  }

  async function releaseClaim(videoId: string, currentSessionId: string) {
    try {
      await fetch(apiUrl(`/api/videos/${videoId}/release`), buildRequestInit(currentSessionId))
    } catch {
      // ignore network errors during release; heartbeat expiry is the fallback
    }
  }

  useEffect(() => {
    const nextSessionId = getBrowserSessionId()
    setSessionId(nextSessionId)
    void syncVideos(nextSessionId)
  }, [])

  useEffect(() => {
    if (user?.role === "admin") {
      if (!selectedDepartmentName && departmentOptions[0]) {
        setSelectedDepartmentName(departmentOptions[0])
      }
      return
    }

    // Member accounts should default to their own department, but they still need
    // to be able to manually switch to the public pool without being forced back.
    if (filterMode === "all") {
      setFilterMode("department")
    }
    if (user?.departmentName) {
      if (selectedDepartmentName !== user.departmentName) {
        setSelectedDepartmentName(user.departmentName)
      }
      return
    }

    if (!selectedDepartmentName && departmentOptions[0]) {
      setSelectedDepartmentName(departmentOptions[0])
    }
  }, [departmentOptions, filterMode, selectedDepartmentName, user?.departmentName, user?.role])

  useEffect(() => {
    if (!sessionId) {
      return
    }

    const interval = window.setInterval(() => {
      void syncVideos(sessionId, true)
    }, SYNC_INTERVAL_MS)

    return () => window.clearInterval(interval)
  }, [sessionId])

  useEffect(() => {
    if (!sessionId || !claimingVideoId) {
      return
    }

    const interval = window.setInterval(() => {
      fetch(apiUrl(`/api/videos/${claimingVideoId}/claim`), buildRequestInit(sessionId)).catch(
        () => undefined
      )
    }, CLAIM_RENEW_INTERVAL_MS)

    const handlePageHide = () => {
      fetch(apiUrl(`/api/videos/${claimingVideoId}/release`), {
        ...buildRequestInit(sessionId),
        keepalive: true,
      }).catch(() => undefined)
    }

    window.addEventListener("pagehide", handlePageHide)

    return () => {
      window.clearInterval(interval)
      window.removeEventListener("pagehide", handlePageHide)
    }
  }, [claimingVideoId, sessionId])

  async function openClaimDialog(video: VideoCard) {
    if (!sessionId) {
      toast.error("会话初始化中，请稍后重试")
      return
    }

    setClaimingId(video.id)

    try {
      const response = await fetch(
        apiUrl(`/api/videos/${video.id}/claim`),
        buildRequestInit(sessionId)
      )
      const payload = (await response.json()) as {
        message?: string
        video?: VideoCard
      }

      if (!response.ok || !payload?.video) {
        throw new Error(payload?.message ?? "该条目暂时无法领取")
      }

      setVideos((current) =>
        current.map((item) => (item.id === payload.video?.id ? payload.video : item))
      )
      setClaimingVideoId(video.id)
      setClaimCopy(getRandomClaimCopy())
      toast.success("条目已为你临时占用，其他部门成员当前无法领取")
      void syncVideos(sessionId, true)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "领取失败")
    } finally {
      setClaimingId(null)
    }
  }

  async function closeClaimDialog() {
    if (!sessionId || !claimingVideoId) {
      setClaimingVideoId(null)
      return
    }

    const closingId = claimingVideoId
    setClaimingVideoId(null)
    await releaseClaim(closingId, sessionId)
    await syncVideos(sessionId, true)
  }

  async function copyClaimText() {
    try {
      await navigator.clipboard.writeText(claimCopy)
      toast.success("文案已复制")
    } catch {
      toast.error("复制失败，请手动选择文本")
    }
  }

  async function confirmClaimAndDownload() {
    if (!sessionId || !claimingVideo) {
      return
    }

    setDownloadingId(claimingVideo.id)

    try {
      const response = await fetch(
        apiUrl(`/api/videos/${claimingVideo.id}/download`),
        buildRequestInit(sessionId)
      )
      const payload = (await response.json()) as {
        message?: string
        downloadUrl?: string
      }

      if (!response.ok || !payload?.downloadUrl) {
        throw new Error(payload?.message ?? "下载失败")
      }

      const downloadedId = claimingVideo.id

      setVideos((current) => current.filter((item) => item.id !== downloadedId))
      setClaimingVideoId(null)

      const anchor = document.createElement("a")
      anchor.href = payload.downloadUrl
      anchor.target = "_blank"
      anchor.rel = "noreferrer"
      document.body.append(anchor)
      anchor.click()
      anchor.remove()

      toast.success("下载已发起，该条目已从共享列表中移除")

      await syncVideos(sessionId, true)
    } catch (error) {
      toast.error(error instanceof Error ? error.message : "下载失败")
      await syncVideos(sessionId, true)
    } finally {
      setDownloadingId(null)
    }
  }

  function renderCover(video: VideoCard, compact = false) {
    if (video.coverUrl) {
      return (
        <img
          src={video.coverUrl}
          alt={video.title}
          className="h-full w-full object-cover"
        />
      )
    }

    return (
      <div className="flex h-full w-full items-center justify-center bg-[linear-gradient(135deg,rgba(15,23,42,0.08),rgba(47,87,255,0.14))] text-foreground">
        <div className="flex flex-col items-center gap-2 text-center">
          <VideoIcon className={cn(compact ? "size-5" : "size-7")} />
          <p
            className={cn(
              "font-medium",
              compact ? "max-w-28 truncate text-xs" : "max-w-44 text-sm"
            )}
          >
            {video.title}
          </p>
        </div>
      </div>
    )
  }

  function renderGridItem(video: VideoCard) {
    const disabled =
      video.claimState === "held-by-other" ||
      claimingId === video.id ||
      downloadingId === video.id

    return (
      <Card
        key={video.id}
        className="overflow-hidden border-border/60 bg-card/85 shadow-[0_24px_80px_-52px_rgba(15,23,42,0.28)]"
      >
        <div className="relative aspect-video overflow-hidden bg-muted/30">
          {renderCover(video)}
        </div>

        <div className="flex flex-1 flex-col justify-between">
          <CardHeader className="gap-3">
            <div className="flex items-center justify-between gap-3">
              <div className="flex items-center gap-2">
                <Badge variant={video.claimState === "held-by-other" ? "outline" : "secondary"}>
                  {video.claimState === "held-by-other"
                    ? "Locked"
                    : video.claimState === "held-by-self"
                      ? "Held by you"
                      : "Available"}
                </Badge>
                <Badge variant="outline">{video.scopeLabel}</Badge>
              </div>
              <p className="shrink-0 text-xs text-muted-foreground">
                {formatDate(video.createdAt)}
              </p>
            </div>
            <div className="min-w-0">
              <CardTitle className="truncate text-lg tracking-[-0.02em]">
                {video.title}
              </CardTitle>
              <CardDescription className="mt-2 truncate leading-6">
                {video.description || "未填写补充说明。"}
              </CardDescription>
            </div>
          </CardHeader>

          <CardContent className="flex flex-col gap-4">
            <div className="grid gap-2 text-sm text-muted-foreground sm:grid-cols-2">
              <div className="min-w-0">
                <p className="text-xs uppercase tracking-[0.2em]">文件名</p>
                <p className="mt-1 truncate text-foreground">
                  {video.originalFilename}
                </p>
              </div>
              <div className="min-w-0">
                <p className="text-xs uppercase tracking-[0.2em]">大小</p>
                <p className="mt-1 truncate text-foreground">
                  {formatBytes(video.sizeBytes)}
                </p>
              </div>
            </div>

            <div className="flex items-center gap-3">
              <Button disabled={disabled} onClick={() => openClaimDialog(video)}>
                {claimingId === video.id || downloadingId === video.id ? (
                  <LoaderCircle className="animate-spin" data-icon="inline-start" />
                ) : (
                  <Download data-icon="inline-start" />
                )}
                {video.claimState === "held-by-other" ? "领取中" : "领取并下载"}
              </Button>
            </div>
          </CardContent>
        </div>
      </Card>
    )
  }

  function renderListItem(video: VideoCard) {
    const disabled =
      video.claimState === "held-by-other" ||
      claimingId === video.id ||
      downloadingId === video.id

    return (
      <div
        key={video.id}
        className="flex h-[100px] items-stretch overflow-hidden rounded-[1.5rem] border border-border/60 bg-card/85 shadow-[0_20px_60px_-44px_rgba(15,23,42,0.28)]"
      >
        <div className="h-[100px] w-[164px] shrink-0 overflow-hidden bg-muted/30">
          {renderCover(video, true)}
        </div>

        <div className="flex min-w-0 flex-1 items-center justify-between gap-4 px-4">
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <Badge
                variant={video.claimState === "held-by-other" ? "outline" : "secondary"}
                className="shrink-0"
              >
                {video.claimState === "held-by-other"
                  ? "Locked"
                  : video.claimState === "held-by-self"
                    ? "Held"
                    : "Available"}
              </Badge>
              <Badge variant="outline" className="shrink-0">{video.scopeLabel}</Badge>
              <p className="truncate text-xs text-muted-foreground">
                {formatDate(video.createdAt)}
              </p>
            </div>
            <p className="mt-2 truncate text-sm font-semibold text-foreground">
              {video.title}
            </p>
            <p className="truncate text-xs text-muted-foreground">
              {video.description || "未填写补充说明。"}
            </p>
          </div>

          <div className="hidden min-w-0 shrink-0 text-right md:block">
            <p className="max-w-52 truncate text-sm text-foreground">
              {video.originalFilename}
            </p>
            <p className="truncate text-xs text-muted-foreground">
              {formatBytes(video.sizeBytes)}
            </p>
          </div>

          <div className="shrink-0">
            <Button size="sm" disabled={disabled} onClick={() => openClaimDialog(video)}>
              {claimingId === video.id || downloadingId === video.id ? (
                <LoaderCircle className="animate-spin" data-icon="inline-start" />
              ) : (
                <Download data-icon="inline-start" />
              )}
              {video.claimState === "held-by-other" ? "占用中" : "领取并下载"}
            </Button>
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-4 rounded-[1.8rem] border border-border/60 bg-card/80 px-5 py-5 shadow-[0_24px_80px_-48px_rgba(15,23,42,0.35)] backdrop-blur md:flex-row md:items-center md:justify-between">
        <div>
          <p className="text-sm text-muted-foreground">
            当前可下载视频{syncing ? " · 正在同步" : ""}
          </p>
          <h2 className="text-2xl font-semibold tracking-[-0.03em]">
            {filteredVideos.length} 个可见条目
          </h2>
        </div>

        <div className="flex flex-col items-start gap-3 md:items-end">
          <div className="flex flex-wrap items-center gap-2">
            {user?.role === "admin" ? (
              <Button
                type="button"
                variant={filterMode === "all" ? "default" : "outline"}
                onClick={() => setFilterMode("all")}
              >
                全部
              </Button>
            ) : null}
            <Button
              type="button"
              variant={filterMode === "department" ? "default" : "outline"}
              onClick={() => setFilterMode("department")}
            >
              {user?.role === "admin" ? "部门" : user?.departmentName || "本部门"}
            </Button>
            <Button
              type="button"
              variant={filterMode === "public" ? "default" : "outline"}
              onClick={() => setFilterMode("public")}
            >
              公共池
            </Button>
            {user?.role === "admin" && filterMode === "department" && departmentOptions.length > 0 ? (
              <select
                value={selectedDepartmentName}
                onChange={(event) => setSelectedDepartmentName(event.target.value)}
                className="h-10 rounded-lg border border-input bg-transparent px-3 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
              >
                {departmentOptions.map((departmentName) => (
                  <option key={departmentName} value={departmentName}>
                    {departmentName}
                  </option>
                ))}
              </select>
            ) : null}
          </div>

          <div className="flex items-center gap-2">
            <Button
              type="button"
              variant={viewMode === "grid" ? "default" : "outline"}
              onClick={() => setViewMode("grid")}
            >
              <LayoutGrid data-icon="inline-start" />
              Grid
            </Button>
            <Button
              type="button"
              variant={viewMode === "list" ? "default" : "outline"}
              onClick={() => setViewMode("list")}
            >
              <List data-icon="inline-start" />
              List
            </Button>
          </div>
        </div>
      </div>

      {filteredVideos.length === 0 ? (
        <Card className="border-dashed border-border/70 bg-muted/20">
          <CardHeader>
            <CardTitle>列表为空</CardTitle>
            <CardDescription>
              当前筛选下没有可见视频，可能已全部被下载并标记为删除。
            </CardDescription>
          </CardHeader>
        </Card>
      ) : viewMode === "grid" ? (
        <div className="grid gap-5 md:grid-cols-2 xl:grid-cols-3">
          {filteredVideos.map(renderGridItem)}
        </div>
      ) : (
        <div className="flex flex-col gap-4">{filteredVideos.map(renderListItem)}</div>
      )}

      {claimingVideo ? (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-foreground/25 px-4 backdrop-blur-sm">
          <div
            role="dialog"
            aria-modal="true"
            aria-labelledby="claim-dialog-title"
            className="w-full max-w-2xl rounded-[2rem] border border-border/70 bg-background p-6 shadow-[0_32px_120px_-48px_rgba(15,23,42,0.55)]"
          >
            <div className="flex items-start justify-between gap-4">
              <div className="space-y-2">
                <p className="text-xs font-semibold uppercase tracking-[0.24em] text-muted-foreground">
                  Claim Copy
                </p>
                <h3
                  id="claim-dialog-title"
                  className="text-2xl font-semibold tracking-[-0.03em]"
                >
                  领取前随机文案
                </h3>
                <p className="text-sm leading-6 text-muted-foreground">
                  当前条目已为你临时锁定，关闭弹窗或关闭网页后会自动释放给可访问该视频的人。
                </p>
              </div>
              <Button type="button" variant="ghost" size="icon" onClick={closeClaimDialog}>
                <X />
              </Button>
            </div>

            <div className="mt-4 overflow-hidden rounded-[1.4rem] border border-border/70 bg-muted/20">
              <div className="aspect-[16/7] w-full bg-muted/30">
                {renderCover(claimingVideo)}
              </div>
            </div>

            <div className="mt-4 flex items-center gap-2">
              <Badge variant="outline">{claimingVideo.scopeLabel}</Badge>
              <span className="text-sm text-muted-foreground">{claimingVideo.title}</span>
            </div>

            <div className="mt-6 rounded-[1.5rem] border border-border/70 bg-card p-5">
              <p className="text-sm leading-7 text-foreground">{claimCopy}</p>
            </div>

            <div className="mt-6 flex flex-wrap items-center gap-3">
              <Button type="button" variant="outline" onClick={copyClaimText}>
                <Copy data-icon="inline-start" />
                复制文案
              </Button>
              <Button
                type="button"
                variant="outline"
                onClick={() => setClaimCopy(getRandomClaimCopy(claimCopy))}
              >
                <RefreshCw data-icon="inline-start" />
                换一条
              </Button>
              <Button
                type="button"
                disabled={downloadingId === claimingVideo.id}
                onClick={confirmClaimAndDownload}
              >
                {downloadingId === claimingVideo.id ? (
                  <LoaderCircle className="animate-spin" data-icon="inline-start" />
                ) : (
                  <Download data-icon="inline-start" />
                )}
                领取并下载
              </Button>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  )
}
