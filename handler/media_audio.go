package handler

import (
	"net/http"
	"strconv"

	"github.com/CrowWizard/canvas/service"
)

func ExtractMediaAudio(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, referenceVideoMaxBytes+(1<<20))
	err := r.ParseMultipartForm(8 << 20)
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	if err != nil {
		Fail(w, "请上传有效的视频文件（不超过 50 MB）")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		Fail(w, "请选择要分离音频的视频")
		return
	}
	defer file.Close()
	data, durationMs, err := service.ExtractAudioWAV(r.Context(), file)
	if err != nil {
		Fail(w, err.Error())
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("X-Audio-Duration-Ms", strconv.FormatInt(durationMs, 10))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}
