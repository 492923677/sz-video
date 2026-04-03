package model

import "time"

const (
	VideoStatusActive  = "active"
	VideoStatusDeleted = "deleted"
)

const (
	VideoScopeDepartment = "department"
	VideoScopePublic     = "public"
)

type StoredVideo struct {
	ID               string
	Title            string
	Description      *string
	OriginalFilename string
	VideoMimeType    string
	CoverMimeType    *string
	SizeBytes        int64
	ObjectKey        string
	CoverObjectKey   *string
	DepartmentID     *string
	DepartmentName   *string
	VisibilityScope  string
	UploadedByUserID *string
	UploadedByName   *string
	Status           string
	ClaimSessionID   *string
	ClaimExpiresAt   *time.Time
	DeletedAt        *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type VideoCard struct {
	ID               string  `json:"id"`
	Title            string  `json:"title"`
	Description      *string `json:"description"`
	OriginalFilename string  `json:"originalFilename"`
	SizeBytes        int64   `json:"sizeBytes"`
	CreatedAt        string  `json:"createdAt"`
	CoverURL         *string `json:"coverUrl"`
	ClaimState       string  `json:"claimState"`
	DepartmentName   *string `json:"departmentName"`
	VisibilityScope  string  `json:"visibilityScope"`
	ScopeLabel       string  `json:"scopeLabel"`
}

type AdminVideoCard struct {
	ID               string  `json:"id"`
	Title            string  `json:"title"`
	Description      *string `json:"description"`
	OriginalFilename string  `json:"originalFilename"`
	SizeBytes        int64   `json:"sizeBytes"`
	CreatedAt        string  `json:"createdAt"`
	DeletedAt        *string `json:"deletedAt"`
	Status           string  `json:"status"`
	CoverURL         *string `json:"coverUrl"`
	ClaimState       string  `json:"claimState"`
	DepartmentName   *string `json:"departmentName"`
	VisibilityScope  string  `json:"visibilityScope"`
	UploadedByName   *string `json:"uploadedByName"`
}

type DashboardSnapshot struct {
	AvailableCount int         `json:"availableCount"`
	DeletedCount   int         `json:"deletedCount"`
	TotalBytes     int64       `json:"totalBytes"`
	RecentVideos   []VideoCard `json:"recentVideos"`
}

type UploadRecordInput struct {
	Title            string
	Description      *string
	OriginalFilename string
	VideoMimeType    string
	CoverMimeType    *string
	SizeBytes        int64
	ObjectKey        string
	CoverObjectKey   *string
	DepartmentID     *string
	VisibilityScope  string
	UploadedByUserID *string
}

type DownloadResult struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	DownloadURL string `json:"downloadUrl"`
}
