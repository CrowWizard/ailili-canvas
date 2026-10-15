package service

import (
	"strings"

	"github.com/CrowWizard/ailili-canvas/model"
)

const ModelChannelProtocolH32API = "h32api"

func MiniMaxModels() []string {
	return []string{"MiniMax-H3"}
}

func IsMiniMaxChannel(channel model.ModelChannel) bool {
	return strings.EqualFold(strings.TrimSpace(channel.Protocol), ModelChannelProtocolH32API)
}

func IsMiniMaxH3ModelName(modelName string) bool {
	return strings.EqualFold(strings.TrimSpace(modelName), "MiniMax-H3")
}
