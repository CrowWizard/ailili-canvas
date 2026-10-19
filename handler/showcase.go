package handler

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/CrowWizard/canvas/service"
)

func ListShowcase(w http.ResponseWriter, r *http.Request) {
	result, err := service.ListShowcase(r.Context(), parseQuery(r))
	if err != nil {
		failShowcase(w, err)
		return
	}
	OK(w, result)
}

func GetShowcase(w http.ResponseWriter, r *http.Request, id string) {
	result, err := service.GetShowcase(r.Context(), id)
	if err != nil {
		failShowcase(w, err)
		return
	}
	OK(w, result)
}

func PublishShowcase(w http.ResponseWriter, r *http.Request) {
	var input service.PublishShowcaseInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		Fail(w, "作品信息格式错误")
		return
	}
	result, err := service.PublishShowcase(r.Context(), input)
	if err != nil {
		failShowcase(w, err)
		return
	}
	OK(w, result)
}

func CloneShowcase(w http.ResponseWriter, r *http.Request, id string) {
	project, err := service.CloneShowcase(r.Context(), id)
	if err != nil {
		failShowcase(w, err)
		return
	}
	OK(w, project)
}

func DeleteShowcase(w http.ResponseWriter, r *http.Request, id string) {
	if err := service.DeleteShowcase(r.Context(), id); err != nil {
		failShowcase(w, err)
		return
	}
	OK(w, true)
}

// ShowcaseContent authorizes publication membership; Nginx transfers the bytes.
func ShowcaseContent(w http.ResponseWriter, r *http.Request, workID, objectID string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	object, redirect, err := service.ShowcaseContentRedirect(r.Context(), workID, objectID, r.Method)
	if err != nil {
		failShowcase(w, err)
		return
	}
	// The protected internal transfer supplies the single media cache policy.
	w.Header().Del("Cache-Control")
	w.Header().Set("Content-Type", object.MimeType)
	w.Header().Set("X-Accel-Redirect", redirect)
	w.WriteHeader(http.StatusOK)
}

func failShowcase(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrShowcaseNotFound) {
		FailWithStatus(w, http.StatusNotFound, "作品不存在或已下架")
		return
	}
	FailError(w, err)
}
