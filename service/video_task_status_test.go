package service

import (
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestNormalizedVideoTaskOutcomePrioritizesProviderFailureOverContentURL(t *testing.T) {
	tests := []struct {
		name, status, message, url, want string
	}{
		{name: "uppercase failure with moderation text", status: "FAILURE", message: "Green net check rejected text (input)", url: "https://video.example/videos/task/content", want: "failed"},
		{name: "failed status with content URL", status: "failed", url: "https://video.example/videos/task/content", want: "failed"},
		{name: "processing content endpoint is not ready", status: "processing", url: "https://video.example/videos/task/content", want: "processing"},
		{name: "completed content endpoint is ready", status: "completed", url: "https://video.example/videos/task/content", want: "completed"},
		{name: "completed task without URL remains recoverable", status: "completed", want: "completed"},
		{name: "processing direct URL is complete", status: "processing", url: "https://cdn.example/video.mp4", want: "completed"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizedVideoTaskOutcome(test.status, test.message, test.url); got != test.want {
				t.Fatalf("normalizedVideoTaskOutcome(%q, %q, %q) = %q, want %q", test.status, test.message, test.url, got, test.want)
			}
		})
	}
}
func TestVideoTaskResponseNormalizesFailureFromLastProviderResponse(t *testing.T) {
	task := model.VideoTask{
		ID:             "local-task",
		Status:         "processing",
		ProviderStatus: "processing",
		VideoURL:       "https://provider.example/videos/task/content",
		LastResponse:   `{"status":"FAILURE","error":{"message":"Green net check rejected text (input)"}}`,
	}
	response := VideoTaskResponse(task)
	if response["status"] != "failed" {
		t.Fatalf("status = %v, want failed", response["status"])
	}
	if _, exists := response["url"]; exists {
		t.Fatal("failed response exposed content endpoint URL")
	}
	errorPayload, ok := response["error"].(map[string]any)
	if !ok || errorPayload["message"] != "DataInspectionFailed：内容审核未通过，请修改提示词后重试" {
		t.Fatalf("unexpected provider rejection: %#v", response["error"])
	}
}

func TestVideoTaskResponseFaceDetectionSuspect(t *testing.T) {
	const payload = `{"billingUsage":{"reported":false},"id":"task-test","model":"wan3.0-video","progress":100,"status":"failed","error":{"code":"FaceDetectionSuspect","message":"The input content is suspected to include real human faces."}}`
	for _, task := range []model.VideoTask{
		{Status: "failed", Error: "The input content is suspected to include real human faces.", ErrorDetail: payload},
		{Status: "failed", Error: "FaceDetectionSuspect"},
	} {
		response := VideoTaskResponse(task)
		errorPayload, ok := response["error"].(map[string]any)
		if !ok || errorPayload["code"] != "FaceDetectionSuspect" || errorPayload["message"] != "疑似包含真人面部，模型分控生成失败" {
			t.Fatalf("unexpected face detection error: %#v", response["error"])
		}
		if response["status"] != "failed" || response["error_detail"] != task.ErrorDetail {
			t.Fatalf("status or original detail changed: %#v", response)
		}
	}
}
