package service

import (
	"context"
	"errors"
	"testing"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

func TestCanvasGraphVideoRecoveryNeverDispatchesUnknownRequest(t *testing.T) {
	calls := 0
	ops := canvasGraphVideoOps{
		execute: func(context.Context, CanvasMediaRequest) ([]byte, int, string, *ModelBilling, error) {
			t.Fatal("recovery replayed POST")
			return nil, 0, "", nil, nil
		},
		save: func(repository.CanvasAttemptResult) error { return nil },
		poll: func(context.Context, string) ([]byte, error) { calls++; return nil, errors.New("offline") },
	}
	result, err := resumeCanvasGraphVideo(context.Background(), model.CanvasGenerationAttempt{
		ID: "attempt", StartedAt: "started", RequestJSON: `{"model":"video"}`}, nil, ops)
	if err != nil || calls != 0 || result.Status != "processing" || result.ErrorCode != "VIDEO_RESULT_UNCONFIRMED" {
		t.Fatal(result, calls, err)
	}
}

func TestCanvasGraphVideoRecoveryUsesOriginalProviderFacts(t *testing.T) {
	reads, saves, finalizes := 0, 0, 0
	ops := canvasGraphVideoOps{
		poll: func(_ context.Context, id string) ([]byte, error) {
			reads++
			if id != "original" {
				t.Fatal(id)
			}
			return []byte(`{"id":"original","status":"completed","url":"https://example.test/video.mp4"}`), nil
		},
		wait: func(context.Context) error { return nil },
		save: func(result repository.CanvasAttemptResult) error {
			saves++
			if result.ProviderTaskID != "original" || result.BillingID != "bill" {
				t.Fatal(result)
			}
			return nil
		},
		finalize: func(_ *ModelBilling, status string, _ []byte) error {
			finalizes++
			if saves == 0 || status != "completed" {
				t.Fatal(saves, status)
			}
			return nil
		},
		persist: func(context.Context, MediaParsedVideoTaskPayload) ([]model.CanvasGenerationOutput, error) {
			return []model.CanvasGenerationOutput{{ID: "out"}}, nil
		},
	}
	attempt := model.CanvasGenerationAttempt{ID: "attempt", ProviderTaskID: "original", BillingID: "bill",
		DispatchStartedAt: "sent", RequestJSON: `{"model":"video"}`, Progress: 25}
	result, err := resumeCanvasGraphVideo(context.Background(), attempt, &ModelBilling{}, ops)
	if err != nil || reads != 1 || finalizes != 1 || result.Status != "completed" || result.Progress != 100 {
		t.Fatal(result, reads, finalizes, err)
	}
}

func TestCanvasGraphVideoRecoveryExtractsProviderIDFromSavedResponse(t *testing.T) {
	reads := 0
	ops := canvasGraphVideoOps{
		poll: func(_ context.Context, id string) ([]byte, error) {
			reads++
			if id != "saved-provider" {
				t.Fatalf("queried provider id %q", id)
			}
			return []byte(`{"id":"saved-provider","status":"processing","progress":20}`), errors.New("still running")
		},
		save: func(repository.CanvasAttemptResult) error { return nil },
	}
	result, err := resumeCanvasGraphVideo(context.Background(), model.CanvasGenerationAttempt{
		RequestJSON: `{"model":"video"}`, ProviderResponseJSON: `{"id":"saved-provider","status":"processing"}`}, nil, ops)
	if err != nil || reads != 1 || result.ErrorCode != "VIDEO_RESULT_UNCONFIRMED" {
		t.Fatal(result, reads, err)
	}
}

func TestCanvasGraphVideoRecoveryWithoutBillingCannotSettle(t *testing.T) {
	finalized := false
	ops := canvasGraphVideoOps{
		poll: func(context.Context, string) ([]byte, error) {
			return []byte(`{"id":"provider","status":"completed","url":"https://example.test/video.mp4"}`), nil
		},
		save: func(repository.CanvasAttemptResult) error { return nil },
		finalize: func(*ModelBilling, string, []byte) error {
			finalized = true
			return nil
		},
		persist: func(context.Context, MediaParsedVideoTaskPayload) ([]model.CanvasGenerationOutput, error) {
			return []model.CanvasGenerationOutput{{ID: "output"}}, nil
		},
	}
	result, err := resumeCanvasGraphVideo(context.Background(), model.CanvasGenerationAttempt{
		ProviderTaskID: "provider", RequestJSON: `{"model":"video"}`}, nil, ops)
	if err != nil || finalized || result.ErrorCode != "VIDEO_RESULT_UNCONFIRMED" {
		t.Fatal(result, finalized, err)
	}
}

func TestCanvasGraphVideoRecoveryRejectsDifferentProviderIDBeforeSettlement(t *testing.T) {
	ops := canvasGraphVideoOps{
		poll: func(context.Context, string) ([]byte, error) {
			return []byte(`{"id":"other","status":"completed","url":"https://example.test/video.mp4"}`), nil
		},
		save:     func(repository.CanvasAttemptResult) error { return nil },
		finalize: func(*ModelBilling, string, []byte) error { t.Fatal("settled different task"); return nil },
	}
	result, err := resumeCanvasGraphVideo(context.Background(), model.CanvasGenerationAttempt{
		ProviderTaskID: "original", RequestJSON: `{"model":"video"}`}, &ModelBilling{}, ops)
	if err != nil || result.ErrorCode != "VIDEO_RESULT_UNCONFIRMED" {
		t.Fatal(result, err)
	}
}

func TestCanvasGraphVideoStartedMarkerAloneDoesNotTriggerRecovery(t *testing.T) {
	if canvasGraphVideoNeedsRecovery(model.CanvasGenerationAttempt{StartedAt: "started"}) {
		t.Fatal("preparation marker was treated as an upstream dispatch")
	}
	if canvasGraphVideoCanExecute(model.CanvasGenerationAttempt{Status: "processing", StartedAt: "started"}) {
		t.Fatal("processing attempt without dispatch facts was replayable")
	}
	if !canvasGraphVideoCanExecute(model.CanvasGenerationAttempt{Status: "queued"}) {
		t.Fatal("queued attempt was not executable")
	}
	if !canvasGraphVideoNeedsRecovery(model.CanvasGenerationAttempt{DispatchStartedAt: "sent"}) {
		t.Fatal("dispatch marker was not treated as recoverable")
	}
}
