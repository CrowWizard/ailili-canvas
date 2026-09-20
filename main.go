package main

import (
	"log"

	"github.com/tigerowo/infinite-canvas/config"
	"github.com/tigerowo/infinite-canvas/handler"
	"github.com/tigerowo/infinite-canvas/router"
	"github.com/tigerowo/infinite-canvas/service"
)

func main() {
	if err := config.Load(); err != nil {
		log.Fatal(err)
	}
	if err := service.EnsureDefaultAdmin(); err != nil {
		log.Fatal(err)
	}
	if err := service.MigrateLegacyCanvasProjects(); err != nil {
		log.Fatal(err)
	}
	if err := service.RebuildStorageObjectRefs(); err != nil {
		log.Fatal(err)
	}
	if config.Cfg.StorageNormalizePublicURL {
		if err := service.NormalizeStorageObjectPublicURLs(); err != nil {
			log.Fatal(err)
		}
	}
	service.StartVideoMediaBackfill()
	handler.StartVideoTaskPoller()
	log.Fatal(router.New().Run(":" + config.Cfg.Port))
}
