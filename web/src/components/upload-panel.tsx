/* eslint-disable @next/next/no-img-element */

import { useEffect, useMemo, useRef, useState } from "react"
import { useNavigate } from "react-router-dom"
import {
  CloudUpload,
  ImageIcon,
  LoaderCircle,
  PlayCircle,
  Sparkles,
  Trash2,
} from "lucide-react"
import { toast } from "sonner"

import { useAuth } from "@/components/auth-provider"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Progress, ProgressLabel, ProgressValue } from "@/components/ui/progress"
import { Textarea } from "@/components/ui/textarea"
import { apiRequest, apiUrl, buildJSONRequest } from "@/lib/api"
import { formatBytes } from "@/lib/format"
import { cn } from "@/lib/utils"
import type { UploadSessionSnapshot } from "@/types/api"

const MAX_CHUNK_RETRIES = 3

type GeneratedCover = {
  file: File
  previewUrl: string
}

type UploadDraftStatus = "idle" | "preparing" | "uploading" | "success" | "error"

type UploadDraft = {
  id: string
  clientUploadKey: string
  file: File
  title: string
  cover: GeneratedCover | null
  progress: number
  uploadedBytes: number
  sessionId?: string
  status: UploadDraftStatus
  message?: string
}

function fileNameToTitle(filename: string) {
  return filename.replace(/\.[^.]+$/, "").replace(/[-_]+/g, " ").trim()
}

function createDraftId(file: File) {
  return `${file.name}-${file.size}-${file.lastModified}-${Math.random().toString(36).slice(2)}`
}

function createClientUploadKey(file: File, targetId: string, userId: string | undefined) {
  return [userId ?? "anonymous", targetId || "unknown", file.name, file.size, file.lastModified].join(":")
}

function sleep(ms: number) {
  return new Promise<void>((resolve) => {
    window.setTimeout(resolve, ms)
  })
}

async function waitForEvent(target: HTMLVideoElement, eventName: "loadeddata" | "seeked") {
  await new Promise<void>((resolve, reject) => {
    const onResolve = () => {
      cleanup()
      resolve()
    }

    const onReject = () => {
      cleanup()
      reject(new Error("视频预览生成失败"))
    }

    const cleanup = () => {
      target.removeEventListener(eventName, onResolve)
      target.removeEventListener("error", onReject)
    }

    target.addEventListener(eventName, onResolve, { once: true })
    target.addEventListener("error", onReject, { once: true })
  })
}

async function generateCoverFromVideo(file: File) {
  const objectUrl = URL.createObjectURL(file)
  const video = document.createElement("video")
  video.preload = "metadata"
  video.muted = true
  video.src = objectUrl

  try {
    await waitForEvent(video, "loadeddata")

    if (Number.isFinite(video.duration) && video.duration > 1) {
      video.currentTime = Math.min(1, video.duration / 3)
      await waitForEvent(video, "seeked")
    }

    const canvas = document.createElement("canvas")
    const width = Math.max(video.videoWidth, 640)
    const height = Math.max(video.videoHeight, 360)

    canvas.width = width
    canvas.height = height

    const context = canvas.getContext("2d")
    if (!context) {
      return null
    }

    context.drawImage(video, 0, 0, width, height)

    const blob = await new Promise<Blob | null>((resolve) =>
      canvas.toBlob(resolve, "image/jpeg", 0.86)
    )
    if (!blob) {
      return null
    }

    return {
      file: new File([blob], `${fileNameToTitle(file.name) || "cover"}.jpg`, {
        type: "image/jpeg",
      }),
      previewUrl: URL.createObjectURL(blob),
    } satisfies GeneratedCover
  } finally {
    video.pause()
    video.removeAttribute("src")
    video.load()
    URL.revokeObjectURL(objectUrl)
  }
}

function putChunkRequest(
  uploadUrl: string,
  chunk: Blob,
  onProgress: (loaded: number) => void
) {
  return new Promise<UploadSessionSnapshot>((resolve, reject) => {
    const request = new XMLHttpRequest()
    request.open("PUT", uploadUrl)
    request.responseType = "json"
    request.timeout = 120_000
    request.withCredentials = true

    request.upload.addEventListener("progress", (event) => {
      if (event.lengthComputable) {
        onProgress(event.loaded)
      }
    })

    request.addEventListener("load", () => {
      if (request.status >= 200 && request.status < 300) {
        resolve(request.response as UploadSessionSnapshot)
        return
      }

      const message =
        (request.response as { message?: string } | null)?.message ??
        "分片上传失败，请稍后重试"
      reject(new Error(message))
    })

    request.addEventListener("error", () => {
      reject(new Error("网络异常，分片上传中断"))
    })

    request.addEventListener("timeout", () => {
      reject(new Error("上传超时，正在准备重试"))
    })

    request.send(chunk)
  })
}

