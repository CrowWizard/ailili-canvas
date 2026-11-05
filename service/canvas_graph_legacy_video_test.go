package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasGraphLegacyVideoRejectedClaimCannotBecomeUnknownSubmission(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()
	previous := safeProxyHTTPClient
	safeProxyHTTPClient = upstream.Client()
	t.Cleanup(func() { safeProxyHTTPClient = previous })
	_, _, _, _, err := ExecuteLegacyCanvasVideoRequest(context.Background(), CanvasMediaRequest{
		User: model.AuthUser{ID: "owner"}, BYOK: true, Model: "video", Endpoint: "/videos",
		Channel: model.ModelChannel{ID: "agent-byok:test", BaseURL: upstream.URL},
		Body:    []byte(`{"model":"video","prompt":"test"}`), ContentType: "application/json",
	}, "project", "client_video_task_original")
	if !errors.Is(err, ErrLegacyCanvasVideoNotDispatched) || calls != 0 {
		t.Fatal("rejected dispatch was not classified before provider call", calls, err)
	}
}

func TestCanvasGraphLegacyVideoMissingIdentityNeverStartsExecution(t *testing.T) {
	for _, input := range []struct{ project, id string }{{"", "client_video_task_id"}, {"project", ""}} {
		_, _, _, billing, err := ExecuteLegacyCanvasVideoRequest(context.Background(), CanvasMediaRequest{},
			input.project, input.id)
		if err == nil || err.Error() != "画布视频派发参数无效" || billing != nil {
			t.Fatal("invalid identity reached media execution", err)
		}
	}
}

func TestCanvasGraphVideoCanvasRoutingNeverFallsThroughToUnscopedProxy(t *testing.T) {
	_, _, _, billing, err := ExecuteVideoTaskRequest(context.Background(), CanvasMediaRequest{},
		"canvas", "", "client_video_task_id")
	if err == nil || err.Error() != "画布视频派发参数无效" || billing != nil {
		t.Fatal("canvas request fell through to unscoped proxy", err)
	}
}

func TestCanvasGraphLegacyVideoDispatchRequiresProjectAndStableID(t *testing.T) {
	user := model.AuthUser{ID: "owner", Username: "owner"}
	channel := model.ModelChannel{ID: "channel", Name: "channel"}
	task, err := prepareLegacyCanvasVideoDispatch(CanvasMediaRequest{User: user, Channel: channel, Model: "video"},
		"project", "client_video_task_original", "bill")
	if err != nil || task.UserID != "owner" || task.SourceID != "project" || task.Source != "canvas" ||
		task.BillingID != "bill" || task.ID != "client_video_task_original" || task.Status != "processing" {
		t.Fatal(task, err)
	}
	for _, input := range []struct{ project, id, bill string }{
		{"", "client_video_task_original", "bill"}, {"project", "", "bill"}, {"project", "id", ""},
	} {
		if _, err := prepareLegacyCanvasVideoDispatch(CanvasMediaRequest{User: user, Channel: channel, Model: "video"},
			input.project, input.id, input.bill); err == nil {
			t.Fatal("invalid dispatch accepted", input)
		}
	}
}
