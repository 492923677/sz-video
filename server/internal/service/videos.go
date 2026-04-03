package service

import (
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"

	"video/server/internal/model"
	"video/server/internal/storage"
	"video/server/internal/util"
)

// claimTTL keeps a video temporarily hidden from other users while the claimant
// is deciding whether to copy the text and complete the download flow.
const claimTTL = 2 * time.Minute
const uploadSessionTTL = 24 * time.Hour
const defaultChunkSize int64 = 8 << 20

const PublicTargetID = "public"

type VideoService struct {
	repo *storage.VideoRepository
	oss  *OSSService
}

type UploadInput struct {
	Title            string
	Description      *string
	VideoHeader      *multipart.FileHeader
	CoverHeader      *multipart.FileHeader
	VisibilityScope  string
	TargetDepartment *string
	User             *model.SessionUser
}

type UploadSessionInitInput struct {
	ClientUploadKey  string
	Title            string
	Description      *string
	OriginalFilename string
	VideoMimeType    string
	SizeBytes        int64
	VisibilityScope  string
	TargetDepartment *string
	User             *model.SessionUser
}

type CleanupResult struct {
	CleanedCount       int `json:"cleanedCount"`
	ScannedCount       int `json:"scannedCount"`
	AbortedUploadCount int `json:"abortedUploadCount"`
}

type SessionSnapshot struct {
	Authenticated       bool                     `json:"authenticated"`
	User                *model.SessionUser       `json:"user,omitempty"`
	RegisterDepartments []model.DepartmentOption `json:"registerDepartments,omitempty"`
}

func NewVideoService(repo *storage.VideoRepository, oss *OSSService) *VideoService {
	return &VideoService{repo: repo, oss: oss}
}

func (service *VideoService) SessionSnapshot(ctx context.Context, user *model.SessionUser) (*SessionSnapshot, error) {
	departments, err := service.repo.ListActiveDepartments(ctx)
	if err != nil {
		return nil, err
	}

	options := make([]model.DepartmentOption, 0, len(departments))
	for _, department := range departments {
		options = append(options, model.DepartmentOption{
			ID:   department.ID,
			Name: department.Name,
		})
	}

	snapshot := &SessionSnapshot{
		Authenticated:       user != nil,
		RegisterDepartments: options,
	}

	if user != nil {
		sessionUser := *user
		sessionUser.UploadTargets = service.buildUploadTargets(departments, user)
		snapshot.User = &sessionUser
	}

	return snapshot, nil
}

func (service *VideoService) RegisterAccount(ctx context.Context, username string, displayName string, password string, departmentID string) error {
	if strings.TrimSpace(username) == "" || strings.TrimSpace(displayName) == "" || strings.TrimSpace(password) == "" || strings.TrimSpace(departmentID) == "" {
		return fmt.Errorf("missing required fields")
	}

	exists, err := service.repo.DepartmentExists(ctx, departmentID)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("department not found")
	}

	existing, err := service.repo.GetUserByUsername(ctx, username)
	if err != nil {
		return err
	}
	if existing != nil {
		return fmt.Errorf("username already exists")
	}

	hashedPassword, err := util.HashPassword(password)
	if err != nil {
		return err
	}

	_, err = service.repo.CreateUser(
		ctx,
		username,
		displayName,
		hashedPassword,
		model.UserRoleMember,
		model.UserStatusPending,
		&departmentID,
	)
	return err
}

func (service *VideoService) CreateUser(ctx context.Context, username string, displayName string, password string, departmentID string) error {
	if strings.TrimSpace(username) == "" || strings.TrimSpace(displayName) == "" || strings.TrimSpace(password) == "" || strings.TrimSpace(departmentID) == "" {
		return fmt.Errorf("missing required fields")
	}

	exists, err := service.repo.DepartmentExists(ctx, departmentID)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("department not found")
	}

	existing, err := service.repo.GetUserByUsername(ctx, username)
	if err != nil {
		return err
	}
	if existing != nil {
		return fmt.Errorf("username already exists")
	}

	hashedPassword, err := util.HashPassword(password)
	if err != nil {
		return err
	}

	_, err = service.repo.CreateUser(
		ctx,
		username,
		displayName,
		hashedPassword,
		model.UserRoleMember,
		model.UserStatusActive,
		&departmentID,
	)
	return err
}