export function UploadPanel() {
  const navigate = useNavigate()
  const { user } = useAuth()
  const [description, setDescription] = useState("")
  const [drafts, setDrafts] = useState<UploadDraft[]>([])
  const [isDragging, setIsDragging] = useState(false)
  const [isUploading, setIsUploading] = useState(false)
  const [targetId, setTargetId] = useState("")
  const draftsRef = useRef<UploadDraft[]>([])

  useEffect(() => {
    draftsRef.current = drafts
  }, [drafts])

  useEffect(() => {
    return () => {
      draftsRef.current.forEach((draft) => {
        if (draft.cover?.previewUrl) {
          URL.revokeObjectURL(draft.cover.previewUrl)
        }
      })
    }
  }, [])

  useEffect(() => {
    if (!user?.uploadTargets?.length) {
      return
    }

    if (!targetId) {
      const preferred =
        user.uploadTargets.find((target) => target.kind === "department")?.id ??
        user.uploadTargets[0]?.id ??
        ""
      setTargetId(preferred)
    }
  }, [targetId, user])

  const subtitle = useMemo(() => {
    if (drafts.length === 0) {
      return "支持多选视频，系统会为每条视频自动生成封面，并按分片上传实现重试与续传。"
    }

    const totalSize = drafts.reduce((acc, draft) => acc + draft.file.size, 0)
    return `已选择 ${drafts.length} 个文件 · ${formatBytes(totalSize)}`
  }, [drafts])

  const previewDraft = drafts[0] ?? null

  function updateDraft(id: string, updater: (draft: UploadDraft) => UploadDraft) {
    setDrafts((current) => current.map((draft) => (draft.id === id ? updater(draft) : draft)))
  }

  async function appendVideos(fileList: File[]) {
    const validFiles = fileList.filter((file) => file.type.startsWith("video/"))

    if (validFiles.length !== fileList.length) {
      toast.error("已自动忽略非视频文件")
    }

    const nextDrafts = await Promise.all(
      validFiles.map(async (file) => {
        const cover = await generateCoverFromVideo(file)

        return {
          id: createDraftId(file),
          clientUploadKey: createClientUploadKey(file, targetId, user?.id),
          file,
          title: fileNameToTitle(file.name),
          cover,
          progress: 0,
          uploadedBytes: 0,
          status: "idle" as const,
        }
      })
    )

    setDrafts((current) => [...current, ...nextDrafts])
  }

  async function abortDraftSession(draft: UploadDraft) {
    if (!draft.sessionId) {
      return
    }

    try {
      await apiRequest(`/api/uploads/${draft.sessionId}/abort`, { method: "POST", quiet: true })
    } catch {
      // Best effort only. If this fails, the hourly cleanup task will abort stale parts.
    }
  }

  function removeDraft(id: string) {
    const draft = draftsRef.current.find((item) => item.id === id)
    if (draft) {
      void abortDraftSession(draft)
      if (draft.cover?.previewUrl) {
        URL.revokeObjectURL(draft.cover.previewUrl)
      }
    }

    setDrafts((current) => current.filter((item) => item.id !== id))
  }

  function resetForm() {
    draftsRef.current.forEach((draft) => {
      void abortDraftSession(draft)
      if (draft.cover?.previewUrl) {
        URL.revokeObjectURL(draft.cover.previewUrl)
      }
    })

    setDescription("")
    setDrafts([])
  }

  async function initDraftSession(draft: UploadDraft) {
    updateDraft(draft.id, (current) => ({
      ...current,
      status: "preparing",
      message: "正在创建上传会话…",
    }))

    const visibilityScope = targetId === "public" ? "public" : "department"
    const { response, payload } = await apiRequest<UploadSessionSnapshot>(
      "/api/uploads/init",
      buildJSONRequest({
        clientUploadKey: createClientUploadKey(draft.file, targetId, user?.id),
        title: draft.title || fileNameToTitle(draft.file.name),
        description: description.trim(),
        originalFilename: draft.file.name,
        videoMimeType: draft.file.type || "application/octet-stream",
        sizeBytes: draft.file.size,
        visibilityScope,
        targetDepartmentId: visibilityScope === "department" ? targetId : "",
      })
    )

    if (!response.ok || !payload) {
      throw new Error((payload as { message?: string } | null)?.message ?? "上传会话初始化失败")
    }

    updateDraft(draft.id, (current) => ({
      ...current,
      clientUploadKey: payload.clientUploadKey,
      sessionId: payload.id,
      uploadedBytes: payload.uploadedBytes,
      progress: Math.min(99, Math.round((payload.uploadedBytes / draft.file.size) * 100)),
      status: payload.uploadedBytes > 0 ? "uploading" : "preparing",
      message: payload.resumeDetected ? "检测到未完成上传，已从上次进度继续。" : "上传会话已就绪",
    }))

    return payload
  }

  async function uploadDraft(draft: UploadDraft) {
    const session = await initDraftSession(draft)
    const uploadedParts = new Set(session.uploadedParts.map((part) => part.partNumber))
    const totalParts = Math.ceil(draft.file.size / session.chunkSize)
    let uploadedBytes = session.uploadedBytes

    if (session.resumeDetected) {
      toast.success(`已恢复 ${draft.title} 的上传进度`)
    }

    for (let partNumber = 1; partNumber <= totalParts; partNumber += 1) {
      if (uploadedParts.has(partNumber)) {
        continue
      }

      const start = (partNumber - 1) * session.chunkSize
      const end = Math.min(draft.file.size, start + session.chunkSize)
      const chunk = draft.file.slice(start, end)

      let uploaded = false
      let lastError: Error | null = null

      for (let attempt = 1; attempt <= MAX_CHUNK_RETRIES; attempt += 1) {
        updateDraft(draft.id, (current) => ({
          ...current,
          status: "uploading",
          message:
            attempt === 1
              ? `正在上传第 ${partNumber}/${totalParts} 片…`
              : `第 ${partNumber}/${totalParts} 片重试中（${attempt}/${MAX_CHUNK_RETRIES}）…`,
        }))

        try {
          const nextSession = await putChunkRequest(
            apiUrl(`/api/uploads/${session.id}/parts/${partNumber}`),
            chunk,
            (loaded) => {
              const nextUploadedBytes = Math.min(draft.file.size, uploadedBytes + loaded)
              updateDraft(draft.id, (current) => ({
                ...current,
                status: "uploading",
                uploadedBytes: nextUploadedBytes,
                progress: Math.min(99, Math.round((nextUploadedBytes / draft.file.size) * 100)),
              }))
            }
          )

          uploadedBytes = nextSession.uploadedBytes
          nextSession.uploadedParts.forEach((item) => uploadedParts.add(item.partNumber))
          updateDraft(draft.id, (current) => ({
            ...current,
            sessionId: nextSession.id,
            uploadedBytes,
            progress: Math.min(99, Math.round((uploadedBytes / draft.file.size) * 100)),
            message: `已完成 ${uploadedParts.size}/${totalParts} 片`,
          }))

          uploaded = true
          break
        } catch (error) {
          lastError = error instanceof Error ? error : new Error("分片上传失败")
          if (attempt < MAX_CHUNK_RETRIES) {
            await sleep(1000 * attempt)
          }
        }
      }

      if (!uploaded) {
        throw lastError ?? new Error("分片上传失败")
      }
    }

    const formData = new FormData()
    if (draft.cover?.file) {
      formData.append("cover", draft.cover.file)
    }

    const response = await fetch(apiUrl(`/api/uploads/${session.id}/complete`), {
      method: "POST",
      credentials: "include",
      body: formData,
    })
    const payload = (await response.json().catch(() => null)) as { message?: string } | null

    if (!response.ok) {
      throw new Error(payload?.message ?? "上传合并失败")
    }

    updateDraft(draft.id, (current) => ({
      ...current,
      progress: 100,
      uploadedBytes: draft.file.size,
      status: "success",
      message: "上传成功",
    }))
  }

  async function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault()

    if (drafts.length === 0) {
      toast.error("请先选择至少一个视频文件")
      return
    }

    if (!targetId) {
      toast.error("请选择上传目标")
      return
    }

    setIsUploading(true)

    let successCount = 0

    try {
      for (const draft of draftsRef.current) {
        try {
          await uploadDraft(draft)
          successCount += 1
        } catch (error) {
          const message =
            error instanceof Error
              ? `${error.message}，再次点击“开始上传”会自动从已完成分片继续。`
              : "上传中断，再次点击“开始上传”会自动继续。"

          updateDraft(draft.id, (current) => ({
            ...current,
            status: "error",
            message,
          }))
        }
      }

      if (successCount === draftsRef.current.length) {
        toast.success(`已完成 ${successCount} 条上传`)
        navigate("/downloads")
      } else if (successCount > 0) {
        toast.success(`已完成 ${successCount} 条上传，剩余失败项可继续上传`)
      } else {
        toast.error("没有任何视频上传成功")
      }
    } finally {
      setIsUploading(false)
    }
  }

  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1.2fr)_minmax(340px,0.8fr)]">
      <Card className="border-border/60 bg-card/90 shadow-[0_24px_80px_-48px_rgba(15,23,42,0.45)] backdrop-blur">
        <CardHeader className="gap-4">
          <div className="flex items-center gap-3">
            <span className="inline-flex size-11 items-center justify-center rounded-2xl bg-foreground text-background">
              <CloudUpload className="size-5" />
            </span>
            <div>
              <CardTitle className="text-xl tracking-[-0.02em]">上传视频</CardTitle>
              <CardDescription>{subtitle}</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent>
          <form className="flex flex-col gap-5" onSubmit={handleSubmit}>
            <div
              onDragEnter={(event) => {
                event.preventDefault()
                setIsDragging(true)
              }}
              onDragOver={(event) => {
                event.preventDefault()
                setIsDragging(true)
              }}
              onDragLeave={(event) => {
                event.preventDefault()
                setIsDragging(false)
              }}
              onDrop={async (event) => {
                event.preventDefault()
                setIsDragging(false)
                await appendVideos(Array.from(event.dataTransfer.files))
              }}
              className={cn(
                "group rounded-[2rem] border border-dashed px-8 py-14 transition",
                isDragging
                  ? "border-foreground bg-accent/60"
                  : "border-border/80 bg-muted/30 hover:border-foreground/30 hover:bg-accent/40"
              )}
            >
              <label className="flex cursor-pointer flex-col items-center gap-4 text-center">
                <span className="inline-flex size-16 items-center justify-center rounded-full bg-background shadow-sm ring-1 ring-border/70">
                  <PlayCircle className="size-7 text-foreground" />
                </span>
                <div className="space-y-2">
                  <p className="text-lg font-medium tracking-[-0.02em]">
                    拖拽多个视频到这里，或点击选择文件
                  </p>
                  <p className="mx-auto max-w-xl text-sm leading-6 text-muted-foreground">
                    网络中断会自动重试；重新点击开始上传时，会从已完成分片继续。
                  </p>
                </div>
                <input
                  type="file"
                  accept="video/*"
                  multiple
                  className="hidden"
                  onChange={async (event) => {
                    const input = event.currentTarget
                    const files = input.files ? Array.from(input.files) : []
                    input.value = ""
                    if (files.length > 0) {
                      await appendVideos(files)
                    }
                  }}
                />
                <span className="rounded-full border border-border/80 px-4 py-2 text-sm font-medium text-muted-foreground transition group-hover:border-foreground/20 group-hover:text-foreground">
                  选择本地视频
                </span>
              </label>
            </div>

            <div className="grid gap-4 md:grid-cols-[minmax(0,1fr)_220px]">
              <Textarea
                value={description}
                onChange={(event) => setDescription(event.target.value)}
                placeholder="批量备注，可选。比如活动主题、使用场景、交付说明。"
                className="min-h-28"
              />
              <div className="rounded-[1.4rem] border border-border/60 bg-muted/20 p-4">
                <p className="mb-3 text-sm font-medium">上传目标</p>
                <select
                  value={targetId}
                  onChange={(event) => {
                    const nextTargetId = event.target.value
                    draftsRef.current.forEach((draft) => {
                      void abortDraftSession(draft)
                    })
                    setTargetId(nextTargetId)
                    setDrafts((current) =>
                      current.map((draft) => ({
                        ...draft,
                        clientUploadKey: createClientUploadKey(draft.file, nextTargetId, user?.id),
                        sessionId: undefined,
                        uploadedBytes: 0,
                        progress: 0,
                        status: draft.status === "success" ? "success" : "idle",
                        message:
                          draft.status === "success"
                            ? draft.message
                            : "上传目标已切换，将重新创建上传会话。",
                      }))
                    )
                  }}
                  className="h-10 w-full rounded-lg border border-input bg-transparent px-3 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
                >
                  <option value="">选择上传目标</option>
                  {user?.uploadTargets.map((target) => (
                    <option key={target.id} value={target.id}>
                      {target.kind === "public" ? "公共池" : target.name}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            <div className="space-y-3">
              {drafts.map((draft) => (
                <div key={draft.id} className="rounded-[1.4rem] border border-border/60 bg-background/80 p-4">
                  <div className="flex items-center justify-between gap-3">
                    <div className="min-w-0">
                      <Input
                        value={draft.title}
                        disabled={isUploading}
                        onChange={(event) => {
                          const value = event.target.value
                          updateDraft(draft.id, (current) => ({ ...current, title: value }))
                        }}
                        className="h-9 border-none bg-transparent px-0 text-base font-medium shadow-none"
                      />
                      <p className="truncate text-sm text-muted-foreground">
                        {draft.file.name} · {formatBytes(draft.file.size)}
                      </p>
                    </div>
                    {!isUploading && draft.status !== "success" ? (
                      <Button type="button" size="sm" variant="ghost" onClick={() => removeDraft(draft.id)}>
                        <Trash2 />
                      </Button>
                    ) : null}
                  </div>

                  <div className="mt-3">
                    <Progress value={draft.progress}>
                      <ProgressLabel>{draft.status === "success" ? "上传完成" : "上传进度"}</ProgressLabel>
                      <ProgressValue>
                        {(formattedValue) =>
                          formattedValue ??
                          `${draft.progress}% · ${formatBytes(draft.uploadedBytes)} / ${formatBytes(draft.file.size)}`
                        }
                      </ProgressValue>
                    </Progress>
                  </div>

                  {draft.message ? (
                    <p
                      className={cn(
                        "mt-2 text-xs",
                        draft.status === "error" ? "text-destructive" : "text-muted-foreground"
                      )}
                    >
                      {draft.message}
                    </p>
                  ) : null}
                </div>
              ))}
            </div>

            <div className="flex flex-wrap items-center gap-3">
              <Button type="submit" disabled={drafts.length === 0 || isUploading || !targetId}>
                {isUploading ? (
                  <LoaderCircle className="animate-spin" data-icon="inline-start" />
                ) : (
                  <CloudUpload data-icon="inline-start" />
                )}
                {drafts.some((draft) => draft.status === "error") ? "继续上传" : "开始上传"}
              </Button>
              <Button type="button" variant="outline" disabled={isUploading} onClick={resetForm}>
                重置
              </Button>
            </div>
          </form>
        </CardContent>
      </Card>

      <Card className="border-border/60 bg-background/80 shadow-[0_24px_80px_-52px_rgba(15,23,42,0.35)]">
        <CardHeader className="gap-4">
          <div className="flex items-center gap-3">
            <span className="inline-flex size-11 items-center justify-center rounded-2xl bg-accent text-foreground">
              <ImageIcon className="size-5" />
            </span>
            <div>
              <CardTitle className="text-xl tracking-[-0.02em]">封面预览</CardTitle>
              <CardDescription>默认展示当前第一条待上传视频的自动封面。</CardDescription>
            </div>
          </div>
        </CardHeader>
        <CardContent className="space-y-5">
          {previewDraft?.cover?.previewUrl ? (
            <div className="overflow-hidden rounded-[1.6rem] border border-border/60 bg-muted/20">
              <img
                src={previewDraft.cover.previewUrl}
                alt="视频封面预览"
                className="aspect-video h-auto w-full object-cover"
              />
            </div>
          ) : (
            <div className="flex aspect-video items-center justify-center rounded-[1.6rem] border border-dashed border-border/70 bg-muted/20 text-sm text-muted-foreground">
              选择视频后自动生成封面
            </div>
          )}

          <div className="space-y-3 rounded-[1.6rem] border border-border/60 bg-card px-5 py-4">
            <div className="flex items-start gap-3">
              <Sparkles className="mt-0.5 size-4 text-muted-foreground" />
              <div>
                <p className="font-medium">公共池面向全员</p>
              </div>
            </div>
            <div className="flex items-start gap-3">
              <Sparkles className="mt-0.5 size-4 text-muted-foreground" />
              <div>
                <p className="font-medium">部门池严格按权限隔离</p>
              </div>
            </div>
            <div className="flex items-start gap-3">
              <Sparkles className="mt-0.5 size-4 text-muted-foreground" />
              <div>
                <p className="font-medium">支持自动重试，重新选择同一文件后可续传</p>
              </div>
            </div>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}
