package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"video/server/internal/config"
	"video/server/internal/model"
	"video/server/internal/storage"
	"video/server/internal/util"
)

type SessionService struct {
	config config.Config
	repo   *storage.VideoRepository
}

func NewSessionService(cfg config.Config, repo *storage.VideoRepository) *SessionService {
	return &SessionService{
		config: cfg,
		repo:   repo,
	}
}

func (service *SessionService) Bootstrap(ctx context.Context) error {
	return service.repo.EnsureSeedData(ctx, service.config)
}

func (service *SessionService) Authenticate(ctx context.Context, username string, password string) (*model.SessionUser, string, error) {
	user, err := service.repo.GetUserByUsername(ctx, username)
	if err != nil || user == nil {
		return nil, "", err
	}

	if user.Status != model.UserStatusActive || !util.CheckPassword(user.PasswordHash, password) {
		return nil, "", nil
	}

	rawToken, tokenHash, err := service.newSessionToken()
	if err != nil {
		return nil, "", err
	}

	expiresAt := time.Now().UTC().Add(time.Duration(service.config.SessionMaxAgeHours) * time.Hour)
	if err := service.repo.CreateSession(ctx, user.ID, tokenHash, expiresAt); err != nil {
		return nil, "", err
	}

	sessionUser := service.toSessionUser(*user)
	return &sessionUser, rawToken, nil
}

func (service *SessionService) CurrentUser(request *http.Request) (*model.SessionUser, error) {
	cookie, err := request.Cookie(service.config.SessionCookieName)
	if err != nil {
		return nil, nil
	}

	token := strings.TrimSpace(cookie.Value)
	if token == "" {
		return nil, nil
	}

	user, err := service.repo.GetSessionUserByTokenHash(request.Context(), hashToken(token))
	if err != nil || user == nil {
		return nil, err
	}

	sessionUser := service.toSessionUser(*user)
	return &sessionUser, nil
}

func (service *SessionService) Logout(request *http.Request) error {
	cookie, err := request.Cookie(service.config.SessionCookieName)
	if err != nil {
		return nil
	}

	token := strings.TrimSpace(cookie.Value)
	if token == "" {
		return nil
	}

	return service.repo.DeleteSessionByTokenHash(request.Context(), hashToken(token))
}

func (service *SessionService) BuildCookie(token string) *http.Cookie {
	return &http.Cookie{
		Name:     service.config.SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   service.config.IsProduction(),
		MaxAge:   int((time.Duration(service.config.SessionMaxAgeHours) * time.Hour).Seconds()),
	}
}

func (service *SessionService) ClearCookie() *http.Cookie {
	return &http.Cookie{
		Name:     service.config.SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   service.config.IsProduction(),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	}
}

func (service *SessionService) toSessionUser(user model.User) model.SessionUser {
	return model.SessionUser{
		ID:             user.ID,
		Username:       user.Username,
		DisplayName:    user.DisplayName,
		Role:           user.Role,
		DepartmentID:   user.DepartmentID,
		DepartmentName: user.DepartmentName,
	}
}

func (service *SessionService) newSessionToken() (string, string, error) {
	buffer := make([]byte, 32)
	if _, err := rand.Read(buffer); err != nil {
		return "", "", err
	}

	rawToken := hex.EncodeToString(buffer)
	return rawToken, hashToken(rawToken), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
