package config

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv             string
	ServerAddr         string
	DatabaseURL        string
	WebOrigin          string
	AllowedOrigins     []string
	SessionCookieName  string
	SessionMaxAgeHours int
	AdminUsername      string
	AdminDisplayName   string
	AdminPassword      string
	CronSecret         string
	AutoCleanupEnabled bool
	OSS                OSSConfig
}

type OSSConfig struct {
	Region          string
	Bucket          string
	Endpoint        string
	AccessKeyID     string
	AccessKeySecret string
	SignExpiresIn   int64
}

func Load() (Config, error) {
	loadEnvFileIfPresent(".env")
	loadEnvFileIfPresent(filepath.Join("server", ".env"))

	cfg := Config{
		AppEnv:             envOrDefault("APP_ENV", "development"),
		ServerAddr:         envOrDefault("SERVER_ADDR", ":8080"),
		DatabaseURL:        envOrDefault("DATABASE_URL", "file:./data/dev.db"),
		WebOrigin:          envOrDefault("WEB_ORIGIN", "http://localhost:5173"),
		AllowedOrigins:     splitCSV(envOrDefault("ALLOWED_ORIGINS", "http://localhost:5173")),
		SessionCookieName:  envOrDefault("SESSION_COOKIE_NAME", "video-session"),
		SessionMaxAgeHours: 24 * 30,
		AdminUsername:      envOrDefault("ADMIN_USERNAME", "admin"),
		AdminDisplayName:   envOrDefault("ADMIN_DISPLAY_NAME", "系统管理员"),
		AdminPassword:      os.Getenv("ADMIN_PASSWORD"),
		CronSecret:         os.Getenv("CRON_SECRET"),
		AutoCleanupEnabled: envOrDefault("AUTO_CLEANUP_ENABLED", "true") != "false",
		OSS: OSSConfig{
			Region:          os.Getenv("OSS_REGION"),
			Bucket:          os.Getenv("OSS_BUCKET"),
			Endpoint:        os.Getenv("OSS_ENDPOINT"),
			AccessKeyID:     os.Getenv("OSS_ACCESS_KEY_ID"),
			AccessKeySecret: os.Getenv("OSS_ACCESS_KEY_SECRET"),
			SignExpiresIn:   3600,
		},
	}

	if raw := strings.TrimSpace(os.Getenv("OSS_SIGN_EXPIRES_IN")); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || value <= 0 {
			return Config{}, fmt.Errorf("invalid OSS_SIGN_EXPIRES_IN: %q", raw)
		}
		cfg.OSS.SignExpiresIn = value
	}

	if raw := strings.TrimSpace(os.Getenv("SESSION_MAX_AGE_HOURS")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value <= 0 {
			return Config{}, fmt.Errorf("invalid SESSION_MAX_AGE_HOURS: %q", raw)
		}
		cfg.SessionMaxAgeHours = value
	}

	cfg.OSS.Endpoint = normalizeOSSEndpoint(cfg.OSS.Endpoint)

	return cfg, nil
}

func (c Config) SQLitePath() string {
	value := strings.TrimSpace(c.DatabaseURL)
	value = strings.TrimPrefix(value, "file:")

	if index := strings.Index(value, "?"); index >= 0 {
		value = value[:index]
	}

	if filepath.IsAbs(value) {
		return value
	}

	return filepath.Clean(value)
}

func (c Config) HasOSSConfig() bool {
	return c.OSS.Region != "" &&
		c.OSS.Bucket != "" &&
		c.OSS.Endpoint != "" &&
		c.OSS.AccessKeyID != "" &&
		c.OSS.AccessKeySecret != ""
}

func (c Config) IsProduction() bool {
	return strings.EqualFold(c.AppEnv, "production")
}

func envOrDefault(key string, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}

	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}

	return result
}

func loadEnvFileIfPresent(filename string) {
	file, err := os.Open(filename)
	if err != nil {
		return
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}

		if _, exists := os.LookupEnv(key); exists {
			continue
		}

		value = strings.TrimSpace(value)
		value = strings.Trim(value, "\"")
		value = strings.Trim(value, "'")
		_ = os.Setenv(key, value)
	}
}

func normalizeOSSEndpoint(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return value
	}

	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		return value
	}

	return "https://" + value
}