func (service *VideoService) CreateDepartment(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("department name is required")
	}

	_, err := service.repo.CreateDepartment(ctx, name)
	return err
}

func (service *VideoService) RenameDepartment(ctx context.Context, departmentID string, name string) error {
	if strings.TrimSpace(departmentID) == "" || strings.TrimSpace(name) == "" {
		return fmt.Errorf("department id and name are required")
	}

	renamed, err := service.repo.RenameDepartment(ctx, departmentID, name)
	if err != nil {
		return err
	}
	if !renamed {
		return fmt.Errorf("department not found")
	}

	return nil
}

func (service *VideoService) DeleteDepartment(ctx context.Context, departmentID string) error {
	userCount, videoCount, err := service.repo.CountDepartmentDependencies(ctx, departmentID)
	if err != nil {
		return err
	}

	if userCount > 0 || videoCount > 0 {
		return fmt.Errorf("department still contains users or videos")
	}

	deleted, err := service.repo.DeleteDepartment(ctx, departmentID)
	if err != nil {
		return err
	}
	if !deleted {
		return fmt.Errorf("department not found")
	}

	return nil
}

func (service *VideoService) ApproveUser(ctx context.Context, userID string) (bool, error) {
	return service.repo.ApproveUser(ctx, userID)
}

func (service *VideoService) DeleteUser(ctx context.Context, userID string) (bool, error) {
	return service.repo.DeleteUser(ctx, userID)
}

func (service *VideoService) Dashboard(ctx context.Context, user *model.SessionUser) (*model.DashboardSnapshot, error) {
	availableCount, err := service.repo.CountVisibleByStatus(ctx, user, model.VideoStatusActive)
	if err != nil {
		return nil, err
	}

	deletedCount, err := service.repo.CountVisibleByStatus(ctx, user, model.VideoStatusDeleted)
	if err != nil {
		return nil, err
	}

	recentVideos, err := service.repo.ListRecentVisibleVideos(ctx, user, 3)
	if err != nil {
		return nil, err
	}

	totalBytes := int64(0)
	items := make([]model.VideoCard, 0, len(recentVideos))
	for _, video := range recentVideos {
		totalBytes += video.SizeBytes
		items = append(items, service.serializeVideoCard(video, ""))
	}

	return &model.DashboardSnapshot{
		AvailableCount: availableCount,
		DeletedCount:   deletedCount,
		TotalBytes:     totalBytes,
		RecentVideos:   items,
	}, nil
}

func (service *VideoService) ActiveVideos(ctx context.Context, user *model.SessionUser, sessionID string) ([]model.VideoCard, error) {
	videos, err := service.repo.ListActiveVideosForUser(ctx, user)
	if err != nil {
		return nil, err
	}

	result := make([]model.VideoCard, 0, len(videos))
	for _, video := range videos {
		result = append(result, service.serializeVideoCard(video, sessionID))
	}

	return result, nil
}

