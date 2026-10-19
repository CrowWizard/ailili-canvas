package handler

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/CrowWizard/canvas/service"
)

func ExtractMediaAudio(w http.ResponseWriter, r *http.Request) {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		Fail(w, "请上传有效的视频文件（不超过 50 MB）")
		return
	}
	var data []byte
	var durationMs int64
	switch contentType {
	case "application/json":
		var request struct {
			StorageKey string `json:"storageKey"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			Fail(w, "视频来源格式错误")
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			Fail(w, "视频来源格式错误")
			return
		}
		data, durationMs, err = service.ExtractStoredVideoAudioWAV(r.Context(), request.StorageKey)
	case "multipart/form-data":
		r.Body = http.MaxBytesReader(w, r.Body, referenceVideoMaxBytes+(1<<20))
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
			Fail(w, "请上传有效的视频文件（不超过 50 MB）")
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		file, _, fileErr := r.FormFile("file")
		if fileErr != nil {
			Fail(w, "请选择要分离音频的视频")
			return
		}
		defer file.Close()
		data, durationMs, err = service.ExtractAudioWAV(r.Context(), file)
	default:
		Fail(w, "请上传有效的视频文件（不超过 50 MB）")
		return
	}
	if err != nil {
		if errors.Is(err, service.ErrMediaAuthentication) || errors.Is(err, service.ErrMediaForbidden) {
			FailError(w, err)
		} else {
			Fail(w, err.Error())
		}
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("X-Audio-Duration-Ms", strconv.FormatInt(durationMs, 10))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}
