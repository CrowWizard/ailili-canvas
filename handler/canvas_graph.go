package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/CrowWizard/canvas/service"
	"gorm.io/gorm"
)

func UserCanvasGraph(w http.ResponseWriter, r *http.Request, projectID string) {
	graph, err := service.CurrentUserCanvasGraph(r.Context(), projectID)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	writeCanvasGraph(w, graph)
}

func CreateUserCanvasGraph(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ProjectID string                       `json:"projectId"`
		Title     string                       `json:"title"`
		Change    repository.CanvasGraphChange `json:"change"`
		View      *model.CanvasProjectView     `json:"view"`
		Metadata  json.RawMessage              `json:"metadata"`
	}
	if !readCanvasGraphRequest(w, r, &input) {
		return
	}
	views := []model.CanvasProjectView{}
	if input.View != nil {
		views = append(views, *input.View)
	}
	graph, err := service.CreateCurrentUserCanvasGraph(r.Context(), input.ProjectID, input.Title,
		input.Change, input.Metadata, views...)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	writeCanvasGraph(w, graph)
}

func SaveUserCanvasGraph(w http.ResponseWriter, r *http.Request, projectID string) {
	var change repository.CanvasGraphChange
	if !readCanvasGraphRequest(w, r, &change) {
		return
	}
	graph, err := service.SaveCurrentUserCanvasGraph(r.Context(), projectID, change)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	writeCanvasGraph(w, graph)
}

func SaveUserCanvasGraphView(w http.ResponseWriter, r *http.Request, projectID string) {
	var input struct {
		ExpectedRevision int                     `json:"expectedRevision"`
		View             model.CanvasProjectView `json:"view"`
	}
	if !readCanvasGraphRequest(w, r, &input) {
		return
	}
	if err := service.SaveCurrentUserCanvasGraphView(r.Context(), projectID, input.View, input.ExpectedRevision); err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	OK(w, map[string]int{"revision": input.ExpectedRevision + 1})
}

func UserCanvasGraphAttempt(w http.ResponseWriter, r *http.Request, projectID, id string) {
	snapshot, err := service.CurrentUserCanvasAttempt(r.Context(), projectID, id)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	OK(w, snapshot)
}

func StartUserCanvasGraphAudio(w http.ResponseWriter, r *http.Request, projectID string) {
	var input service.CanvasGraphAudioInput
	if !readCanvasGraphRequest(w, r, &input) {
		return
	}
	attempt, err := service.StartCurrentUserCanvasGraphAudio(r.Context(), projectID, input)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	OK(w, attempt)
}

func StartUserCanvasGraphImage(w http.ResponseWriter, r *http.Request, projectID string) {
	var input service.CanvasGraphImageInput
	if !readCanvasGraphRequest(w, r, &input) {
		return
	}
	attempt, err := service.StartCurrentUserCanvasGraphImage(r.Context(), projectID, input)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	OK(w, attempt)
}

func StopUserCanvasGraphAttempt(w http.ResponseWriter, r *http.Request, projectID, id string) {
	if err := service.StopCurrentUserCanvasAttempt(r.Context(), projectID, id); err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	OK(w, map[string]bool{"cancelRequested": true})
}

func StartUserCanvasGraphVideo(w http.ResponseWriter, r *http.Request, projectID string) {
	var input service.CanvasGraphVideoInput
	if !readCanvasGraphRequest(w, r, &input) {
		return
	}
	attempt, err := service.StartCurrentUserCanvasGraphVideo(r.Context(), projectID, input)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	OK(w, attempt)
}

func UserCanvasGraphRevisions(w http.ResponseWriter, r *http.Request, projectID string) {
	revisions, err := service.CurrentUserCanvasGraphRevisions(r.Context(), projectID)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	OK(w, revisions)
}

func UserCanvasGraphRevision(w http.ResponseWriter, r *http.Request, projectID, number string) {
	revision, err := strconv.Atoi(number)
	if err != nil || revision < 1 {
		FailWithStatus(w, http.StatusBadRequest, "版本号无效")
		return
	}
	snapshot, err := service.CurrentUserCanvasGraphRevision(r.Context(), projectID, revision)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	OK(w, snapshot)
}

func RestoreUserCanvasGraph(w http.ResponseWriter, r *http.Request, projectID string) {
	var input struct {
		Revision         int `json:"revision"`
		ExpectedRevision int `json:"expectedRevision"`
	}
	if !readCanvasGraphRequest(w, r, &input) {
		return
	}
	graph, err := service.RestoreCurrentUserCanvasGraph(r.Context(), projectID, input.Revision, input.ExpectedRevision)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	writeCanvasGraph(w, graph)
}

func writeCanvasGraph(w http.ResponseWriter, graph repository.CanvasGraph) {
	data, err := service.CanvasGraphProjectData(graph)
	if err != nil {
		writeCanvasGraphError(w, err)
		return
	}
	OK(w, struct {
		repository.CanvasGraph
		Data json.RawMessage `json:"data"`
	}{CanvasGraph: graph, Data: data})
}

func readCanvasGraphRequest(w http.ResponseWriter, r *http.Request, input any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err != nil {
		FailWithStatus(w, http.StatusBadRequest, "画布请求格式无效")
		return false
	}
	if decoder.Decode(new(any)) != io.EOF {
		FailWithStatus(w, http.StatusBadRequest, "画布请求只能包含一个对象")
		return false
	}
	return true
}

func writeCanvasGraphError(w http.ResponseWriter, err error) {
	if errors.Is(err, repository.ErrFlowRevisionConflict) {
		writeJSONWithStatus(w, http.StatusConflict, response{Code: 1,
			Data: map[string]string{"code": "CANVAS_REVISION_CONFLICT"}, Msg: "画布版本已更新，请重新加载后再保存"})
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		FailWithStatus(w, http.StatusNotFound, "画布记录不存在")
		return
	}
	writeCanvasProjectError(w, err)
}
