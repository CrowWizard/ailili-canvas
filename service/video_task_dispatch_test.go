package service

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestVideoDispatchSeparatesUnsentAndUnknown(t *testing.T) {
	for _, test := range []struct {
		name       string
		dispatched bool
		billing    *ModelBilling
		want       string
	}{
		{name: "not dispatched", want: "failed"},
		{name: "response lost", dispatched: true, want: "submission_unknown"},
		{name: "held charge", dispatched: true,
			billing: &ModelBilling{Charge: model.BillingCharge{Status: model.BillingAwaitingUsage}},
			want:    "submission_unknown"},
		{name: "explicit rejection", dispatched: true,
			billing: &ModelBilling{Charge: model.BillingCharge{Status: model.BillingRefunded}}, want: "failed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, update := videoTaskDispatchUpdate(model.VideoTask{}, nil, test.billing, errors.New("request failed"), test.dispatched)
			if update.Status != test.want {
				t.Fatalf("got %s want %s", update.Status, test.want)
			}
			if update.Status == "submission_unknown" && update.Error != "" {
				t.Fatal("uncertain submission must not become a refundable failure")
			}
		})
	}
}

func TestVideoDispatchRetainsProviderIdentityAndFailure(t *testing.T) {
	for _, payload := range []string{
		`{"task_id":"provider","status":"processing"}`,
		`{"task_id":"provider","status":"failed","error":"rejected","url":"https://example.com/video.mp4"}`,
	} {
		task, update := videoTaskDispatchUpdate(model.VideoTask{Model: "wan3.0-video"}, []byte(payload), nil, nil, true)
		if task.UpstreamTaskID != "provider" {
			t.Fatal(task)
		}
		if update.Error != "" && update.Status != "failed" {
			t.Fatal(update)
		}
	}
}

func TestVideoDispatchDistinguishesProviderQueue(t *testing.T) {
	_, update := videoTaskDispatchUpdate(model.VideoTask{Model: "wan3.0-video"},
		[]byte(`{"task_id":"provider","status":"queued"}`), nil, nil, true)
	if update.Status != "submitted" {
		t.Fatal(update)
	}
}

func TestVideoResponseHidesDispatchRequestAndShowsUnknown(t *testing.T) {
	task := model.VideoTask{ID: "local", Status: "submission_unknown", RequestPayload: []byte("private-body"),
		RequestContentType: "application/json", DispatchStartedAt: "private-marker", InputObjectIDs: []string{"private-file"}}
	raw, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"RequestPayload", "requestPayload", "InputObjectIDs", "DispatchStartedAt"} {
		if _, ok := fields[key]; ok {
			t.Fatal("private snapshot exposed", key)
		}
	}
	response := VideoTaskResponse(task)
	if response["status_message"] == nil || response["status"] != "submission_unknown" {
		t.Fatal(response)
	}
	if _, ok := response["error"]; ok {
		t.Fatal("unknown submission is not failure")
	}
}

func TestVideoDispatchUnknownIgnoresErrorPayloadURL(t *testing.T) {
	_, update := videoTaskDispatchUpdate(model.VideoTask{},
		[]byte(`{"status":"failed","url":"https://example.com/error.mp4"}`), nil,
		errors.New("response lost"), true)
	if update.Status != "submission_unknown" || update.VideoURL != "" || update.Error != "" {
		t.Fatal(update)
	}
	response := VideoTaskResponse(model.VideoTask{Status: "submission_unknown",
		LastResponse: `{"status":"failed"}`})
	if response["status"] != "submission_unknown" {
		t.Fatal(response)
	}
}

func TestVideoTaskCollectsInputReferences(t *testing.T) {
	ids := collectVideoTaskInputIDs([]byte(`{"reference_images":["/api/files/one/content"],"storageKey":"server:two"}`), "application/json")
	if len(ids) != 2 {
		t.Fatal(ids)
	}
}
