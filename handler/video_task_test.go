package handler

import "testing"

func TestParseVideoTaskPayloadUnwrapsH3Task(t *testing.T) {
	task := parseVideoTaskPayload([]byte(`{"task":{"id":"task-h3","task_id":"task-upstream","status":"processing","duration":5,"resolution":"2K"}}`), "MiniMax-H3")
	if task.UpstreamTaskID != "task-upstream" {
		t.Fatalf("parsed task ID = %q", task.UpstreamTaskID)
	}
	if task.Status != "processing" {
		t.Fatalf("status = %q", task.Status)
	}
	if task.Seconds != "5" {
		t.Fatalf("seconds = %q", task.Seconds)
	}
	if task.Size != "2K" {
		t.Fatalf("size = %q", task.Size)
	}
}