func (service *VideoService) AdminOverview(ctx context.Context) (*model.AdminOverview, error) {
	departments, err := service.repo.ListActiveDepartments(ctx)
	if err != nil {
		return nil, err
	}

	users, err := service.repo.ListAdminUsers(ctx)
	if err != nil {
		return nil, err
	}

	videos, err := service.repo.ListAdminVideos(ctx)
	if err != nil {
		return nil, err
	}

	userCards := make([]model.AdminUserCard, 0, len(users))
	pendingCards := make([]model.AdminUserCard, 0)
	for _, user := range users {
		card := model.AdminUserCard{
			ID:             user.ID,
			Username:       user.Username,
			DisplayName:    user.DisplayName,
			Role:           user.Role,
			Status:         user.Status,
			DepartmentID:   user.DepartmentID,
			DepartmentName: user.DepartmentName,
			CreatedAt:      user.CreatedAt.UTC().Format(time.RFC3339),
		}

		if user.Status == model.UserStatusPending {
			pendingCards = append(pendingCards, card)
			continue
		}

		userCards = append(userCards, card)
	}

	departmentCards := make([]model.AdminDepartmentCard, 0, len(departments))
	for _, department := range departments {
		userCount, videoCount, err := service.repo.CountDepartmentDependencies(ctx, department.ID)
		if err != nil {
			return nil, err
		}

		departmentCards = append(departmentCards, model.AdminDepartmentCard{
			ID:         department.ID,
			Name:       department.Name,
			UserCount:  userCount,
			VideoCount: videoCount,
			CreatedAt:  department.CreatedAt.UTC().Format(time.RFC3339),
			IsSystemSeed: department.Name == "一部" ||
				department.Name == "二部" ||
				department.Name == "三部" ||
				department.Name == "四部",
		})
	}

	videoCards := make([]model.AdminVideoCard, 0, len(videos))
	for _, video := range videos {
		var deletedAt *string
		if video.DeletedAt != nil {
			value := video.DeletedAt.UTC().Format(time.RFC3339)
			deletedAt = &value
		}

		claimState := "available"
		if video.ClaimSessionID != nil && video.ClaimExpiresAt != nil && video.ClaimExpiresAt.After(time.Now().UTC()) {
			claimState = "held-by-other"
		}

		videoCards = append(videoCards, model.AdminVideoCard{
			ID:               video.ID,
			Title:            video.Title,
			Description:      video.Description,
			OriginalFilename: video.OriginalFilename,
			SizeBytes:        video.SizeBytes,
			CreatedAt:        video.CreatedAt.UTC().Format(time.RFC3339),
			DeletedAt:        deletedAt,
			Status:           video.Status,
			CoverURL:         service.oss.SignURLSafe(video.CoverObjectKey, ""),
			ClaimState:       claimState,
			DepartmentName:   video.DepartmentName,
			VisibilityScope:  video.VisibilityScope,
			UploadedByName:   video.UploadedByName,
		})
	}

	return &model.AdminOverview{
		Departments:  departmentCards,
		Users:        userCards,
		PendingUsers: pendingCards,
		Videos:       videoCards,
	}, nil
}

func (service *VideoService) InitUploadSession(ctx context.Context, input UploadSessionInitInput) (*model.UploadSessionInitResponse, error) {
	if input.User == nil {
		return nil, fmt.Errorf("unauthorized")
	}
	if strings.TrimSpace(input.ClientUploadKey) == "" || strings.TrimSpace(input.OriginalFilename) == "" {
		return nil, fmt.Errorf("missing file metadata")
	}
	if input.SizeBytes <= 0 {
		return nil, fmt.Errorf("invalid file size")
	}

	visibilityScope := input.VisibilityScope
	if visibilityScope != model.VideoScopePublic {
		visibilityScope = model.VideoScopeDepartment
	}

	targetDepartmentID, err := service.resolveUploadDepartment(ctx, input.User, visibilityScope, input.TargetDepartment)
	if err != nil {
		return nil, err
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = trimExtension(input.OriginalFilename)
	}

	expiresAt := time.Now().UTC().Add(uploadSessionTTL)
	existing, err := service.repo.GetActiveUploadSessionByClientKey(ctx, input.User.ID, input.ClientUploadKey)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		if err := service.repo.UpdateUploadSessionMetadata(
			ctx,
			existing.ID,
			title,
			input.Description,
			targetDepartmentID,
			visibilityScope,
			expiresAt,
		); err != nil {
			return nil, err
		}

		session, err := service.repo.GetUploadSessionByID(ctx, existing.ID)
		if err != nil {
			return nil, err
		}
		return service.serializeUploadSession(ctx, session, true)
	}

	videoMimeType := strings.TrimSpace(input.VideoMimeType)
	if videoMimeType == "" {
		videoMimeType = "application/octet-stream"
	}

	objectKey, uploadID, err := service.oss.StartMultipartUpload("videos", input.OriginalFilename, videoMimeType)
	if err != nil {
		return nil, err
	}

	session, err := service.repo.CreateUploadSession(ctx, model.UploadSession{
		ID:               util.NewID("upload"),
		UserID:           input.User.ID,
		ClientUploadKey:  input.ClientUploadKey,
		Title:            title,
		Description:      input.Description,
		OriginalFilename: input.OriginalFilename,
		VideoMimeType:    videoMimeType,
		SizeBytes:        input.SizeBytes,
		ChunkSize:        defaultChunkSize,
		ObjectKey:        objectKey,
		UploadID:         uploadID,
		DepartmentID:     targetDepartmentID,
		VisibilityScope:  visibilityScope,
		Status:           model.UploadSessionStatusActive,
		CreatedAt:        time.Now().UTC(),
		UpdatedAt:        time.Now().UTC(),
		ExpiresAt:        expiresAt,
	})
	if err != nil {
		_ = service.oss.AbortMultipartUpload(objectKey, uploadID)
		return nil, err
	}

	return service.serializeUploadSession(ctx, session, false)
}

