package model

import "time"

const (
	UserRoleAdmin  = "admin"
	UserRoleMember = "member"
)

const (
	UserStatusPending  = "pending"
	UserStatusActive   = "active"
	UserStatusDisabled = "disabled"
)

type Department struct {
	ID         string
	Name       string
	Slug       string
	CreatedAt  time.Time
	ArchivedAt *time.Time
}

type User struct {
	ID             string
	Username       string
	DisplayName    string
	PasswordHash   string
	Role           string
	Status         string
	DepartmentID   *string
	DepartmentName *string
	ApprovedAt     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type AuthSession struct {
	ID         string
	UserID     string
	TokenHash  string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	LastSeenAt time.Time
}

type SessionUser struct {
	ID             string            `json:"id"`
	Username       string            `json:"username"`
	DisplayName    string            `json:"displayName"`
	Role           string            `json:"role"`
	DepartmentID   *string           `json:"departmentId"`
	DepartmentName *string           `json:"departmentName"`
	UploadTargets  []UploadTarget    `json:"uploadTargets,omitempty"`
}

type UploadTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type DepartmentOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type AdminDepartmentCard struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	UserCount     int    `json:"userCount"`
	VideoCount    int    `json:"videoCount"`
	CreatedAt     string `json:"createdAt"`
	IsSystemSeed  bool   `json:"isSystemSeed"`
}

type AdminUserCard struct {
	ID             string  `json:"id"`
	Username       string  `json:"username"`
	DisplayName    string  `json:"displayName"`
	Role           string  `json:"role"`
	Status         string  `json:"status"`
	DepartmentID   *string `json:"departmentId"`
	DepartmentName *string `json:"departmentName"`
	CreatedAt      string  `json:"createdAt"`
}

type AdminOverview struct {
	Departments  []AdminDepartmentCard `json:"departments"`
	Users        []AdminUserCard       `json:"users"`
	PendingUsers []AdminUserCard       `json:"pendingUsers"`
	Videos       []AdminVideoCard      `json:"videos"`
}
