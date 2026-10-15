package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/CrowWizard/ailili-canvas/service"
)

func UserCanvasProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := service.CurrentUserCanvasProjects(r.Context())
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, projects)
}

func SaveUserCanvasProject(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Data          json.RawMessage `json:"data"`
		FlowRevision  *int            `json:"flowRevision"`
		CreateVersion bool            `json:"createVersion"`
		ChangeType    string          `json:"changeType"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Data) == 0 {
		FailWithStatus(w, http.StatusBadRequest, "数据内容不能为空")
		return
	}
	expectedRevision := -1
	if request.FlowRevision != nil {
		expectedRevision = *request.FlowRevision
	}
	project, err := service.SaveCurrentUserCanvasProject(r.Context(), request.Data, expectedRevision, request.CreateVersion, request.ChangeType)
	if err != nil {
		writeCanvasProjectError(w, err)
		return
	}
	OK(w, project)
}

func SyncUserCanvasProjects(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Projects []json.RawMessage `json:"projects"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		FailWithStatus(w, http.StatusBadRequest, "画布项目参数无效")
		return
	}
	projects, err := service.SyncCurrentUserCanvasProjects(r.Context(), request.Projects)
	if err != nil {
		writeCanvasProjectError(w, err)
		return
	}
	OK(w, projects)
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
	var conflict service.FlowRevisionConflictError
	if errors.As(err, &conflict) {
		writeJSONWithStatus(w, http.StatusConflict, response{Code: 1, Data: map[string]any{"code": "CANVAS_REVISION_CONFLICT", "currentRevision": conflict.CurrentRevision}, Msg: conflict.SafeMessage()})
		return
	}
	FailError(w, err)
}