func (service *VideoService) UploadPart(ctx context.Context, user *model.SessionUser, sessionID string, partNumber int, sizeBytes int64, reader io.Reader) (*model.UploadSessionInitResponse, error) {
	if user == nil {
		return nil, fmt.Errorf("unauthorized")
	}
	if partNumber <= 0 || sizeBytes <= 0 {
		return nil, fmt.Errorf("invalid upload part")
	}

	session, err := service.repo.GetUploadSessionByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil || session.UserID != user.ID || session.Status != model.UploadSessionStatusActive || !session.ExpiresAt.After(time.Now().UTC()) {
		return nil, nil
	}

	part, err := service.oss.UploadMultipartPart(session.ObjectKey, session.UploadID, partNumber, sizeBytes, reader)
	if err != nil {
		return nil, err
	}

	if err := service.repo.UpsertUploadSessionPart(ctx, sessionID, part.PartNumber, part.ETag, sizeBytes); err != nil {
		return nil, err
	}

	if err := service.repo.UpdateUploadSessionMetadata(
		ctx,
		session.ID,
		session.Title,
		session.Description,
		session.DepartmentID,
		session.VisibilityScope,
		time.Now().UTC().Add(uploadSessionTTL),
	); err != nil {
		return nil, err
	}

	refreshed, err := service.repo.GetUploadSessionByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	return service.serializeUploadSession(ctx, refreshed, true)
}

