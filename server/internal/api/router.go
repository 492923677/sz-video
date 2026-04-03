package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chicors "github.com/go-chi/cors"

	"video/server/internal/auth"
	"video/server/internal/config"
	"video/server/internal/model"
	"video/server/internal/service"
	"video/server/internal/transport"
)

type Router struct {
	config       config.Config
	authService  *auth.SessionService
	videoService *service.VideoService
}

func NewRouter(cfg config.Config, authService *auth.SessionService, videoService *service.VideoService) http.Handler {
	router := &Router{
		config:       cfg,
		authService:  authService,
		videoService: videoService,
	}

	mux := chi.NewRouter()
	mux.Use(router.loggingMiddleware)
	mux.Use(chicors.Handler(chicors.Options{
		AllowedOrigins:   cfg.AllowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Cron-Secret"},
		ExposedHeaders:   []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	mux.Get("/api/health", func(writer http.ResponseWriter, request *http.Request) {
		transport.WriteJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.Get("/api/auth/session", router.handleAuthSession)
	mux.Post("/api/auth/login", router.handleAuthLogin)
	mux.Post("/api/auth/logout", router.handleAuthLogout)
	mux.Post("/api/auth/register", router.handleAuthRegister)

	mux.Get("/api/dashboard", router.handleDashboard)
	mux.Get("/api/videos", router.handleListVideos)
	mux.Post("/api/videos/upload", router.handleUploadVideo)
	mux.Post("/api/uploads/init", router.handleInitUploadSession)
	mux.Put("/api/uploads/{id}/parts/{partNumber}", router.handleUploadPart)
	mux.Post("/api/uploads/{id}/complete", router.handleCompleteUploadSession)
	mux.Post("/api/uploads/{id}/abort", router.handleAbortUploadSession)
	mux.Post("/api/videos/{id}/claim", router.handleClaimVideo)
	mux.Post("/api/videos/{id}/release", router.handleReleaseVideo)
	mux.Post("/api/videos/{id}/download", router.handleDownloadVideo)

	mux.Get("/api/admin/overview", router.handleAdminOverview)
	mux.Post("/api/admin/departments", router.handleAdminCreateDepartment)
	mux.Post("/api/admin/departments/{id}/rename", router.handleAdminRenameDepartment)
	mux.Post("/api/admin/departments/{id}/delete", router.handleAdminDeleteDepartment)
	mux.Post("/api/admin/users", router.handleAdminCreateUser)
	mux.Post("/api/admin/users/{id}/approve", router.handleAdminApproveUser)
	mux.Post("/api/admin/users/{id}/delete", router.handleAdminDeleteUser)
	mux.Post("/api/admin/cleanup", router.handleAdminCleanup)
	mux.Post("/api/admin/videos/{id}/delete", router.handleAdminDeleteVideo)

	mux.Get("/api/cron/cleanup", router.handleCronCleanup)
	mux.Post("/api/cron/cleanup", router.handleCronCleanup)

	return mux
}

func (router *Router) handleAuthSession(writer http.ResponseWriter, request *http.Request) {
	user, err := router.authService.CurrentUser(request)
	if err != nil {
		log.Printf("[auth/session] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "会话状态加载失败。")
		return
	}

	snapshot, err := router.videoService.SessionSnapshot(request.Context(), user)
	if err != nil {
		log.Printf("[auth/session] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "会话状态加载失败。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, snapshot)
}

func (router *Router) handleAuthLogin(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		transport.WriteError(writer, http.StatusBadRequest, "登录表单无效。")
		return
	}

	user, token, err := router.authService.Authenticate(request.Context(), body.Username, body.Password)
	if err != nil {
		log.Printf("[auth/login] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "登录失败，请稍后重试。")
		return
	}
	if user == nil || token == "" {
		transport.WriteError(writer, http.StatusUnauthorized, "账号不存在、密码错误，或尚未通过管理员审核。")
		return
	}

	http.SetCookie(writer, router.authService.BuildCookie(token))
	transport.WriteJSON(writer, http.StatusOK, map[string]any{
		"success": true,
		"user":    user,
	})
}

func (router *Router) handleAuthLogout(writer http.ResponseWriter, request *http.Request) {
	if err := router.authService.Logout(request); err != nil {
		log.Printf("[auth/logout] %v", err)
	}

	http.SetCookie(writer, router.authService.ClearCookie())
	transport.WriteJSON(writer, http.StatusOK, map[string]bool{"success": true})
}

func (router *Router) handleAuthRegister(writer http.ResponseWriter, request *http.Request) {
	var body struct {
		Username     string `json:"username"`
		DisplayName  string `json:"displayName"`
		Password     string `json:"password"`
		DepartmentID string `json:"departmentId"`
	}

	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		transport.WriteError(writer, http.StatusBadRequest, "注册表单无效。")
		return
	}

	if err := router.videoService.RegisterAccount(request.Context(), body.Username, body.DisplayName, body.Password, body.DepartmentID); err != nil {
		log.Printf("[auth/register] %v", err)
		transport.WriteError(writer, http.StatusBadRequest, "注册提交失败，可能是用户名已存在或信息不完整。")
		return
	}

	transport.WriteJSON(writer, http.StatusCreated, map[string]string{
		"message": "注册申请已提交，等待管理员审核通过后即可登录。",
	})
}

func (router *Router) handleDashboard(writer http.ResponseWriter, request *http.Request) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return
	}

	snapshot, err := router.videoService.Dashboard(request.Context(), user)
	if err != nil {
		log.Printf("[dashboard] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "概览数据加载失败。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, snapshot)
}

func (router *Router) handleListVideos(writer http.ResponseWriter, request *http.Request) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return
	}

	sessionID := strings.TrimSpace(request.URL.Query().Get("sessionId"))
	videos, err := router.videoService.ActiveVideos(request.Context(), user, sessionID)
	if err != nil {
		log.Printf("[videos/list] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "视频列表加载失败。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, map[string]any{"videos": videos})
}

func (router *Router) handleUploadVideo(writer http.ResponseWriter, request *http.Request) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return
	}

	if err := request.ParseMultipartForm(512 << 20); err != nil {
		transport.WriteError(writer, http.StatusBadRequest, "上传表单解析失败。")
		return
	}

	videoHeader, err := fileHeaderFromForm(request, "video")
	if err != nil {
		transport.WriteError(writer, http.StatusBadRequest, "请上传有效的视频文件。")
		return
	}

	coverHeader, _ := fileHeaderFromForm(request, "cover")
	title := strings.TrimSpace(request.FormValue("title"))
	description := normalizeOptionalString(request.FormValue("description"))
	visibilityScope := strings.TrimSpace(request.FormValue("visibilityScope"))
	targetDepartment := normalizeOptionalString(request.FormValue("targetDepartmentId"))

	record, err := router.videoService.UploadVideo(request.Context(), service.UploadInput{
		Title:            title,
		Description:      description,
		VideoHeader:      videoHeader,
		CoverHeader:      coverHeader,
		VisibilityScope:  visibilityScope,
		TargetDepartment: targetDepartment,
		User:             user,
	})
	if err != nil {
		log.Printf("[videos/upload] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "上传失败，请确认 OSS 环境变量和 Bucket 权限配置。")
		return
	}

	transport.WriteJSON(writer, http.StatusCreated, map[string]any{
		"id":    record.ID,
		"title": record.Title,
	})
}

func (router *Router) handleInitUploadSession(writer http.ResponseWriter, request *http.Request) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return
	}

	var body struct {
		ClientUploadKey  string `json:"clientUploadKey"`
		Title            string `json:"title"`
		Description      string `json:"description"`
		OriginalFilename string `json:"originalFilename"`
		VideoMimeType    string `json:"videoMimeType"`
		SizeBytes        int64  `json:"sizeBytes"`
		VisibilityScope  string `json:"visibilityScope"`
		TargetDepartment string `json:"targetDepartmentId"`
	}
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		transport.WriteError(writer, http.StatusBadRequest, "上传初始化参数无效。")
		return
	}

	session, err := router.videoService.InitUploadSession(request.Context(), service.UploadSessionInitInput{
		ClientUploadKey:  body.ClientUploadKey,
		Title:            body.Title,
		Description:      normalizeOptionalString(body.Description),
		OriginalFilename: body.OriginalFilename,
		VideoMimeType:    body.VideoMimeType,
		SizeBytes:        body.SizeBytes,
		VisibilityScope:  body.VisibilityScope,
		TargetDepartment: normalizeOptionalString(body.TargetDepartment),
		User:             user,
	})
	if err != nil {
		log.Printf("[uploads/init] %v", err)
		transport.WriteError(writer, http.StatusBadRequest, "上传会话初始化失败。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, session)
}

func (router *Router) handleUploadPart(writer http.ResponseWriter, request *http.Request) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return
	}

	partNumber, err := strconv.Atoi(chi.URLParam(request, "partNumber"))
	if err != nil || partNumber <= 0 {
		transport.WriteError(writer, http.StatusBadRequest, "分片编号无效。")
		return
	}
	sizeBytes := request.ContentLength
	bodyReader := request.Body
	if sizeBytes <= 0 {
		buffer, err := io.ReadAll(request.Body)
		if err != nil || len(buffer) == 0 {
			transport.WriteError(writer, http.StatusBadRequest, "分片内容为空。")
			return
		}
		sizeBytes = int64(len(buffer))
		bodyReader = io.NopCloser(bytes.NewReader(buffer))
	}

	session, err := router.videoService.UploadPart(
		request.Context(),
		user,
		chi.URLParam(request, "id"),
		partNumber,
		sizeBytes,
		bodyReader,
	)
	if err != nil {
		log.Printf("[uploads/part] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "分片上传失败，请稍后重试。")
		return
	}
	if session == nil {
		transport.WriteError(writer, http.StatusNotFound, "上传会话不存在，或已失效。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, session)
}

func (router *Router) handleCompleteUploadSession(writer http.ResponseWriter, request *http.Request) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return
	}

	if err := request.ParseMultipartForm(32 << 20); err != nil {
		transport.WriteError(writer, http.StatusBadRequest, "上传完成表单解析失败。")
		return
	}

	coverHeader, _ := fileHeaderFromForm(request, "cover")
	record, err := router.videoService.CompleteUploadSession(request.Context(), user, chi.URLParam(request, "id"), coverHeader)
	if err != nil {
		log.Printf("[uploads/complete] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "上传合并失败，请稍后重试。")
		return
	}
	if record == nil {
		transport.WriteError(writer, http.StatusNotFound, "上传会话不存在，或已失效。")
		return
	}

	transport.WriteJSON(writer, http.StatusCreated, map[string]any{
		"id":    record.ID,
		"title": record.Title,
	})
}

func (router *Router) handleAbortUploadSession(writer http.ResponseWriter, request *http.Request) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return
	}

	aborted, err := router.videoService.AbortUploadSession(request.Context(), user, chi.URLParam(request, "id"))
	if err != nil {
		log.Printf("[uploads/abort] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "上传会话取消失败。")
		return
	}
	if !aborted {
		transport.WriteError(writer, http.StatusNotFound, "上传会话不存在，或已失效。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, map[string]bool{"success": true})
}

func (router *Router) handleClaimVideo(writer http.ResponseWriter, request *http.Request) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return
	}

	var body struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil || strings.TrimSpace(body.SessionID) == "" {
		transport.WriteError(writer, http.StatusBadRequest, "缺少会话标识。")
		return
	}

	card, err := router.videoService.ClaimVideo(request.Context(), user, chi.URLParam(request, "id"), body.SessionID)
	if err != nil {
		log.Printf("[videos/claim] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "领取失败，请稍后重试。")
		return
	}
	if card == nil {
		transport.WriteError(writer, http.StatusConflict, "该条目正在被其他人领取，请稍后再试。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, map[string]any{"video": card})
}

func (router *Router) handleReleaseVideo(writer http.ResponseWriter, request *http.Request) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return
	}

	var body struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil || strings.TrimSpace(body.SessionID) == "" {
		transport.WriteError(writer, http.StatusBadRequest, "缺少会话标识。")
		return
	}

	released, err := router.videoService.ReleaseVideoClaim(request.Context(), user, chi.URLParam(request, "id"), body.SessionID)
	if err != nil {
		log.Printf("[videos/release] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "释放失败，请稍后重试。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, map[string]any{"released": released})
}

func (router *Router) handleDownloadVideo(writer http.ResponseWriter, request *http.Request) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return
	}

	var body struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil || strings.TrimSpace(body.SessionID) == "" {
		transport.WriteError(writer, http.StatusBadRequest, "缺少会话标识。")
		return
	}

	result, err := router.videoService.DownloadVideo(request.Context(), user, chi.URLParam(request, "id"), body.SessionID)
	if err != nil {
		log.Printf("[videos/download] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "下载链路创建失败，请稍后重试。")
		return
	}
	if result == nil {
		transport.WriteError(writer, http.StatusConflict, "该视频不可用，可能已被其他人领取或已超时释放。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, result)
}

func (router *Router) handleAdminOverview(writer http.ResponseWriter, request *http.Request) {
	_, ok := router.requireAdmin(writer, request)
	if !ok {
		return
	}

	overview, err := router.videoService.AdminOverview(request.Context())
	if err != nil {
		log.Printf("[admin/overview] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "后台列表加载失败。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, overview)
}

func (router *Router) handleAdminCreateDepartment(writer http.ResponseWriter, request *http.Request) {
	_, ok := router.requireAdmin(writer, request)
	if !ok {
		return
	}

	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		transport.WriteError(writer, http.StatusBadRequest, "部门表单无效。")
		return
	}

	if err := router.videoService.CreateDepartment(request.Context(), body.Name); err != nil {
		log.Printf("[admin/departments/create] %v", err)
		transport.WriteError(writer, http.StatusBadRequest, "部门创建失败。")
		return
	}

	transport.WriteJSON(writer, http.StatusCreated, map[string]bool{"success": true})
}

func (router *Router) handleAdminRenameDepartment(writer http.ResponseWriter, request *http.Request) {
	_, ok := router.requireAdmin(writer, request)
	if !ok {
		return
	}

	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		transport.WriteError(writer, http.StatusBadRequest, "部门表单无效。")
		return
	}

	if err := router.videoService.RenameDepartment(request.Context(), chi.URLParam(request, "id"), body.Name); err != nil {
		log.Printf("[admin/departments/rename] %v", err)
		transport.WriteError(writer, http.StatusBadRequest, "部门改名失败。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, map[string]bool{"success": true})
}

func (router *Router) handleAdminDeleteDepartment(writer http.ResponseWriter, request *http.Request) {
	_, ok := router.requireAdmin(writer, request)
	if !ok {
		return
	}

	if err := router.videoService.DeleteDepartment(request.Context(), chi.URLParam(request, "id")); err != nil {
		log.Printf("[admin/departments/delete] %v", err)
		transport.WriteError(writer, http.StatusBadRequest, "部门删除失败，请先清空该部门下的人员和视频。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, map[string]bool{"success": true})
}

func (router *Router) handleAdminCreateUser(writer http.ResponseWriter, request *http.Request) {
	_, ok := router.requireAdmin(writer, request)
	if !ok {
		return
	}

	var body struct {
		Username     string `json:"username"`
		DisplayName  string `json:"displayName"`
		Password     string `json:"password"`
		DepartmentID string `json:"departmentId"`
	}
	if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
		transport.WriteError(writer, http.StatusBadRequest, "用户表单无效。")
		return
	}

	if err := router.videoService.CreateUser(request.Context(), body.Username, body.DisplayName, body.Password, body.DepartmentID); err != nil {
		log.Printf("[admin/users/create] %v", err)
		transport.WriteError(writer, http.StatusBadRequest, "用户创建失败。")
		return
	}

	transport.WriteJSON(writer, http.StatusCreated, map[string]bool{"success": true})
}

func (router *Router) handleAdminApproveUser(writer http.ResponseWriter, request *http.Request) {
	_, ok := router.requireAdmin(writer, request)
	if !ok {
		return
	}

	approved, err := router.videoService.ApproveUser(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		log.Printf("[admin/users/approve] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "审核失败。")
		return
	}
	if !approved {
		transport.WriteError(writer, http.StatusNotFound, "待审核账号不存在。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, map[string]bool{"success": true})
}

func (router *Router) handleAdminDeleteUser(writer http.ResponseWriter, request *http.Request) {
	_, ok := router.requireAdmin(writer, request)
	if !ok {
		return
	}

	deleted, err := router.videoService.DeleteUser(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		log.Printf("[admin/users/delete] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "用户移除失败。")
		return
	}
	if !deleted {
		transport.WriteError(writer, http.StatusBadRequest, "用户不存在，或该账号不可删除。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, map[string]bool{"success": true})
}

func (router *Router) handleAdminCleanup(writer http.ResponseWriter, request *http.Request) {
	_, ok := router.requireAdmin(writer, request)
	if !ok {
		return
	}

	result, err := router.videoService.CleanupDeletedVideos(request.Context())
	if err != nil {
		log.Printf("[admin/cleanup] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "清理失败，请稍后重试。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, result)
}

func (router *Router) handleAdminDeleteVideo(writer http.ResponseWriter, request *http.Request) {
	_, ok := router.requireAdmin(writer, request)
	if !ok {
		return
	}

	deleted, err := router.videoService.HardDeleteVideo(request.Context(), chi.URLParam(request, "id"))
	if err != nil {
		log.Printf("[admin/delete] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "删除失败，请稍后重试。")
		return
	}
	if !deleted {
		transport.WriteError(writer, http.StatusNotFound, "视频不存在。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, map[string]bool{"success": true})
}

func (router *Router) handleCronCleanup(writer http.ResponseWriter, request *http.Request) {
	if router.config.CronSecret != "" && request.Header.Get("x-cron-secret") != router.config.CronSecret {
		transport.WriteError(writer, http.StatusUnauthorized, "Unauthorized")
		return
	}

	result, err := router.videoService.CleanupDeletedVideos(request.Context())
	if err != nil {
		log.Printf("[cron/cleanup] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "清理任务执行失败。")
		return
	}

	transport.WriteJSON(writer, http.StatusOK, result)
}

func (router *Router) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		startedAt := time.Now()
		next.ServeHTTP(writer, request)
		log.Printf("%s %s %s", request.Method, request.URL.Path, time.Since(startedAt))
	})
}

func (router *Router) requireUser(writer http.ResponseWriter, request *http.Request) (*model.SessionUser, bool) {
	user, err := router.authService.CurrentUser(request)
	if err != nil {
		log.Printf("[auth/current-user] %v", err)
		transport.WriteError(writer, http.StatusInternalServerError, "会话验证失败。")
		return nil, false
	}
	if user == nil {
		transport.WriteError(writer, http.StatusUnauthorized, "请先登录后再继续。")
		return nil, false
	}

	return user, true
}

func (router *Router) requireAdmin(writer http.ResponseWriter, request *http.Request) (*model.SessionUser, bool) {
	user, ok := router.requireUser(writer, request)
	if !ok {
		return nil, false
	}

	if user.Role != model.UserRoleAdmin {
		transport.WriteError(writer, http.StatusForbidden, "当前账号无权访问后台。")
		return nil, false
	}

	return user, true
}

func fileHeaderFromForm(request *http.Request, key string) (*multipart.FileHeader, error) {
	file, header, err := request.FormFile(key)
	if err != nil {
		return nil, err
	}

	_ = file.Close()
	return header, nil
}

func normalizeOptionalString(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}

	return &trimmed
}
