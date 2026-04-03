package storage

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"video/server/internal/config"
	"video/server/internal/model"
	"video/server/internal/util"
)

type VideoRepository struct {
	db *sql.DB
}

const videoSelectBaseQuery = `
	SELECT
		v.id, v.title, v.description, v.original_filename, v.video_mime_type, v.cover_mime_type,
		v.size_bytes, v.object_key, v.cover_object_key, v.department_id, d.name, v.visibility_scope,
		v.uploaded_by_user_id, uploader.display_name, v.status, v.claim_session_id, v.claim_expires_at,
		v.deleted_at, v.created_at, v.updated_at
	FROM videos v
	LEFT JOIN departments d ON d.id = v.department_id
	LEFT JOIN users uploader ON uploader.id = v.uploaded_by_user_id
`

func OpenSQLite(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	if err := db.Ping(); err != nil {
		return nil, err
	}

	return db, nil
}

func NewVideoRepository(db *sql.DB) *VideoRepository {
	return &VideoRepository{db: db}
}

func (repo *VideoRepository) EnsureSchema(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS departments (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			slug TEXT NOT NULL UNIQUE,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			archived_at DATETIME
		)`,
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			username TEXT NOT NULL UNIQUE,
			display_name TEXT NOT NULL,
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL,
			status TEXT NOT NULL,
			department_id TEXT,
			approved_at DATETIME,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (department_id) REFERENCES departments(id)
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			token_hash TEXT NOT NULL UNIQUE,
			expires_at DATETIME NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			last_seen_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (user_id) REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS videos (
			id TEXT PRIMARY KEY,
			title TEXT NOT NULL,
			description TEXT,
			original_filename TEXT NOT NULL,
			video_mime_type TEXT NOT NULL,
			cover_mime_type TEXT,
			size_bytes INTEGER NOT NULL,
			object_key TEXT NOT NULL UNIQUE,
			cover_object_key TEXT UNIQUE,
			department_id TEXT,
			visibility_scope TEXT NOT NULL DEFAULT 'public',
			uploaded_by_user_id TEXT,
			status TEXT NOT NULL DEFAULT 'active',
			claim_session_id TEXT,
			claim_expires_at DATETIME,
			deleted_at DATETIME,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			FOREIGN KEY (department_id) REFERENCES departments(id),
			FOREIGN KEY (uploaded_by_user_id) REFERENCES users(id)
		)`,
		`CREATE TABLE IF NOT EXISTS upload_sessions (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			client_upload_key TEXT NOT NULL,
			title TEXT NOT NULL,
			description TEXT,
			original_filename TEXT NOT NULL,
			video_mime_type TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			chunk_size INTEGER NOT NULL,
			object_key TEXT NOT NULL UNIQUE,
			upload_id TEXT NOT NULL,
			department_id TEXT,
			visibility_scope TEXT NOT NULL DEFAULT 'public',
			status TEXT NOT NULL DEFAULT 'active',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			expires_at DATETIME NOT NULL,
			FOREIGN KEY (user_id) REFERENCES users(id),
			FOREIGN KEY (department_id) REFERENCES departments(id)
		)`,
		`CREATE TABLE IF NOT EXISTS upload_session_parts (
			session_id TEXT NOT NULL,
			part_number INTEGER NOT NULL,
			etag TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (session_id, part_number),
			FOREIGN KEY (session_id) REFERENCES upload_sessions(id) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS idx_departments_archived_at ON departments(archived_at)`,
		`CREATE INDEX IF NOT EXISTS idx_users_status_role ON users(status, role)`,
		`CREATE INDEX IF NOT EXISTS idx_users_department_id ON users(department_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_expires_at ON sessions(expires_at)`,
		`CREATE INDEX IF NOT EXISTS idx_videos_status_created_at ON videos(status, created_at DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_videos_claim_expires_at ON videos(claim_expires_at)`,
		`CREATE INDEX IF NOT EXISTS idx_upload_sessions_user_key_status ON upload_sessions(user_id, client_upload_key, status)`,
		`CREATE INDEX IF NOT EXISTS idx_upload_sessions_expires_at ON upload_sessions(expires_at)`,
	}

	for _, statement := range statements {
		if _, err := repo.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}

	// Older local databases may still come from the pre-auth version. Add the new
	// columns so the app can start without requiring a manual reset.
	if err := repo.ensureVideoColumn(ctx, "department_id", "TEXT"); err != nil {
		return err
	}
	if err := repo.ensureVideoColumn(ctx, "visibility_scope", "TEXT NOT NULL DEFAULT 'public'"); err != nil {
		return err
	}
	if err := repo.ensureVideoColumn(ctx, "uploaded_by_user_id", "TEXT"); err != nil {
		return err
	}

	if _, err := repo.db.ExecContext(
		ctx,
		`CREATE INDEX IF NOT EXISTS idx_videos_department_scope ON videos(department_id, visibility_scope, status)`,
	); err != nil {
		return err
	}

	return nil
}

