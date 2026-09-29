package handler

import (
	"encoding/json"
	"net/http"

	"github.com/tigerowo/infinite-canvas/service"
)

func ConcatUserVideos(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Clips    []service.ConcatClip `json:"clips"`
		FileName string               `json:"fileName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "参数无效")
		return
	}
	result, err := service.ConcatUserVideos(r.Context(), request.Clips, request.FileName)
	if err != nil {
		Fail(w, err.Error())
		return
	}
	OK(w, result)
}
