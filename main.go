package main

import (
	"log"

	"github.com/CrowWizard/ailili-canvas/config"
	"github.com/CrowWizard/ailili-canvas/handler"
	"github.com/CrowWizard/ailili-canvas/router"
	"github.com/CrowWizard/ailili-canvas/service"
)

func main() {
	if err := config.Load(); err != nil {
		log.Fatal(err)
	}
	if err := service.InitRedis(); err != nil {
		log.Fatal(err)
	}
	if err := service.EnsureDefaultAdmin(); err != nil {
		log.Fatal(err)
	}
	service.StartPromptSyncScheduler()
	service.StartCanvasProjectCleanupScheduler()
	service.StartStorageUploadCleanupScheduler()
	handler.StartVideoTaskPoller()
	log.Fatal(router.New().Run(":" + config.Cfg.Port))
}