func (repo *VideoRepository) EnsureSeedData(ctx context.Context, cfg config.Config) error {
	defaultDepartments := []struct {
		name string
		slug string
	}{
		{name: "一部", slug: "dept-one"},
		{name: "二部", slug: "dept-two"},
		{name: "三部", slug: "dept-three"},
		{name: "四部", slug: "dept-four"},
	}

	for _, department := range defaultDepartments {
		if _, err := repo.db.ExecContext(
			ctx,
			`INSERT OR IGNORE INTO departments (id, name, slug, created_at) VALUES (?, ?, ?, ?)`,
			util.NewID("department"),
			department.name,
			department.slug,
			time.Now().UTC(),
		); err != nil {
			return err
		}
	}

	if strings.TrimSpace(cfg.AdminPassword) == "" {
		return nil
	}

	hashedPassword, err := util.HashPassword(cfg.AdminPassword)
	if err != nil {
		return err
	}

	user, err := repo.GetUserByUsername(ctx, cfg.AdminUsername)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	if user == nil {
		_, err = repo.db.ExecContext(
			ctx,
			`INSERT INTO users (
				id, username, display_name, password_hash, role, status, created_at, updated_at, approved_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			util.NewID("user"),
			cfg.AdminUsername,
			cfg.AdminDisplayName,
			hashedPassword,
			model.UserRoleAdmin,
			model.UserStatusActive,
			now,
			now,
			now,
		)
		return err
	}

	_, err = repo.db.ExecContext(
		ctx,
		`UPDATE users
		 SET display_name = ?, password_hash = ?, role = ?, status = ?, department_id = NULL, approved_at = ?, updated_at = ?
		 WHERE id = ?`,
		cfg.AdminDisplayName,
		hashedPassword,
		model.UserRoleAdmin,
		model.UserStatusActive,
		now,
		now,
		user.ID,
	)
	return err
}

func (repo *VideoRepository) ListActiveDepartments(ctx context.Context) ([]model.Department, error) {
	rows, err := repo.db.QueryContext(
		ctx,
		`SELECT id, name, slug, created_at, archived_at
		 FROM departments
		 WHERE archived_at IS NULL
		 ORDER BY created_at ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	departments := make([]model.Department, 0)
	for rows.Next() {
		department, err := scanDepartment(rows)
		if err != nil {
			return nil, err
		}

		if department != nil {
			departments = append(departments, *department)
		}
	}

	return departments, rows.Err()
}

func (repo *VideoRepository) CreateDepartment(ctx context.Context, name string) (*model.Department, error) {
	now := time.Now().UTC()
	department := &model.Department{
		ID:        util.NewID("department"),
		Name:      strings.TrimSpace(name),
		Slug:      util.NewID("dept"),
		CreatedAt: now,
	}

	_, err := repo.db.ExecContext(
		ctx,
		`INSERT INTO departments (id, name, slug, created_at) VALUES (?, ?, ?, ?)`,
		department.ID,
		department.Name,
		department.Slug,
		department.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	return department, nil
}

func (repo *VideoRepository) RenameDepartment(ctx context.Context, departmentID string, name string) (bool, error) {
	result, err := repo.db.ExecContext(
		ctx,
		`UPDATE departments SET name = ? WHERE id = ? AND archived_at IS NULL`,
		strings.TrimSpace(name),
		departmentID,
	)
	if err != nil {
		return false, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rowsAffected > 0, nil
}

func (repo *VideoRepository) CountDepartmentDependencies(ctx context.Context, departmentID string) (int, int, error) {
	var userCount int
	if err := repo.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM users WHERE department_id = ? AND role = ? AND status != ?`,
		departmentID,
		model.UserRoleMember,
		model.UserStatusDisabled,
	).Scan(&userCount); err != nil {
		return 0, 0, err
	}

	var videoCount int
	if err := repo.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM videos WHERE department_id = ?`,
		departmentID,
	).Scan(&videoCount); err != nil {
		return 0, 0, err
	}

	return userCount, videoCount, nil
}

func (repo *VideoRepository) DeleteDepartment(ctx context.Context, departmentID string) (bool, error) {
	result, err := repo.db.ExecContext(ctx, `DELETE FROM departments WHERE id = ?`, departmentID)
	if err != nil {
		return false, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rowsAffected > 0, nil
}

func (repo *VideoRepository) DepartmentExists(ctx context.Context, departmentID string) (bool, error) {
	var count int
	err := repo.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM departments WHERE id = ? AND archived_at IS NULL`,
		departmentID,
	).Scan(&count)
	if err != nil {
		return false, err
	}

	return count > 0, nil
}

func (repo *VideoRepository) CreateUser(ctx context.Context, username string, displayName string, passwordHash string, role string, status string, departmentID *string) (*model.User, error) {
	now := time.Now().UTC()
	user := &model.User{
		ID:           util.NewID("user"),
		Username:     strings.TrimSpace(username),
		DisplayName:  strings.TrimSpace(displayName),
		PasswordHash: passwordHash,
		Role:         role,
		Status:       status,
		DepartmentID: departmentID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	var approvedAt any
	if status == model.UserStatusActive {
		user.ApprovedAt = &now
		approvedAt = now
	}

	_, err := repo.db.ExecContext(
		ctx,
		`INSERT INTO users (
			id, username, display_name, password_hash, role, status, department_id, approved_at, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		user.ID,
		user.Username,
		user.DisplayName,
		user.PasswordHash,
		user.Role,
		user.Status,
		user.DepartmentID,
		approvedAt,
		user.CreatedAt,
		user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	return repo.GetUserByID(ctx, user.ID)
}

func (repo *VideoRepository) ListAdminUsers(ctx context.Context) ([]model.User, error) {
	rows, err := repo.db.QueryContext(
		ctx,
		`SELECT u.id, u.username, u.display_name, u.password_hash, u.role, u.status, u.department_id, d.name, u.approved_at, u.created_at, u.updated_at
		 FROM users u
		 LEFT JOIN departments d ON d.id = u.department_id
		 ORDER BY u.created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanUsers(rows)
}

func (repo *VideoRepository) GetUserByID(ctx context.Context, id string) (*model.User, error) {
	row := repo.db.QueryRowContext(
		ctx,
		`SELECT u.id, u.username, u.display_name, u.password_hash, u.role, u.status, u.department_id, d.name, u.approved_at, u.created_at, u.updated_at
		 FROM users u
		 LEFT JOIN departments d ON d.id = u.department_id
		 WHERE u.id = ?`,
		id,
	)

	user, err := scanUser(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}

	return user, err
}

func (repo *VideoRepository) GetUserByUsername(ctx context.Context, username string) (*model.User, error) {
	row := repo.db.QueryRowContext(
		ctx,
		`SELECT u.id, u.username, u.display_name, u.password_hash, u.role, u.status, u.department_id, d.name, u.approved_at, u.created_at, u.updated_at
		 FROM users u
		 LEFT JOIN departments d ON d.id = u.department_id
		 WHERE lower(u.username) = lower(?)`,
		strings.TrimSpace(username),
	)

	user, err := scanUser(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}

	return user, err
}

func (repo *VideoRepository) ApproveUser(ctx context.Context, id string) (bool, error) {
	now := time.Now().UTC()
	result, err := repo.db.ExecContext(
		ctx,
		`UPDATE users
		 SET status = ?, approved_at = ?, updated_at = ?
		 WHERE id = ? AND status = ?`,
		model.UserStatusActive,
		now,
		now,
		id,
		model.UserStatusPending,
	)
	if err != nil {
		return false, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rowsAffected > 0, nil
}

func (repo *VideoRepository) DeleteUser(ctx context.Context, id string) (bool, error) {
	if _, err := repo.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
		return false, err
	}

	result, err := repo.db.ExecContext(ctx, `DELETE FROM users WHERE id = ? AND role != ?`, id, model.UserRoleAdmin)
	if err != nil {
		return false, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rowsAffected > 0, nil
}

func (repo *VideoRepository) CreateSession(ctx context.Context, userID string, tokenHash string, expiresAt time.Time) error {
	now := time.Now().UTC()
	_, err := repo.db.ExecContext(
		ctx,
		`INSERT INTO sessions (id, user_id, token_hash, expires_at, created_at, last_seen_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		util.NewID("session"),
		userID,
		tokenHash,
		expiresAt,
		now,
		now,
	)
	return err
}

func (repo *VideoRepository) GetSessionUserByTokenHash(ctx context.Context, tokenHash string) (*model.User, error) {
	now := time.Now().UTC()
	row := repo.db.QueryRowContext(
		ctx,
		`SELECT u.id, u.username, u.display_name, u.password_hash, u.role, u.status, u.department_id, d.name, u.approved_at, u.created_at, u.updated_at
		 FROM sessions s
		 JOIN users u ON u.id = s.user_id
		 LEFT JOIN departments d ON d.id = u.department_id
		 WHERE s.token_hash = ? AND s.expires_at > ? AND u.status = ?`,
		tokenHash,
		now,
		model.UserStatusActive,
	)

	user, err := scanUser(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil || user == nil {
		return user, err
	}

	_, _ = repo.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?`, now, tokenHash)
	return user, nil
}

func (repo *VideoRepository) DeleteSessionByTokenHash(ctx context.Context, tokenHash string) error {
	_, err := repo.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (repo *VideoRepository) GetActiveUploadSessionByClientKey(ctx context.Context, userID string, clientUploadKey string) (*model.UploadSession, error) {
	row := repo.db.QueryRowContext(
		ctx,
		`SELECT
			id, user_id, client_upload_key, title, description, original_filename, video_mime_type,
			size_bytes, chunk_size, object_key, upload_id, department_id, visibility_scope, status,
			created_at, updated_at, expires_at
		 FROM upload_sessions
		 WHERE user_id = ? AND client_upload_key = ? AND status = ? AND expires_at > ?
		 ORDER BY created_at DESC
		 LIMIT 1`,
		userID,
		clientUploadKey,
		model.UploadSessionStatusActive,
		time.Now().UTC(),
	)

	session, err := scanUploadSession(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return session, err
}

func (repo *VideoRepository) GetUploadSessionByID(ctx context.Context, id string) (*model.UploadSession, error) {
	row := repo.db.QueryRowContext(
		ctx,
		`SELECT
			id, user_id, client_upload_key, title, description, original_filename, video_mime_type,
			size_bytes, chunk_size, object_key, upload_id, department_id, visibility_scope, status,
			created_at, updated_at, expires_at
		 FROM upload_sessions
		 WHERE id = ?`,
		id,
	)

	session, err := scanUploadSession(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return session, err
}

func (repo *VideoRepository) CreateUploadSession(ctx context.Context, session model.UploadSession) (*model.UploadSession, error) {
	_, err := repo.db.ExecContext(
		ctx,
		`INSERT INTO upload_sessions (
			id, user_id, client_upload_key, title, description, original_filename, video_mime_type,
			size_bytes, chunk_size, object_key, upload_id, department_id, visibility_scope, status,
			created_at, updated_at, expires_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		session.ID,
		session.UserID,
		session.ClientUploadKey,
		session.Title,
		session.Description,
		session.OriginalFilename,
		session.VideoMimeType,
		session.SizeBytes,
		session.ChunkSize,
		session.ObjectKey,
		session.UploadID,
		session.DepartmentID,
		session.VisibilityScope,
		session.Status,
		session.CreatedAt,
		session.UpdatedAt,
		session.ExpiresAt,
	)
	if err != nil {
		return nil, err
	}

	return repo.GetUploadSessionByID(ctx, session.ID)
}

func (repo *VideoRepository) UpdateUploadSessionMetadata(ctx context.Context, sessionID string, title string, description *string, departmentID *string, visibilityScope string, expiresAt time.Time) error {
	_, err := repo.db.ExecContext(
		ctx,
		`UPDATE upload_sessions
		 SET title = ?, description = ?, department_id = ?, visibility_scope = ?, updated_at = ?, expires_at = ?
		 WHERE id = ? AND status = ?`,
		strings.TrimSpace(title),
		description,
		departmentID,
		visibilityScope,
		time.Now().UTC(),
		expiresAt,
		sessionID,
		model.UploadSessionStatusActive,
	)
	return err
}

func (repo *VideoRepository) UpsertUploadSessionPart(ctx context.Context, sessionID string, partNumber int, etag string, sizeBytes int64) error {
	_, err := repo.db.ExecContext(
		ctx,
		`INSERT INTO upload_session_parts (session_id, part_number, etag, size_bytes, created_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(session_id, part_number)
		 DO UPDATE SET etag = excluded.etag, size_bytes = excluded.size_bytes, created_at = excluded.created_at`,
		sessionID,
		partNumber,
		etag,
		sizeBytes,
		time.Now().UTC(),
	)
	return err
}

func (repo *VideoRepository) ListUploadSessionParts(ctx context.Context, sessionID string) ([]model.UploadSessionPart, error) {
	rows, err := repo.db.QueryContext(
		ctx,
		`SELECT session_id, part_number, etag, size_bytes, created_at
		 FROM upload_session_parts
		 WHERE session_id = ?
		 ORDER BY part_number ASC`,
		sessionID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	parts := make([]model.UploadSessionPart, 0)
	for rows.Next() {
		part, err := scanUploadSessionPart(rows)
		if err != nil {
			return nil, err
		}
		if part != nil {
			parts = append(parts, *part)
		}
	}

	return parts, rows.Err()
}

func (repo *VideoRepository) MarkUploadSessionCompleted(ctx context.Context, sessionID string) error {
	_, err := repo.db.ExecContext(
		ctx,
		`UPDATE upload_sessions
		 SET status = ?, updated_at = ?
		 WHERE id = ?`,
		model.UploadSessionStatusCompleted,
		time.Now().UTC(),
		sessionID,
	)
	return err
}

func (repo *VideoRepository) DeleteUploadSession(ctx context.Context, sessionID string) error {
	if _, err := repo.db.ExecContext(ctx, `DELETE FROM upload_session_parts WHERE session_id = ?`, sessionID); err != nil {
		return err
	}
	_, err := repo.db.ExecContext(ctx, `DELETE FROM upload_sessions WHERE id = ?`, sessionID)
	return err
}

func (repo *VideoRepository) AbortUploadSession(ctx context.Context, sessionID string) error {
	_, err := repo.db.ExecContext(
		ctx,
		`UPDATE upload_sessions
		 SET status = ?, updated_at = ?
		 WHERE id = ? AND status = ?`,
		model.UploadSessionStatusAborted,
		time.Now().UTC(),
		sessionID,
		model.UploadSessionStatusActive,
	)
	return err
}

func (repo *VideoRepository) ListExpiredUploadSessions(ctx context.Context, before time.Time) ([]model.UploadSession, error) {
	rows, err := repo.db.QueryContext(
		ctx,
		`SELECT
			id, user_id, client_upload_key, title, description, original_filename, video_mime_type,
			size_bytes, chunk_size, object_key, upload_id, department_id, visibility_scope, status,
			created_at, updated_at, expires_at
		 FROM upload_sessions
		 WHERE status = ? AND expires_at <= ?
		 ORDER BY expires_at ASC`,
		model.UploadSessionStatusActive,
		before,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	sessions := make([]model.UploadSession, 0)
	for rows.Next() {
		session, err := scanUploadSession(rows)
		if err != nil {
			return nil, err
		}
		if session != nil {
			sessions = append(sessions, *session)
		}
	}

	return sessions, rows.Err()
}

func (repo *VideoRepository) CreateVideo(ctx context.Context, input model.UploadRecordInput) (*model.StoredVideo, error) {
	now := time.Now().UTC()
	record := &model.StoredVideo{
		ID:               util.NewID("video"),
		Title:            input.Title,
		Description:      input.Description,
		OriginalFilename: input.OriginalFilename,
		VideoMimeType:    input.VideoMimeType,
		CoverMimeType:    input.CoverMimeType,
		SizeBytes:        input.SizeBytes,
		ObjectKey:        input.ObjectKey,
		CoverObjectKey:   input.CoverObjectKey,
		DepartmentID:     input.DepartmentID,
		VisibilityScope:  input.VisibilityScope,
		UploadedByUserID: input.UploadedByUserID,
		Status:           model.VideoStatusActive,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	_, err := repo.db.ExecContext(
		ctx,
		`INSERT INTO videos (
			id, title, description, original_filename, video_mime_type, cover_mime_type,
			size_bytes, object_key, cover_object_key, department_id, visibility_scope,
			uploaded_by_user_id, status, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		record.ID,
		record.Title,
		record.Description,
		record.OriginalFilename,
		record.VideoMimeType,
		record.CoverMimeType,
		record.SizeBytes,
		record.ObjectKey,
		record.CoverObjectKey,
		record.DepartmentID,
		record.VisibilityScope,
		record.UploadedByUserID,
		record.Status,
		record.CreatedAt,
		record.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	return repo.GetVideoByID(ctx, record.ID)
}

func (repo *VideoRepository) CountVisibleByStatus(ctx context.Context, user *model.SessionUser, status string) (int, error) {
	if user == nil {
		return 0, nil
	}

	query := `SELECT COUNT(*) FROM videos v WHERE v.status = ?`
	args := []any{status}
	query, args = appendVideoAccessClause(query, args, user)

	var count int
	err := repo.db.QueryRowContext(ctx, query, args...).Scan(&count)
	return count, err
}

func (repo *VideoRepository) ListRecentVisibleVideos(ctx context.Context, user *model.SessionUser, limit int) ([]model.StoredVideo, error) {
	query := videoSelectBaseQuery + ` WHERE v.status = ?`
	args := []any{model.VideoStatusActive}
	query, args = appendVideoAccessClause(query, args, user)
	query += ` ORDER BY v.created_at DESC LIMIT ?`
	args = append(args, limit)

	rows, err := repo.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanVideos(rows)
}

func (repo *VideoRepository) ListActiveVideosForUser(ctx context.Context, user *model.SessionUser) ([]model.StoredVideo, error) {
	query := videoSelectBaseQuery + ` WHERE v.status = ?`
	args := []any{model.VideoStatusActive}
	query, args = appendVideoAccessClause(query, args, user)
	query += ` ORDER BY v.created_at DESC`

	rows, err := repo.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanVideos(rows)
}

func (repo *VideoRepository) ListAdminVideos(ctx context.Context) ([]model.StoredVideo, error) {
	rows, err := repo.db.QueryContext(ctx, videoSelectBaseQuery+` ORDER BY v.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanVideos(rows)
}

func (repo *VideoRepository) ClaimVideo(ctx context.Context, id string, sessionID string, user *model.SessionUser, ttl time.Duration) (*model.StoredVideo, error) {
	now := time.Now().UTC()
	expiresAt := now.Add(ttl)

	query := `UPDATE videos AS v
		SET claim_session_id = ?, claim_expires_at = ?, updated_at = ?
		WHERE id = ? AND status = ? AND (
			claim_session_id IS NULL OR claim_expires_at < ? OR claim_session_id = ?
		)`
	args := []any{
		sessionID,
		expiresAt,
		now,
		id,
		model.VideoStatusActive,
		now,
		sessionID,
	}

	query, args = appendVideoAccessClause(query, args, user)
	result, err := repo.db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil || rowsAffected == 0 {
		return nil, err
	}

	return repo.GetAccessibleVideoByID(ctx, id, user)
}

func (repo *VideoRepository) ReleaseClaim(ctx context.Context, id string, sessionID string, user *model.SessionUser) (bool, error) {
	query := `UPDATE videos AS v
		SET claim_session_id = NULL, claim_expires_at = NULL, updated_at = ?
		WHERE id = ? AND status = ? AND claim_session_id = ?`
	args := []any{time.Now().UTC(), id, model.VideoStatusActive, sessionID}
	query, args = appendVideoAccessClause(query, args, user)

	result, err := repo.db.ExecContext(ctx, query, args...)
	if err != nil {
		return false, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rowsAffected > 0, nil
}

func (repo *VideoRepository) MarkDeletedForDownload(ctx context.Context, id string, sessionID string, user *model.SessionUser) (*model.StoredVideo, error) {
	video, err := repo.GetAccessibleVideoByID(ctx, id, user)
	if err != nil || video == nil {
		return nil, err
	}

	now := time.Now().UTC()
	if video.Status != model.VideoStatusActive ||
		video.ClaimSessionID == nil ||
		*video.ClaimSessionID != sessionID ||
		video.ClaimExpiresAt == nil ||
		!video.ClaimExpiresAt.After(now) {
		return nil, nil
	}

	query := `UPDATE videos AS v
		SET status = ?, claim_session_id = NULL, claim_expires_at = NULL, deleted_at = ?, updated_at = ?
		WHERE id = ? AND status = ? AND claim_session_id = ? AND claim_expires_at > ?`
	args := []any{
		model.VideoStatusDeleted,
		now,
		now,
		id,
		model.VideoStatusActive,
		sessionID,
		now,
	}
	query, args = appendVideoAccessClause(query, args, user)

	result, err := repo.db.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil || rowsAffected == 0 {
		return nil, err
	}

	video.Status = model.VideoStatusDeleted
	video.DeletedAt = &now
	video.ClaimSessionID = nil
	video.ClaimExpiresAt = nil

	return video, nil
}

func (repo *VideoRepository) ListDeletedVideos(ctx context.Context) ([]model.StoredVideo, error) {
	rows, err := repo.db.QueryContext(ctx, videoSelectBaseQuery+` WHERE v.status = ? ORDER BY v.created_at DESC`, model.VideoStatusDeleted)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanVideos(rows)
}

func (repo *VideoRepository) DeleteVideoByID(ctx context.Context, id string) (bool, error) {
	result, err := repo.db.ExecContext(ctx, `DELETE FROM videos WHERE id = ?`, id)
	if err != nil {
		return false, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rowsAffected > 0, nil
}

func (repo *VideoRepository) GetVideoByID(ctx context.Context, id string) (*model.StoredVideo, error) {
	row := repo.db.QueryRowContext(ctx, videoSelectBaseQuery+` WHERE v.id = ?`, id)
	video, err := scanVideo(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}

	return video, err
}

func (repo *VideoRepository) GetAccessibleVideoByID(ctx context.Context, id string, user *model.SessionUser) (*model.StoredVideo, error) {
	query := videoSelectBaseQuery + ` WHERE v.id = ?`
	args := []any{id}
	query, args = appendVideoAccessClause(query, args, user)

	row := repo.db.QueryRowContext(ctx, query, args...)
	video, err := scanVideo(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}

	return video, err
}

func (repo *VideoRepository) ensureVideoColumn(ctx context.Context, name string, definition string) error {
	rows, err := repo.db.QueryContext(ctx, `PRAGMA table_info(videos)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			columnName string
			columnType string
			notNull    int
			defaultVal sql.NullString
			pk         int
		)

		if err := rows.Scan(&cid, &columnName, &columnType, &notNull, &defaultVal, &pk); err != nil {
			return err
		}

		if strings.EqualFold(columnName, name) {
			return nil
		}
	}

	_, err = repo.db.ExecContext(ctx, fmt.Sprintf(`ALTER TABLE videos ADD COLUMN %s %s`, name, definition))
	return err
}

func appendVideoAccessClause(query string, args []any, user *model.SessionUser) (string, []any) {
	if user == nil {
		return query + ` AND 1 = 0`, args
	}

	if user.Role == model.UserRoleAdmin {
		return query, args
	}

	if user.DepartmentID == nil || strings.TrimSpace(*user.DepartmentID) == "" {
		return query + ` AND v.visibility_scope = ?`, append(args, model.VideoScopePublic)
	}

	return query + ` AND (v.visibility_scope = ? OR v.department_id = ?)`, append(args, model.VideoScopePublic, *user.DepartmentID)
}

func scanVideos(rows *sql.Rows) ([]model.StoredVideo, error) {
	videos := make([]model.StoredVideo, 0)
	for rows.Next() {
		video, err := scanVideo(rows)
		if err != nil {
			return nil, err
		}

		if video != nil {
			videos = append(videos, *video)
		}
	}

	return videos, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanVideo(row scanner) (*model.StoredVideo, error) {
	var (
		description    sql.NullString
		coverMimeType  sql.NullString
		coverObjectKey sql.NullString
		departmentID   sql.NullString
		departmentName sql.NullString
		uploadedByID   sql.NullString
		uploadedByName sql.NullString
		claimSessionID sql.NullString
		claimExpiresAt sql.NullTime
		deletedAt      sql.NullTime
	)

	video := &model.StoredVideo{}
	if err := row.Scan(
		&video.ID,
		&video.Title,
		&description,
		&video.OriginalFilename,
		&video.VideoMimeType,
		&coverMimeType,
		&video.SizeBytes,
		&video.ObjectKey,
		&coverObjectKey,
		&departmentID,
		&departmentName,
		&video.VisibilityScope,
		&uploadedByID,
		&uploadedByName,
		&video.Status,
		&claimSessionID,
		&claimExpiresAt,
		&deletedAt,
		&video.CreatedAt,
		&video.UpdatedAt,
	); err != nil {
		return nil, err
	}

	if description.Valid {
		video.Description = &description.String
	}
	if coverMimeType.Valid {
		video.CoverMimeType = &coverMimeType.String
	}
	if coverObjectKey.Valid {
		video.CoverObjectKey = &coverObjectKey.String
	}
	if departmentID.Valid {
		video.DepartmentID = &departmentID.String
	}
	if departmentName.Valid {
		video.DepartmentName = &departmentName.String
	}
	if uploadedByID.Valid {
		video.UploadedByUserID = &uploadedByID.String
	}
	if uploadedByName.Valid {
		video.UploadedByName = &uploadedByName.String
	}
	if claimSessionID.Valid {
		video.ClaimSessionID = &claimSessionID.String
	}
	if claimExpiresAt.Valid {
		value := claimExpiresAt.Time.UTC()
		video.ClaimExpiresAt = &value
	}
	if deletedAt.Valid {
		value := deletedAt.Time.UTC()
		video.DeletedAt = &value
	}

	if strings.TrimSpace(video.VisibilityScope) == "" {
		video.VisibilityScope = model.VideoScopePublic
	}

	return video, nil
}

func scanDepartment(row scanner) (*model.Department, error) {
	var archivedAt sql.NullTime

	department := &model.Department{}
	if err := row.Scan(
		&department.ID,
		&department.Name,
		&department.Slug,
		&department.CreatedAt,
		&archivedAt,
	); err != nil {
		return nil, err
	}

	if archivedAt.Valid {
		value := archivedAt.Time.UTC()
		department.ArchivedAt = &value
	}

	return department, nil
}

func scanUsers(rows *sql.Rows) ([]model.User, error) {
	users := make([]model.User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}

		if user != nil {
			users = append(users, *user)
		}
	}

	return users, rows.Err()
}

func scanUser(row scanner) (*model.User, error) {
	var (
		departmentID   sql.NullString
		departmentName sql.NullString
		approvedAt     sql.NullTime
	)

	user := &model.User{}
	if err := row.Scan(
		&user.ID,
		&user.Username,
		&user.DisplayName,
		&user.PasswordHash,
		&user.Role,
		&user.Status,
		&departmentID,
		&departmentName,
		&approvedAt,
		&user.CreatedAt,
		&user.UpdatedAt,
	); err != nil {
		return nil, err
	}

	if departmentID.Valid {
		user.DepartmentID = &departmentID.String
	}
	if departmentName.Valid {
		user.DepartmentName = &departmentName.String
	}
	if approvedAt.Valid {
		value := approvedAt.Time.UTC()
		user.ApprovedAt = &value
	}

	return user, nil
}

func scanUploadSession(row scanner) (*model.UploadSession, error) {
	var (
		description  sql.NullString
		departmentID sql.NullString
	)

	session := &model.UploadSession{}
	if err := row.Scan(
		&session.ID,
		&session.UserID,
		&session.ClientUploadKey,
		&session.Title,
		&description,
		&session.OriginalFilename,
		&session.VideoMimeType,
		&session.SizeBytes,
		&session.ChunkSize,
		&session.ObjectKey,
		&session.UploadID,
		&departmentID,
		&session.VisibilityScope,
		&session.Status,
		&session.CreatedAt,
		&session.UpdatedAt,
		&session.ExpiresAt,
	); err != nil {
		return nil, err
	}

	if description.Valid {
		session.Description = &description.String
	}
	if departmentID.Valid {
		session.DepartmentID = &departmentID.String
	}

	return session, nil
}

func scanUploadSessionPart(row scanner) (*model.UploadSessionPart, error) {
	var createdAt time.Time

	part := &model.UploadSessionPart{}
	if err := row.Scan(
		&part.SessionID,
		&part.PartNumber,
		&part.ETag,
		&part.SizeBytes,
		&createdAt,
	); err != nil {
		return nil, err
	}

	part.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	return part, nil
}
