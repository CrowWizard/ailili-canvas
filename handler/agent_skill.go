package handler

import (
	"encoding/json"
	"net/http"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func AgentSkills(w http.ResponseWriter, r *http.Request) {
	items, err := service.ListSystemAgentSkills(r.Context())
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, items)
}

func AgentSkillFile(w http.ResponseWriter, r *http.Request, id string) {
	file, err := service.GetSystemAgentSkillFile(r.Context(), id, r.URL.Query().Get("path"))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, file)
}

func UserAgentSkills(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	items, err := service.ListUserAgentSkills(r.Context(), user.ID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, items)
}

func SaveUserAgentSkill(w http.ResponseWriter, r *http.Request) {
	var item model.AgentSkill
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		FailWithStatus(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	result, err := service.SaveUserAgentSkill(r.Context(), user.ID, item)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserAgentSkillFile(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	file, err := service.GetUserAgentSkillFile(r.Context(), user.ID, id, r.URL.Query().Get("path"))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, file)
}

func DeleteUserAgentSkill(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	if err := service.DeleteUserAgentSkill(r.Context(), user.ID, id); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

func AdminAgentSkills(w http.ResponseWriter, r *http.Request) {
	items, err := service.ListAdminAgentSkills(r.Context())
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, items)
}

func AdminAgentSkillFiles(w http.ResponseWriter, r *http.Request, id string) {
	items, err := service.GetAdminAgentSkillFiles(r.Context(), id)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, items)
}

func SaveAdminAgentSkill(w http.ResponseWriter, r *http.Request) {
	var item model.AgentSkill
	if err := json.NewDecoder(r.Body).Decode(&item); err != nil {
		FailWithStatus(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	result, err := service.SaveAdminAgentSkill(r.Context(), item)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func DeleteAdminAgentSkill(w http.ResponseWriter, r *http.Request, id string) {
	if err := service.DeleteAdminAgentSkill(r.Context(), id); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}
