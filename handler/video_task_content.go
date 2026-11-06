package handler

import (
	"github.com/CrowWizard/canvas/service"
	"net/http"
)

func serveStoredVideoTaskContent(w http.ResponseWriter, r *http.Request, id string) bool {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		return false
	}
	task, found, err := service.GetUserVideoTask(user.ID, id)
	if err != nil {
		FailWithStatus(w, http.StatusInternalServerError, "读取视频任务失败")
		return true
	}
	if !found {
		FailWithStatus(w, http.StatusNotFound, "视频任务不存在或无权访问")
		return true
	}
	channel, err := service.VideoTaskChannel(task)
	if err != nil {
		FailWithStatus(w, http.StatusServiceUnavailable, "原视频渠道不可用")
		return true
	}
	upstreamID := firstNonEmpty(task.UpstreamTaskID, task.UpstreamVideoID)
	if upstreamID == "" {
		FailWithStatus(w, http.StatusConflict, "视频任务缺少上游标识")
		return true
	}
	endpoint := "/videos/" + upstreamID + "/content"
	path := resolveAIProxyPath(channel, task.Model, endpoint)
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet,
		resolveAIProxyURL(channel, task.Model, path), nil)
	if err != nil {
		Fail(w, "视频内容下载失败")
		return true
	}
	service.SetModelChannelAuthHeader(request, channel)
	copyAIResponse(w, request, channel, aiLogContext{Endpoint: endpoint, Method: http.MethodGet,
		Model: task.Model, Channel: channel, UserID: user.ID, UserDisplayName: task.UserDisplayName}, nil)
	return true
}
