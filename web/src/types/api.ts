export type UploadTarget = {
  id: string
  name: string
  kind: "department" | "public"
}

export type SessionUser = {
  id: string
  username: string
  displayName: string
  role: "admin" | "member"
  departmentId: string | null
  departmentName: string | null
  uploadTargets: UploadTarget[]
}

export type DepartmentOption = {
  id: string
  name: string
}

export type SessionSnapshot = {
  authenticated: boolean
  user?: SessionUser
  registerDepartments: DepartmentOption[]
  message?: string
}

export type VideoCard = {
  id: string
  title: string
  description: string | null
  originalFilename: string
  sizeBytes: number
  createdAt: string
  coverUrl: string | null
  claimState: "available" | "held-by-self" | "held-by-other"
  departmentName: string | null
  visibilityScope: "department" | "public"
  scopeLabel: string
}

export type AdminVideoCard = {
  id: string
  title: string
  description: string | null
  originalFilename: string
  sizeBytes: number
  createdAt: string
  deletedAt: string | null
  status: string
  coverUrl: string | null
  claimState: "available" | "held-by-other"
  departmentName: string | null
  visibilityScope: "department" | "public"
  uploadedByName: string | null
}

export type DashboardSnapshot = {
  availableCount: number
  deletedCount: number
  totalBytes: number
  recentVideos: VideoCard[]
}

export type AdminDepartmentCard = {
  id: string
  name: string
  userCount: number
  videoCount: number
  createdAt: string
  isSystemSeed: boolean
}

export type AdminUserCard = {
  id: string
  username: string
  displayName: string
  role: "admin" | "member"
  status: "pending" | "active" | "disabled"
  departmentId: string | null
  departmentName: string | null
  createdAt: string
}

export type AdminOverview = {
  departments: AdminDepartmentCard[]
  users: AdminUserCard[]
  pendingUsers: AdminUserCard[]
  videos: AdminVideoCard[]
}

export type UploadSessionPart = {
  sessionId: string
  partNumber: number
  etag: string
  sizeBytes: number
  createdAt: string
}

export type UploadSessionSnapshot = {
  id: string
  clientUploadKey: string
  chunkSize: number
  sizeBytes: number
  uploadedBytes: number
  uploadedParts: UploadSessionPart[]
  resumeDetected: boolean
}
