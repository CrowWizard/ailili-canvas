package handler

import (
	"encoding/json"
	"net/http"

	"github.com/CrowWizard/canvas/service"
)

func RecoverCanvasVideoTask(w http.ResponseWriter, r *http.Request) {
	if _, ok := service.UserFromContext(r.Context()); !ok {
		FailWithStatus(w, http.StatusUnauthorized, "请先登录")
		return
	}
	var input struct {
		ProjectID string `json:"projectId"`
		NodeID    string `json:"nodeId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		FailWithStatus(w, http.StatusBadRequest, "恢复参数无效")
		return
	}
	task, err := service.RecoverCanvasVideoTask(r.Context(), input.ProjectID, input.NodeID)
	if err != nil {
		Fail(w, err.Error())
		return
	}
	OK(w, service.VideoTaskResponse(task))
}
