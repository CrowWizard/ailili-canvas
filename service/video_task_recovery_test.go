package service

import (
	"encoding/json"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestLegacyVideoRecoverySnapshot(t *testing.T) {
	project := model.CanvasProject{ID: "project", UserID: "owner", WorkspaceData: `{"nodeRuntime":{"node":{"videoTaskId":"upstream-original","videoTaskVideoId":"video-original"}}}`}
	flow := model.Flow{Data: `{"nodes":[{"id":"node","type":"video","metadata":{"model":"original-model","channelId":"original-channel"}}]}`}
	task, err := legacyVideoRecoverySnapshot(project, flow, "node")
	if err != nil {
		t.Fatal(err)
	}
	if task.UpstreamTaskID != "upstream-original" || task.UpstreamVideoID != "video-original" || task.Model != "original-model" || task.ChannelID != "original-channel" || !task.RecoveryOnly || task.Status != "submission_unknown" || task.BillingID != "" || task.RequestPayload != nil {
		t.Fatalf("unsafe snapshot: %+v", task)
	}
	for _, id := range []string{"client_video_task_local", "video-task-local", ""} {
		project.WorkspaceData = `{"nodeRuntime":{"node":{"videoTaskId":` + quoteRecoveryTest(id) + `}}}`
		if _, err := legacyVideoRecoverySnapshot(project, flow, "node"); err == nil {
			t.Fatalf("accepted local-only ID %q", id)
		}
	}
	project.WorkspaceData = `{}`
	for _, raw := range []string{
		`{"nodes":[{"id":"node","type":"image","metadata":{"videoTaskId":"upstream","model":"m","channelId":"c"}}]}`,
		`{"nodes":[{"id":"node","type":"video","metadata":{"videoTaskId":"upstream","model":"m"}}]}`,
		`{"nodes":[{"id":"node","type":"video","metadata":{"videoTaskId":"upstream","channelId":"c"}}]}`,
		`{"nodes":[]}`,
	} {
		flow.Data = raw
		if _, err := legacyVideoRecoverySnapshot(project, flow, "node"); err == nil {
			t.Fatalf("accepted invalid saved node: %s", raw)
		}
	}
}

func quoteRecoveryTest(s string) string { raw, _ := json.Marshal(s); return string(raw) }

func TestRecoveredVideoNeverFinalizesBilling(t *testing.T) {
	task := model.VideoTask{RecoveryOnly: true, BillingID: "must-not-load", Status: "failed"}
	if got := finalizeVideoTaskBilling(task); got.BillingID != task.BillingID || got.Status != task.Status || !got.RecoveryOnly {
		t.Fatal("changed recovered billing")
	}
}

func TestLegacyVideoRecoveryStableIdentityAndStoredResult(t *testing.T) {
	project := model.CanvasProject{ID: "p", UserID: "u"}
	flow := model.Flow{Data: `{"nodes":[{"id":"n","type":"video","metadata":{"storageKey":"server:owned-video"}}]}`}
	a, err := legacyVideoRecoverySnapshot(project, flow, "n")
	if err != nil {
		t.Fatal(err)
	}
	b, err := legacyVideoRecoverySnapshot(project, flow, "n")
	if err != nil || a.ID != b.ID || a.Status != "completed" || a.VideoURL != "/api/files/owned-video/content" {
		t.Fatal(a, b, err)
	}
	project.UserID = "other"
	c, err := legacyVideoRecoverySnapshot(project, flow, "n")
	if err != nil || c.ID == a.ID {
		t.Fatal("identity crossed account", err)
	}
	project.GraphVersion = 1
	if _, err := legacyVideoRecoverySnapshot(project, flow, "n"); err == nil {
		t.Fatal("accepted graph1")
	}
	project.GraphVersion = 0
	project.DeletedAt = "deleted"
	if _, err := legacyVideoRecoverySnapshot(project, flow, "n"); err == nil {
		t.Fatal("accepted deleted project")
	}
	for _, id := range []string{"/videos/other", "x?query", "x#fragment", "client_video_task_x", "video-task-x", "recovered_video_task_x"} {
		if legacyVideoProviderID(id) != "" {
			t.Fatal("accepted unsafe provider ID", id)
		}
	}
}
