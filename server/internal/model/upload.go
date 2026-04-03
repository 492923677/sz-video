package model

import "time"

const (
	UploadSessionStatusActive    = "active"
	UploadSessionStatusCompleted = "completed"
	UploadSessionStatusAborted   = "aborted"
)

type UploadSession struct {
	ID               string
	UserID           string
	ClientUploadKey  string
	Title            string
	Description      *string
	OriginalFilename string
	VideoMimeType    string
	SizeBytes        int64
	ChunkSize        int64
	ObjectKey        string
	UploadID         string
	DepartmentID     *string
	VisibilityScope  string
	Status           string
	CreatedAt        time.Time
	UpdatedAt        time.Time
	ExpiresAt        time.Time
}

type UploadSessionPart struct {
	SessionID  string `json:"sessionId"`
	PartNumber int    `json:"partNumber"`
	ETag       string `json:"etag"`
	SizeBytes  int64  `json:"sizeBytes"`
	CreatedAt  string `json:"createdAt"`
}

type UploadSessionInitResponse struct {
	ID              string              `json:"id"`
	ClientUploadKey string              `json:"clientUploadKey"`
	ChunkSize       int64               `json:"chunkSize"`
	SizeBytes       int64               `json:"sizeBytes"`
	UploadedBytes   int64               `json:"uploadedBytes"`
	UploadedParts   []UploadSessionPart `json:"uploadedParts"`
	ResumeDetected  bool                `json:"resumeDetected"`
}
