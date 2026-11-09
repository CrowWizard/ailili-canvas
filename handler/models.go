package handler

import (
	"net/http"

	"github.com/CrowWizard/canvas/service"
)

func ListModels(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录")
		return
	}
	data, err := service.ListModelsForUser(user, r.URL.Query().Get("type"))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, data)
}
