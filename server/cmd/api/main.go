package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"video/server/internal/api"
	"video/server/internal/auth"
	"video/server/internal/config"
	"video/server/internal/cronjob"
	"video/server/internal/service"
	"video/server/internal/storage"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	// The Go server is now the only backend entrypoint. It owns API routing,
	// SQLite access, OSS integration, admin auth, and the cleanup scheduler.
	db, err := storage.OpenSQLite(cfg.SQLitePath())
	if err != nil {
		log.Fatalf("open sqlite: %v", err)
	}
	defer db.Close()

	repo := storage.NewVideoRepository(db)
	if err := repo.EnsureSchema(context.Background()); err != nil {
		log.Fatalf("ensure schema: %v", err)
	}

	ossService, err := service.NewOSSService(cfg)
	if err != nil {
		log.Fatalf("init oss: %v", err)
	}

	authService := auth.NewSessionService(cfg, repo)
	if err := authService.Bootstrap(context.Background()); err != nil {
		log.Fatalf("bootstrap auth data: %v", err)
	}
	videoService := service.NewVideoService(repo, ossService)

	// Deleted records are removed from OSS and SQLite by a lightweight in-process
	// scheduler. Production can still call the cron endpoint as an external backup.
	scheduler := cronjob.NewCleanupScheduler(cfg, videoService)
	scheduler.Start()
	defer scheduler.Stop()

	server := &http.Server{
		Addr:              cfg.ServerAddr,
		Handler:           api.NewRouter(cfg, authService, videoService),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("server listening on %s", cfg.ServerAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown error: %v", err)
	}
}