func (service *VideoService) CompleteUploadSession(ctx context.Context, user *model.SessionUser, sessionID string, coverHeader *multipart.FileHeader) (*model.StoredVideo, error) {
	if user == nil {
		return nil, fmt.Errorf("unauthorized")
	}

	session, err := service.repo.GetUploadSessionByID(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if session == nil || session.UserID != user.ID || session.Status != model.UploadSessionStatusActive || !session.ExpiresAt.After(time.Now().UTC()) {
		return nil, nil
	}

	storedParts, err := service.repo.ListUploadSessionParts(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	if len(storedParts) == 0 {
		return nil, fmt.Errorf("no upload parts found")
	}

	uploadedBytes := int64(0)
	parts := make([]oss.UploadPart, 0, len(storedParts))
	for _, part := range storedParts {
		uploadedBytes += part.SizeBytes
		parts = append(parts, oss.UploadPart{
			PartNumber: part.PartNumber,
			ETag:       part.ETag,
		})
	}
	sort.Sort(oss.UploadParts(parts))

	if uploadedBytes < session.SizeBytes {
		return nil, fmt.Errorf("upload is incomplete")
	}

	if err := service.oss.CompleteMultipartUpload(session.ObjectKey, session.UploadID, parts); err != nil {
		return nil, err
	}

	var (
		coverKey      *string
		coverMimeType *string
	)

	if coverHeader != nil {
		coverFile, err := coverHeader.Open()
		if err != nil {
			_ = service.oss.Delete(session.ObjectKey)
			return nil, err
		}
		defer coverFile.Close()

		value := coverHeader.Header.Get("Content-Type")
		if value == "" {
			value = mimeTypeFromName(coverHeader.Filename)
		}

		key, err := service.oss.Upload("covers", coverHeader.Filename, value, coverFile)
		if err != nil {
			_ = service.oss.Delete(session.ObjectKey)
			return nil, err
		}

		coverKey = &key
		coverMimeType = &value
	}

	record, err := service.repo.CreateVideo(ctx, model.UploadRecordInput{
		Title:            session.Title,
		Description:      session.Description,
		OriginalFilename: session.OriginalFilename,
		VideoMimeType:    session.VideoMimeType,
		CoverMimeType:    coverMimeType,
		SizeBytes:        session.SizeBytes,
		ObjectKey:        session.ObjectKey,
		CoverObjectKey:   coverKey,
		DepartmentID:     session.DepartmentID,
		VisibilityScope:  session.VisibilityScope,
		UploadedByUserID: &user.ID,
	})
	if err != nil {
		_ = service.oss.Delete(session.ObjectKey)
		if coverKey != nil {
			_ = service.oss.Delete(*coverKey)
		}
		return nil, err
	}

	if err := service.repo.MarkUploadSessionCompleted(ctx, sessionID); err != nil {
		return nil, err
	}
	_ = service.repo.DeleteUploadSession(ctx, sessionID)

	return record, nil
}

func (service *VideoService) AbortUploadSession(ctx context.Context, user *model.SessionUser, sessionID string) (bool, error) {
	if user == nil {
		return false, fmt.Errorf("unauthorized")
	}

	session, err := service.repo.GetUploadSessionByID(ctx, sessionID)
	if err != nil {
		return false, err
	}
	if session == nil || session.UserID != user.ID {
		return false, nil
	}

	if err := service.oss.AbortMultipartUpload(session.ObjectKey, session.UploadID); err != nil {
		return false, err
	}
	if err := service.repo.AbortUploadSession(ctx, sessionID); err != nil {
		return false, err
	}
	if err := service.repo.DeleteUploadSession(ctx, sessionID); err != nil {
		return false, err
	}

	return true, nil
}

func (service *VideoService) UploadVideo(ctx context.Context, input UploadInput) (*model.StoredVideo, error) {
	if input.User == nil {
		return nil, fmt.Errorf("unauthorized")
	}
	if input.VideoHeader == nil {
		return nil, fmt.Errorf("video file is required")
	}

	visibilityScope := input.VisibilityScope
	if visibilityScope != model.VideoScopePublic {
		visibilityScope = model.VideoScopeDepartment
	}

	targetDepartmentID, err := service.resolveUploadDepartment(ctx, input.User, visibilityScope, input.TargetDepartment)
	if err != nil {
		return nil, err
	}

	videoFile, err := input.VideoHeader.Open()
	if err != nil {
		return nil, err
	}
	defer videoFile.Close()

	videoMimeType := input.VideoHeader.Header.Get("Content-Type")
	if videoMimeType == "" {
		videoMimeType = "application/octet-stream"
	}

	videoKey, err := service.oss.Upload("videos", input.VideoHeader.Filename, videoMimeType, videoFile)
	if err != nil {
		return nil, err
	}

	var (
		coverKey      *string
		coverMimeType *string
	)

	if input.CoverHeader != nil {
		coverFile, err := input.CoverHeader.Open()
		if err != nil {
			_ = service.oss.Delete(videoKey)
			return nil, err
		}
		defer coverFile.Close()

		value := input.CoverHeader.Header.Get("Content-Type")
		if value == "" {
			value = mimeTypeFromName(input.CoverHeader.Filename)
		}

		key, err := service.oss.Upload("covers", input.CoverHeader.Filename, value, coverFile)
		if err != nil {
			_ = service.oss.Delete(videoKey)
			return nil, err
		}

		coverKey = &key
		coverMimeType = &value
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = trimExtension(input.VideoHeader.Filename)
	}

	// We only persist the database row after OSS upload succeeds so the list never
	// points to an object key that does not exist remotely.
	record, err := service.repo.CreateVideo(ctx, model.UploadRecordInput{
		Title:            title,
		Description:      input.Description,
		OriginalFilename: input.VideoHeader.Filename,
		VideoMimeType:    videoMimeType,
		CoverMimeType:    coverMimeType,
		SizeBytes:        input.VideoHeader.Size,
		ObjectKey:        videoKey,
		CoverObjectKey:   coverKey,
		DepartmentID:     targetDepartmentID,
		VisibilityScope:  visibilityScope,
		UploadedByUserID: &input.User.ID,
	})
	if err != nil {
		_ = service.oss.Delete(videoKey)
		if coverKey != nil {
			_ = service.oss.Delete(*coverKey)
		}
		return nil, err
	}

	return record, nil
}

func (service *VideoService) ClaimVideo(ctx context.Context, user *model.SessionUser, id string, sessionID string) (*model.VideoCard, error) {
	video, err := service.repo.ClaimVideo(ctx, id, sessionID, user, claimTTL)
	if err != nil || video == nil {
		return nil, err
	}

	card := service.serializeVideoCard(*video, sessionID)
	return &card, nil
}

func (service *VideoService) ReleaseVideoClaim(ctx context.Context, user *model.SessionUser, id string, sessionID string) (bool, error) {
	return service.repo.ReleaseClaim(ctx, id, sessionID, user)
}

func (service *VideoService) DownloadVideo(ctx context.Context, user *model.SessionUser, id string, sessionID string) (*model.DownloadResult, error) {
	video, err := service.repo.MarkDeletedForDownload(ctx, id, sessionID, user)
	if err != nil || video == nil {
		return nil, err
	}

	// Marking status=deleted happens before the signed URL is returned, so other
	// users stop seeing the entry as soon as the current user confirms download.
	downloadURL, err := service.oss.SignURL(video.ObjectKey, video.OriginalFilename)
	if err != nil || downloadURL == "" {
		return nil, err
	}

	return &model.DownloadResult{
		ID:          video.ID,
		Title:       video.Title,
		DownloadURL: downloadURL,
	}, nil
}

func (service *VideoService) CleanupDeletedVideos(ctx context.Context) (*CleanupResult, error) {
	videos, err := service.repo.ListDeletedVideos(ctx)
	if err != nil {
		return nil, err
	}

	result := &CleanupResult{ScannedCount: len(videos)}
	for _, video := range videos {
		// Cleanup is intentionally idempotent at the workflow level: the record is
		// listed from SQLite first, then the remote objects are deleted, then the row
		// is hard-deleted locally.
		if err := service.oss.Delete(video.ObjectKey); err != nil {
			return nil, err
		}
		if video.CoverObjectKey != nil {
			if err := service.oss.Delete(*video.CoverObjectKey); err != nil {
				return nil, err
			}
		}

		if _, err := service.repo.DeleteVideoByID(ctx, video.ID); err != nil {
			return nil, err
		}

		result.CleanedCount++
	}

	expiredSessions, err := service.repo.ListExpiredUploadSessions(ctx, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	for _, session := range expiredSessions {
		if err := service.oss.AbortMultipartUpload(session.ObjectKey, session.UploadID); err != nil {
			return nil, err
		}
		if err := service.repo.AbortUploadSession(ctx, session.ID); err != nil {
			return nil, err
		}
		if err := service.repo.DeleteUploadSession(ctx, session.ID); err != nil {
			return nil, err
		}
		result.AbortedUploadCount++
	}

	return result, nil
}

func (service *VideoService) HardDeleteVideo(ctx context.Context, id string) (bool, error) {
	video, err := service.repo.GetVideoByID(ctx, id)
	if err != nil {
		return false, err
	}
	if video == nil {
		return false, nil
	}

	if err := service.oss.Delete(video.ObjectKey); err != nil {
		return false, err
	}
	if video.CoverObjectKey != nil {
		if err := service.oss.Delete(*video.CoverObjectKey); err != nil {
			return false, err
		}
	}

	return service.repo.DeleteVideoByID(ctx, id)
}

func (service *VideoService) serializeVideoCard(video model.StoredVideo, sessionID string) model.VideoCard {
	now := time.Now().UTC()
	claimState := "available"
	if video.ClaimSessionID != nil && video.ClaimExpiresAt != nil && video.ClaimExpiresAt.After(now) {
		if sessionID != "" && *video.ClaimSessionID == sessionID {
			claimState = "held-by-self"
		} else {
			claimState = "held-by-other"
		}
	}

	scopeLabel := "公共池"
	if video.VisibilityScope == model.VideoScopeDepartment && video.DepartmentName != nil {
		scopeLabel = *video.DepartmentName
	}

	return model.VideoCard{
		ID:               video.ID,
		Title:            video.Title,
		Description:      video.Description,
		OriginalFilename: video.OriginalFilename,
		SizeBytes:        video.SizeBytes,
		CreatedAt:        video.CreatedAt.UTC().Format(time.RFC3339),
		CoverURL:         service.oss.SignURLSafe(video.CoverObjectKey, ""),
		ClaimState:       claimState,
		DepartmentName:   video.DepartmentName,
		VisibilityScope:  video.VisibilityScope,
		ScopeLabel:       scopeLabel,
	}
}

func (service *VideoService) buildUploadTargets(departments []model.Department, user *model.SessionUser) []model.UploadTarget {
	targets := []model.UploadTarget{
		{ID: PublicTargetID, Name: "公共池", Kind: model.VideoScopePublic},
	}

	if user == nil {
		return targets
	}

	if user.Role == model.UserRoleAdmin {
		for _, department := range departments {
			targets = append(targets, model.UploadTarget{
				ID:   department.ID,
				Name: department.Name,
				Kind: model.VideoScopeDepartment,
			})
		}
		return targets
	}

	if user.DepartmentID != nil && user.DepartmentName != nil {
		targets = append([]model.UploadTarget{
			{
				ID:   *user.DepartmentID,
				Name: *user.DepartmentName,
				Kind: model.VideoScopeDepartment,
			},
		}, targets...)
	}

	return targets
}

func (service *VideoService) resolveUploadDepartment(ctx context.Context, user *model.SessionUser, visibilityScope string, targetDepartment *string) (*string, error) {
	if visibilityScope == model.VideoScopePublic {
		return nil, nil
	}

	if user.Role == model.UserRoleAdmin {
		if targetDepartment == nil || strings.TrimSpace(*targetDepartment) == "" {
			return nil, fmt.Errorf("missing target department")
		}

		exists, err := service.repo.DepartmentExists(ctx, *targetDepartment)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, fmt.Errorf("department not found")
		}

		return targetDepartment, nil
	}

	if user.DepartmentID == nil {
		return nil, fmt.Errorf("current account is not bound to a department")
	}

	return user.DepartmentID, nil
}

func mimeTypeFromName(filename string) string {
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}

func trimExtension(filename string) string {
	extension := filepath.Ext(filename)
	return strings.TrimSpace(strings.TrimSuffix(filename, extension))
}

func (service *VideoService) serializeUploadSession(ctx context.Context, session *model.UploadSession, resumeDetected bool) (*model.UploadSessionInitResponse, error) {
	if session == nil {
		return nil, nil
	}

	parts, err := service.repo.ListUploadSessionParts(ctx, session.ID)
	if err != nil {
		return nil, err
	}

	uploadedBytes := int64(0)
	for _, part := range parts {
		uploadedBytes += part.SizeBytes
	}

	return &model.UploadSessionInitResponse{
		ID:              session.ID,
		ClientUploadKey: session.ClientUploadKey,
		ChunkSize:       session.ChunkSize,
		SizeBytes:       session.SizeBytes,
		UploadedBytes:   uploadedBytes,
		UploadedParts:   parts,
		ResumeDetected:  resumeDetected && len(parts) > 0,
	}, nil
}
