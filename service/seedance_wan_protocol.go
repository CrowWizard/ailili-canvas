package service

import (
	"strings"

	"github.com/CrowWizard/canvas/model"
)

const (
	ModelChannelProtocolOpenAIWan         = "openai-wan"
	ModelChannelProtocolOpenAISeedance    = "openai-seedance"
	ModelChannelProtocolOpenAISeedanceTun = "openai-seedance-tun"
)

func IsWanVideoChannel(channel model.ModelChannel) bool {
	return strings.EqualFold(strings.TrimSpace(channel.Protocol), ModelChannelProtocolOpenAIWan)
}

func IsSeedanceChannel(channel model.ModelChannel) bool {
	return strings.EqualFold(strings.TrimSpace(channel.Protocol), ModelChannelProtocolOpenAISeedance)
}

func IsSeedanceTunChannel(channel model.ModelChannel) bool {
	return strings.EqualFold(strings.TrimSpace(channel.Protocol), ModelChannelProtocolOpenAISeedanceTun)
}
