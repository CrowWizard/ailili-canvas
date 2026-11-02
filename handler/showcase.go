package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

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

func ShowcaseThumbnail(w http.ResponseWriter, r *http.Request, workID, objectID string) {
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	sizeText := r.URL.Query()["size"]
	if len(sizeText) != 1 {
		FailWithStatus(w, http.StatusBadRequest, "size 必须为 32、160、640 或 1600")
		return
	}
	size, err := strconv.Atoi(sizeText[0])
	if err != nil {
		FailWithStatus(w, http.StatusBadRequest, "size 必须为 32、160、640 或 1600")
		return
	}
	file, err := service.ShowcaseThumbnail(r.Context(), workID, objectID, r.Method, size)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrShowcaseNotFound):
			failShowcase(w, err)
		case errors.Is(err, service.ErrThumbnailSize):
			FailWithStatus(w, http.StatusBadRequest, "size 必须为 32、160、640 或 1600")
		case errors.Is(err, service.ErrThumbnailMissing):
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Retry-After", "2")
			FailWithStatus(w, http.StatusAccepted, "预览正在后台生成")
		case errors.Is(err, service.ErrThumbnailUnsupported):
			FailWithStatus(w, http.StatusUnsupportedMediaType, "该媒体不支持缩略图")
		case errors.Is(err, service.ErrThumbnailGeneration):
			FailWithStatus(w, http.StatusServiceUnavailable, "预览后台生成失败")
		default:
			failShowcase(w, err)
		}
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		FailWithStatus(w, http.StatusInternalServerError, "读取缩略图失败")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	http.ServeContent(w, r, "thumbnail.jpg", info.ModTime(), file)
}

func failShowcase(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrShowcaseNotFound) {
		FailWithStatus(w, http.StatusNotFound, "作品不存在或已下架")
		return
	}
	FailError(w, err)
}
