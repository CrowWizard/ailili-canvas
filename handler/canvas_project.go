package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/CrowWizard/canvas/repository"
	"github.com/CrowWizard/canvas/service"
)

func UserCanvasProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := service.CurrentUserCanvasProjects(r.Context())
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, projects)
}

func UserCanvasProjectRevision(w http.ResponseWriter, r *http.Request, projectID string) {
	revision, err := service.CurrentUserCanvasProjectRevision(r.Context(), projectID)
	if err != nil {
		writeCanvasProjectError(w, err)
		return
	}
	OK(w, revision)
}

func UserCanvasProject(w http.ResponseWriter, r *http.Request, projectID string) {
	project, err := service.CurrentUserCanvasProject(r.Context(), projectID)
	if err != nil {
		writeCanvasProjectError(w, err)
		return
	}
	OK(w, project)
}

func SaveUserCanvasProject(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Data         json.RawMessage `json:"data"`
		FlowRevision *int            `json:"flowRevision"`
		ChangeType   string          `json:"changeType"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Data) == 0 {
		FailWithStatus(w, http.StatusBadRequest, "数据内容不能为空")
		return
	}
	expectedRevision := -1
	if request.FlowRevision != nil {
		expectedRevision = *request.FlowRevision
	}
	project, err := service.SaveCurrentUserCanvasProject(r.Context(), request.Data, expectedRevision, request.ChangeType)
	if err != nil {
		writeCanvasProjectError(w, err)
		return
	}
	OK(w, project)
}

func SaveUserCanvasWorkspace(w http.ResponseWriter, r *http.Request, projectID string) {
	var patch json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		FailWithStatus(w, http.StatusBadRequest, "画布工作区补丁无效")
		return
	}
	project, err := service.SaveCurrentUserCanvasWorkspace(r.Context(), projectID, patch)
	if err != nil {
		writeCanvasProjectError(w, err)
		return
	}
	OK(w, project)
}

func SaveUserCanvasMetadata(w http.ResponseWriter, r *http.Request, projectID string) {
	var patch json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		FailWithStatus(w, http.StatusBadRequest, "画布信息补丁无效")
		return
	}
	project, err := service.SaveCurrentUserCanvasMetadata(r.Context(), projectID, patch)
	if err != nil {
		writeCanvasProjectError(w, err)
		return
	}
	OK(w, project)
}

func UserCanvasFlowVersions(w http.ResponseWriter, r *http.Request, projectID string) {
	versions, err := service.ListCurrentUserFlowVersions(r.Context(), projectID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, versions)
}

func UserCanvasFlowVersion(w http.ResponseWriter, r *http.Request, projectID, revisionText string) {
	revision, err := strconv.Atoi(revisionText)
	if err != nil || revision < 1 {
		FailWithStatus(w, http.StatusBadRequest, "版本号无效")
		return
	}
	version, err := service.GetCurrentUserFlowVersion(r.Context(), projectID, revision)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, version)
}

func RestoreUserCanvasFlow(w http.ResponseWriter, r *http.Request, projectID string) {
	var request struct {
		Revision         int `json:"revision"`
		ExpectedRevision int `json:"expectedRevision"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Revision < 1 || request.ExpectedRevision < 0 {
		FailWithStatus(w, http.StatusBadRequest, "恢复参数无效")
		return
	}
	project, err := service.RestoreCurrentUserFlow(r.Context(), projectID, request.Revision, request.ExpectedRevision)
	if err != nil {
		writeCanvasProjectError(w, err)
		return
	}
	OK(w, project)
}

func writeCanvasProjectError(w http.ResponseWriter, err error) {
	if errors.Is(err, repository.ErrCanvasGraphRequired) || errors.Is(err, repository.ErrCanvasGraphNotReady) {
		writeJSONWithStatus(w, http.StatusConflict, response{Code: 1,
			Data: map[string]string{"code": "CANVAS_STORAGE_MODE_CONFLICT"}, Msg: err.Error()})
		return
	}
	if errors.Is(err, repository.ErrCanvasProjectDeleted) {
		FailWithStatus(w, http.StatusNotFound, err.Error())
		return
	}
	var metadataConflict service.CanvasMetadataConflictError
	if errors.As(err, &metadataConflict) {
		writeJSONWithStatus(w, http.StatusConflict, response{Code: 1, Data: map[string]any{"code": "CANVAS_METADATA_CONFLICT", "currentRevision": metadataConflict.CurrentRevision}, Msg: metadataConflict.SafeMessage()})
		return
	}
	var patchError service.CanvasProjectPatchError
	if errors.As(err, &patchError) {
		FailWithStatus(w, http.StatusBadRequest, patchError.SafeMessage())
		return
	}
	var conflict service.FlowRevisionConflictError
	if errors.As(err, &conflict) {
		writeJSONWithStatus(w, http.StatusConflict, response{Code: 1, Data: map[string]any{"code": "CANVAS_REVISION_CONFLICT", "currentRevision": conflict.CurrentRevision}, Msg: conflict.SafeMessage()})
		return
	}
	FailError(w, err)
}
