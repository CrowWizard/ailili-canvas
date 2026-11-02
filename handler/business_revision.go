package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/CrowWizard/canvas/repository"
	"github.com/CrowWizard/canvas/service"
)

type businessResponse struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (w *businessResponse) Header() http.Header { return w.header }
func (w *businessResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *businessResponse) Write(data []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.body.Write(data)
}

func parseBusinessIfMatch(value string) (int64, bool) {
	value = strings.TrimSpace(value)
	if len(value) < 3 || value[0] != '"' || value[len(value)-1] != '"' {
		return 0, false
	}
	for _, digit := range value[1 : len(value)-1] {
		if digit < '0' || digit > '9' {
			return 0, false
		}
	}
	revision, err := strconv.ParseInt(value[1:len(value)-1], 10, 64)
	return revision, err == nil
}

// BusinessRevision buffers JSON until the transaction commits, so a failed CAS or
// reference update never acknowledges or exposes an uncommitted business write.
func BusinessRevision(resource string, next http.HandlerFunc) http.HandlerFunc {
	return businessResource(resource, next, true)
}

// HistoryRecords 保留事务与删除保护，不要求客户端持有整个历史的版本。
func HistoryRecords(resource string, next http.HandlerFunc) http.HandlerFunc {
	return businessResource(resource, next, false)
}

func businessResource(resource string, next http.HandlerFunc, versioned bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		user, ok := service.UserFromContext(r.Context())
		if !ok || user.ID == "" {
			FailWithStatus(w, http.StatusUnauthorized, "请先登录")
			return
		}
		write := r.Method != http.MethodGet && r.Method != http.MethodHead
		var expected *int64
		if write && versioned {
			if strings.TrimSpace(r.Header.Get("If-Match")) == "" {
				writeJSONWithStatus(w, http.StatusPreconditionRequired, response{
					Code: 1,
					Data: map[string]any{"code": "BUSINESS_REVISION_REQUIRED", "resource": resource},
					Msg: "缺少已读取的数据版本，请先加载后再操作",
				})
				return
			}
			value, valid := parseBusinessIfMatch(r.Header.Get("If-Match"))
			if !valid {
				FailWithStatus(w, http.StatusBadRequest, "If-Match 数据版本格式无效")
				return
			}
			expected = &value
		}
		buffer := &businessResponse{header: make(http.Header)}
		failedResponse := errors.New("business response failed")
		revision, err := repository.BusinessResourceTransaction(r.Context(), user.ID, resource, expected, write, func(ctx context.Context) error {
			next(buffer, r.WithContext(ctx))
			var result struct {
				Code int `json:"code"`
			}
			if buffer.status >= http.StatusBadRequest || json.Unmarshal(buffer.body.Bytes(), &result) != nil || result.Code != 0 {
				return failedResponse
			}
			return nil
		})
		if err != nil && !errors.Is(err, failedResponse) {
			FailError(w, err)
			return
		}
		for key, values := range buffer.header {
			w.Header()[key] = values
		}
		if err == nil && versioned {
			w.Header().Set("ETag", `"`+strconv.FormatInt(revision, 10)+`"`)
		}
		status := buffer.status
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = w.Write(buffer.body.Bytes())
	}
}
