package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/CrowWizard/canvas/service"
)

func storageBatchIDs(w http.ResponseWriter, r *http.Request) ([]string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	var request struct {
		IDs []string `json:"ids"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		FailWithStatus(w, http.StatusBadRequest, "文件列表格式错误")
		return nil, false
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		FailWithStatus(w, http.StatusBadRequest, "文件列表格式错误")
		return nil, false
	}
	return request.IDs, true
}

func failStorageBatch(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrMediaBatchIDs) {
		FailWithStatus(w, http.StatusBadRequest, "每次请提供 1 至 100 个不同文件 ID")
		return
	}
	failMediaAccess(w, err)
}

// FileAccessBatch is the browser-only bulk capability endpoint.
func FileAccessBatch(w http.ResponseWriter, r *http.Request) {
	ids, ok := storageBatchIDs(w, r)
	if !ok {
		return
	}
	result, err := service.IssueStorageObjectAccessBatch(r.Context(), ids)
	if err != nil {
		failStorageBatch(w, err)
		return
	}
	OK(w, result)
}

// FileThumbnailStatuses reads job state without starting background work.
func FileThumbnailStatuses(w http.ResponseWriter, r *http.Request) {
	ids, ok := storageBatchIDs(w, r)
	if !ok {
		return
	}
	result, err := service.StorageObjectThumbnailStatuses(r.Context(), ids)
	if err != nil {
		failStorageBatch(w, err)
		return
	}
	OK(w, result)
}
