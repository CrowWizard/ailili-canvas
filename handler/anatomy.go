package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/CrowWizard/canvas/service"
)

func UserAnatomyProjects(w http.ResponseWriter, r *http.Request) {
	v, e := service.ListAnatomyProjects(r.Context())
	if e != nil {
		FailError(w, e)
		return
	}
	OK(w, v)
}
func UserAnatomyProject(w http.ResponseWriter, r *http.Request) {
	v, e := service.GetAnatomyProject(r.Context(), r.PathValue("id"))
	if e != nil {
		FailError(w, e)
		return
	}
	OK(w, v)
}
func UserAnatomyCheckpoint(w http.ResponseWriter, r *http.Request) {
	v, e := service.GetAnatomyCheckpoint(r.Context(), r.PathValue("id"))
	if e != nil {
		FailError(w, e)
		return
	}
	OK(w, v)
}

func SaveUserAnatomyProject(w http.ResponseWriter, r *http.Request) {
	var in service.AnatomyProjectInput
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 12<<20)).Decode(&in) != nil {
		Fail(w, "项目数据格式错误或过大")
		return
	}
	v, e := service.SaveAnatomyProject(r.Context(), in)
	if e != nil {
		FailError(w, e)
		return
	}
	OK(w, v)
}
func GenerateAnatomy(w http.ResponseWriter, r *http.Request) {
	var in service.AnatomyGenerationRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 52<<20)).Decode(&in) != nil {
		Fail(w, "生成请求格式错误或过大")
		return
	}
	v, e := service.GenerateAnatomySVG(r.Context(), in)
	if e != nil {
		FailError(w, e)
		return
	}
	OK(w, v)
}
func anatomyStreamErrorMessage(err error) string {
	if errors.Is(err, context.Canceled) {
		return "请求已取消"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "生成请求超时"
	}
	var safe interface{ SafeMessage() string }
	if errors.As(err, &safe) {
		return safe.SafeMessage()
	}
	return "操作失败，请查看模型配置和调用记录后重试"
}

func GenerateAnatomyStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		FailWithStatus(w, http.StatusServiceUnavailable, "流式事件不可用")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	var eventID int64
	var writeMu sync.Mutex
	send := func(kind string, data any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		raw, err := json.Marshal(map[string]any{"id": atomic.AddInt64(&eventID, 1), "kind": kind, "data": data})
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintf(w, "data: %s\n\n", raw); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}
	heartbeatStop := make(chan struct{})
	heartbeatDone := make(chan struct{})
	defer func() {
		close(heartbeatStop)
		<-heartbeatDone
	}()
	go func() {
		defer close(heartbeatDone)
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				writeMu.Lock()
				_, _ = fmt.Fprint(w, ": heartbeat\n\n")
				flusher.Flush()
				writeMu.Unlock()
			case <-heartbeatStop:
				return
			case <-r.Context().Done():
				return
			}
		}
	}()
	var in service.AnatomyGenerationRequest
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 52<<20)).Decode(&in) != nil {
		_ = send("error", map[string]string{"message": "生成请求格式错误或过大"})
		return
	}
	if in.GenerationID == "" {
		in.GenerationID = uuid.NewString()
	}
	ctx := service.WithGenerationID(r.Context(), in.GenerationID)
	result, err := service.GenerateAnatomySVGWithProgress(ctx, in, func(progress service.AnatomyProgress) error {
		return send("progress", progress)
	})
	if err != nil {
		_ = send("error", map[string]string{"message": anatomyStreamErrorMessage(err)})
		return
	}
	_ = send("done", result)
}
