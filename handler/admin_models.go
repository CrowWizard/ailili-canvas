package handler

import (
	"encoding/json"
	"net/http"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func AdminModels(w http.ResponseWriter, r *http.Request) {
	models, err := service.AdminAIModels()
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, models)
}

func AdminSaveModel(w http.ResponseWriter, r *http.Request) {
	var input model.AIModel
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		FailWithStatus(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	result, err := service.SaveAdminAIModel(input)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminDeleteModel(w http.ResponseWriter, r *http.Request, modelID string) {
	if err := service.DeleteAdminAIModel(modelID); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}
