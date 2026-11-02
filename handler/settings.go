package handler

import (
	"encoding/json"
	"net/http"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

type adminChannelActionRequest struct {
	Index   *int               `json:"index"`
	Channel model.ModelChannel `json:"channel"`
	Model   string             `json:"model"`
}

func Settings(w http.ResponseWriter, r *http.Request) {
	settings, err := service.PublicSettings()
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, settings)
}

func AdminSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := service.AdminSettings()
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, settings)
}

func AdminSavePrivateSettings(w http.ResponseWriter, r *http.Request) {
	adminSaveSettingsPart(w, r, service.SavePrivateSettings)
}

func AdminSavePublicModels(w http.ResponseWriter, r *http.Request) {
	adminSaveSettingsPart(w, r, service.SavePublicModels)
}

func AdminSavePublicPrices(w http.ResponseWriter, r *http.Request) {
	adminSaveSettingsPart(w, r, service.SavePublicPrices)
}

func AdminSavePublicPrompts(w http.ResponseWriter, r *http.Request) {
	adminSaveSettingsPart(w, r, service.SavePublicPrompts)
}

func AdminSavePublicAccess(w http.ResponseWriter, r *http.Request) {
	adminSaveSettingsPart(w, r, service.SavePublicAccess)
}

func adminSaveSettingsPart[T any](w http.ResponseWriter, r *http.Request, save func(T) (T, error)) {
	var input T
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		Fail(w, "配置参数无效")
		return
	}
	result, err := save(input)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminChannelModels(w http.ResponseWriter, r *http.Request) {
	var request adminChannelActionRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	models, err := service.AdminChannelModels(request.Index, request.Channel)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, models)
}

func AdminTestChannelModel(w http.ResponseWriter, r *http.Request) {
	var request adminChannelActionRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	result, err := service.AdminTestChannelModel(request.Index, request.Channel, request.Model)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminUpstreamUsageSync(w http.ResponseWriter, r *http.Request) {
	if err := service.SyncAllUpstreamUsage(); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

func AdminUpstreamUsageStatus(w http.ResponseWriter, r *http.Request) {
	result, err := service.UpstreamUsageStatus()
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}
