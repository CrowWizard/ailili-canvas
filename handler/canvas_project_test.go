package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CrowWizard/canvas/repository"
	"github.com/CrowWizard/canvas/service"
)

func TestCanvasStateErrorsKeepIndependentConflictCodes(t *testing.T) {
	for _, tc := range []struct { name string; err error; status int; code string; revision int }{
		{"metadata", service.CanvasMetadataConflictError{CurrentRevision: 7}, http.StatusConflict, "CANVAS_METADATA_CONFLICT", 7},
		{"content", service.FlowRevisionConflictError{CurrentRevision: 13}, http.StatusConflict, "CANVAS_REVISION_CONFLICT", 13},
		{"workspace validation", service.CanvasProjectPatchError{Cause: errors.New("semantic field rejected")}, http.StatusBadRequest, "", 0},
		{"deleted", repository.ErrCanvasProjectDeleted, http.StatusNotFound, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeCanvasProjectError(w, tc.err)
			var envelope struct { Code int `json:"code"`; Data json.RawMessage `json:"data"`; Msg string `json:"msg"` }
			if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil { t.Fatal(err) }
			if w.Code != tc.status || envelope.Code == 0 || envelope.Msg == "" { t.Fatalf("wrong error response: %d %s", w.Code, w.Body.String()) }
			if tc.code != "" {
				var detail struct { Code string `json:"code"`; CurrentRevision int `json:"currentRevision"` }
				if err := json.Unmarshal(envelope.Data, &detail); err != nil { t.Fatal(err) }
				if detail.Code != tc.code || detail.CurrentRevision != tc.revision { t.Fatalf("wrong conflict scope: %s", w.Body.String()) }
			}
		})
	}
}
