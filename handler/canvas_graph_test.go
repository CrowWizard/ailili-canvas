package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCanvasGraphVideoRejectsAnonymousAndMalformedRequests(t *testing.T) {
	for _, body := range []string{
		`{"nodeId":"video","requestId":"request","request":{"model":"video"}}`,
		`{"unknown":true}`, `{"nodeId":"video"} {}`,
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/graph/video", strings.NewReader(body))
		StartUserCanvasGraphVideo(recorder, request, "project")
		var payload struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil || payload.Code == 0 {
			t.Fatal("video accepted without authentication", recorder.Body.String(), err)
		}
	}
}

func TestCanvasGraphImageRejectsAnonymousAndMalformedRequests(t *testing.T) {
	for _, body := range []string{
		`{"nodeId":"image","requestId":"request","endpoint":"/images/generations","request":{"model":"image"}}`,
		`{"unknown":true}`,
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/graph/image", strings.NewReader(body))
		StartUserCanvasGraphImage(recorder, request, "project")
		var payload struct {
			Code int `json:"code"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil || payload.Code == 0 {
			t.Fatal("image request accepted without authentication", recorder.Body.String(), err)
		}
	}
}

func TestCanvasGraphCreationAcceptsMetadataShapeButStillRequiresAuthentication(t *testing.T) {
	body := `{"projectId":"copy","title":"副本","change":{"expectedRevision":0,"nodes":[],"edges":[]},` +
		`"metadata":{"cover":{"mode":"canvas"},"autoTitlePending":false},"view":{"viewportJson":"{}"}}`
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/canvas/graphs", strings.NewReader(body))
	CreateUserCanvasGraph(recorder, request)
	var payload struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil || payload.Code == 0 ||
		recorder.Code == http.StatusBadRequest || payload.Msg != "操作失败" {
		t.Fatal("creation metadata bypassed authentication or failed decoding", payload, err)
	}
}

func TestCanvasGraphRequestRejectsUnknownTrailingAndOversizedJSON(t *testing.T) {
	for _, body := range []string{`{"unknown":1}`, `{"title":"x"} {}`, `{"title":`,
		`{"title":"` + strings.Repeat("x", 16<<20) + `"}`} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/graph", strings.NewReader(body))
		var input struct {
			Title string `json:"title"`
		}
		if readCanvasGraphRequest(recorder, request, &input) || recorder.Code != http.StatusBadRequest {
			t.Fatalf("invalid request accepted: status=%d bytes=%d", recorder.Code, len(body))
		}
	}
}
