package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/handler"
	"github.com/CrowWizard/canvas/router"
	"github.com/CrowWizard/canvas/service"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := config.Load(); err != nil {
		return err
	}
	if err := service.InitRedis(); err != nil {
		return err
	}
	if err := service.EnsureDefaultAdmin(); err != nil {
		return err
	}
	if err := service.RebuildStorageObjectRefs(); err != nil {
		return err
	}
	if err := service.ReconcileImageOperationsAfterRestart(); err != nil {
		return err
	}
	if config.Cfg.StorageNormalizePublicURL {
		if err := service.NormalizeStorageObjectPublicURLs(); err != nil {
			return err
		}
	}
	stopThumbnails, err := service.StartStorageThumbnailWorkers(ctx)
	if err != nil {
		return err
	}
	defer stopThumbnails()
	stopDurations, err := service.StartStorageDurationWorkers(ctx)
	if err != nil {
		return err
	}
	defer stopDurations()
	if err := service.StartCanvasAgentRuntime(ctx); err != nil {
		return err
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := service.CloseCanvasAgentRuntime(closeCtx); err != nil {
			log.Printf("close canvas Agent runtime: %v", err)
		}
	}()
	service.StartPromptSyncScheduler()
	service.StartUpstreamUsageScheduler()
	service.StartStorageUploadCleanupScheduler()
	handler.StartVideoTaskPoller()
	service.StartCanvasGraphVideoRecovery(ctx)
	server := &http.Server{Addr: ":" + config.Cfg.Port, Handler: router.New()}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown HTTP server: %v", err)
		}
	}()
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
