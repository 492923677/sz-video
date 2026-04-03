package cronjob

import (
	"context"
	"log"

	"github.com/robfig/cron/v3"

	"video/server/internal/config"
	"video/server/internal/service"
)

type CleanupScheduler struct {
	config       config.Config
	videoService *service.VideoService
	cron         *cron.Cron
}

func NewCleanupScheduler(cfg config.Config, videoService *service.VideoService) *CleanupScheduler {
	return &CleanupScheduler{
		config:       cfg,
		videoService: videoService,
		cron:         cron.New(),
	}
}

func (scheduler *CleanupScheduler) Start() {
	if !scheduler.config.AutoCleanupEnabled {
		return
	}

	_, err := scheduler.cron.AddFunc("0 * * * *", func() {
		result, err := scheduler.videoService.CleanupDeletedVideos(context.Background())
		if err != nil {
			log.Printf("[video-cleanup] failed: %v", err)
			return
		}

		log.Printf("[video-cleanup] scanned=%d cleaned=%d", result.ScannedCount, result.CleanedCount)
	})
	if err != nil {
		log.Printf("[video-cleanup] schedule error: %v", err)
		return
	}

	scheduler.cron.Start()
}

func (scheduler *CleanupScheduler) Stop() {
	scheduler.cron.Stop()
}
