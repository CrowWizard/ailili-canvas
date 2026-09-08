package handler

import (
	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/service"
)

func isMiniMaxH3Channel(channel model.ModelChannel, modelName string) bool {
	return service.IsMiniMaxChannel(channel) && service.IsMiniMaxH3ModelName(modelName)
}
