package repository

import (
	"errors"
	"reflect"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasGraphRejectsReplacingProcessingAttempt(t *testing.T) {
	for name, dispatched := range map[string]bool{"processing_without_bill": false, "dispatched_with_cancel_intent": true} {
		t.Run(name, func(t *testing.T) {
			db, scope := canvasGraphTestDB(t)
			if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
				t.Fatal(err)
			}
			if err := createCanvasAttempt(db, graphTestAttempt("original")); err != nil {
				t.Fatal(err)
			}
			if dispatched {
				allowed, err := claimCanvasAttemptDispatch(db, scope, "original", "bill", "dispatch")
				if err != nil || !allowed {
					t.Fatal(allowed, err)
				}
				if err := requestCanvasAttemptCancel(db, scope, "original", "intent"); err != nil {
					t.Fatal(err)
				}
			} else if err := saveCanvasAttemptResult(db, scope, "original",
				CanvasAttemptResult{Status: "processing", Progress: 0}); err != nil {
				t.Fatal(err)
			}
			before, err := getCanvasGraph(db, scope)
			if err != nil {
				t.Fatal(err)
			}
			if err := createCanvasAttempt(db, graphTestAttempt("replacement")); err == nil {
				t.Fatal("active processing attempt was replaced")
			}
			after, err := getCanvasGraph(db, scope)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("rejection changed graph", err)
			}
			if err := saveCanvasAttemptResult(db, scope, "original",
				CanvasAttemptResult{Status: "failed", Progress: 0}); err != nil {
				t.Fatal(err)
			}
			if err := createCanvasAttempt(db, graphTestAttempt("retry")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCanvasGraphDispatchClaimsOnceAndConsumesPreDispatchCancel(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
		t.Fatal(err)
	}
	if err := createCanvasAttempt(db, graphTestAttempt("cancelled")); err != nil {
		t.Fatal(err)
	}
	if err := requestCanvasAttemptCancel(db, scope, "cancelled", "intent"); err != nil {
		t.Fatal(err)
	}
	allowed, err := claimCanvasAttemptDispatch(db, scope, "cancelled", "bill-cancel", "dispatch")
	if err != nil || allowed {
		t.Fatal("cancel intent dispatched", allowed, err)
	}
	snapshot, err := getCanvasAttempt(db, scope, "cancelled")
	if err != nil || snapshot.Attempt.Status != "cancelled" || snapshot.Attempt.DispatchStartedAt != "" ||
		snapshot.Attempt.BillingID != "bill-cancel" {
		t.Fatal(snapshot, err)
	}
	if err := createCanvasAttempt(db, graphTestAttempt("accepted")); err != nil {
		t.Fatal(err)
	}
	allowed, err = claimCanvasAttemptDispatch(db, scope, "accepted", "bill", "dispatch")
	if err != nil || !allowed {
		t.Fatal(allowed, err)
	}
	allowed, err = claimCanvasAttemptDispatch(db, scope, "accepted", "bill", "again")
	if allowed || !errors.Is(err, ErrCanvasAttemptDispatched) {
		t.Fatal("duplicate dispatched", allowed, err)
	}
	if err := requestCanvasAttemptCancel(db, scope, "accepted", "late"); err != nil {
		t.Fatal(err)
	}
	snapshot, err = getCanvasAttempt(db, scope, "accepted")
	if err != nil || snapshot.Attempt.Status != "processing" || snapshot.Attempt.CancelRequestedAt != "late" {
		t.Fatal("late cancel fabricated terminal state", snapshot, err)
	}
	if _, err := claimCanvasAttemptDispatch(db, CanvasGraphScope{"other", scope.ProjectID},
		"accepted", "bill", "foreign"); err == nil {
		t.Fatal("foreign dispatch allowed")
	}
}

func TestCanvasGraphDispatchRejectsSupersededAndDeletedNodes(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"old", "new"} {
		if err := createCanvasAttempt(db, graphTestAttempt(id)); err != nil {
			t.Fatal(err)
		}
	}
	if allowed, err := claimCanvasAttemptDispatch(db, scope, "old", "old-bill", "dispatch"); err != nil || allowed {
		t.Fatal(allowed, err)
	}
	change := graphTestChange(1)
	change.DeleteNodeIDs = []string{"a"}
	if _, err := applyCanvasGraph(db, scope, change); err != nil {
		t.Fatal(err)
	}
	if allowed, err := claimCanvasAttemptDispatch(db, scope, "new", "new-bill", "dispatch"); err != nil || allowed {
		t.Fatal(allowed, err)
	}
}

func TestCanvasGraphRuntimeRevisionTransactions(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	if _, err := applyCanvasGraph(db, scope, graphTestChange(0, "a")); err != nil {
		t.Fatal(err)
	}
	assertRevision := func(want int) {
		t.Helper()
		var state struct{ RuntimeRevision, ContentRevision, ViewRevision int }
		if err := db.Model(&model.CanvasProject{}).Where("user_id = ? AND id = ?", scope.UserID, scope.ProjectID).
			Select("runtime_revision", "content_revision", "view_revision").First(&state).Error; err != nil {
			t.Fatal(err)
		}
		if state.RuntimeRevision != want || state.ContentRevision != 1 || state.ViewRevision != 0 {
			t.Fatalf("unexpected revision domains: %+v, want runtime %d", state, want)
		}
	}
	assertRevision(0)
	if err := createCanvasAttempt(db, graphTestAttempt("task")); err != nil {
		t.Fatal(err)
	}
	assertRevision(1)
	if err := createCanvasAttempt(db, graphTestAttempt("task")); err == nil {
		t.Fatal("duplicate accepted")
	}
	assertRevision(1)
	progress := CanvasAttemptResult{Status: "processing", Progress: 25, UpdatedAt: "updated"}
	if err := saveCanvasAttemptResult(db, scope, "task", progress); err != nil {
		t.Fatal(err)
	}
	assertRevision(2)
	if err := saveCanvasAttemptResult(db, scope, "task", progress); err != nil {
		t.Fatal(err)
	}
	assertRevision(2)
	invalid := graphTestOutput("bad-output")
	invalid.Outputs[0].StorageObjectID = "missing"
	if err := saveCanvasAttemptResult(db, scope, "task", invalid); err == nil {
		t.Fatal("invalid output accepted")
	}
	assertRevision(2)
	if err := saveCanvasAttemptResult(db, scope, "task", graphTestOutput("output")); err != nil {
		t.Fatal(err)
	}
	assertRevision(3)
	if err := saveCanvasAttemptResult(db, scope, "task", graphTestOutput("duplicate-output")); err != nil {
		t.Fatal(err)
	}
	assertRevision(3)
	retry := graphTestAttempt("retry")
	retry.InputObjectIDs = []string{"missing"}
	if err := createCanvasAttempt(db, retry); err == nil {
		t.Fatal("invalid input accepted")
	}
	assertRevision(3)
	graph, err := getCanvasGraph(db, scope)
	if err != nil {
		t.Fatal(err)
	}
	if graph.Nodes[0].CurrentAttemptID != "task" || len(graph.Outputs) != 1 {
		t.Fatal("rollback changed graph")
	}
	if err := requestCanvasAttemptCancel(db, scope, "task", "cancel"); err != nil {
		t.Fatal(err)
	}
	assertRevision(3)
	if err := createCanvasAttempt(db, graphTestAttempt("retry")); err != nil {
		t.Fatal(err)
	}
	assertRevision(4)
	if err := requestCanvasAttemptCancel(db, scope, "retry", "cancel"); err != nil {
		t.Fatal(err)
	}
	assertRevision(5)
	if err := requestCanvasAttemptCancel(db, scope, "retry", "again"); err != nil {
		t.Fatal(err)
	}
	assertRevision(5)
	if err := requestCanvasAttemptCancel(db, CanvasGraphScope{"other", scope.ProjectID}, "retry", "bad"); err == nil {
		t.Fatal("cross-account cancellation accepted")
	}
	assertRevision(5)
	var attempt model.CanvasGenerationAttempt
	if err := db.Where("id = ?", "retry").First(&attempt).Error; err != nil {
		t.Fatal(err)
	}
	if attempt.Status != "queued" || attempt.CancelRequestedAt != "cancel" {
		t.Fatal("cancel intent changed task facts")
	}
}

func TestCanvasGraphAudioRejectsWrongNodeTypeBeforeAcceptance(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	change := graphTestChange(0, "a")
	change.Nodes[0].NodeType = "text"
	if _, err := applyCanvasGraph(db, scope, change); err != nil {
		t.Fatal(err)
	}
	if createCanvasAttempt(db, graphTestAttempt("wrong-kind")) == nil {
		t.Fatal("audio accepted on text node")
	}
	graph, err := getCanvasGraph(db, scope)
	if err != nil {
		t.Fatal(err)
	}
	if graph.Project.RuntimeRevision != 0 || graph.Nodes[0].CurrentAttemptID != "" || len(graph.Attempts) != 0 {
		t.Fatal("rejected attempt changed graph")
	}
}

func TestCanvasGraphImageRequiresImageOrPanoramaNode(t *testing.T) {
	for _, nodeType := range []string{"audio", "text", "video", "image", "panorama"} {
		t.Run(nodeType, func(t *testing.T) {
			db, scope := canvasGraphTestDB(t)
			change := graphTestChange(0, "a")
			change.Nodes[0].NodeType = nodeType
			if _, err := applyCanvasGraph(db, scope, change); err != nil {
				t.Fatal(err)
			}
			attempt := graphTestAttempt("image-attempt")
			attempt.Kind = "image"
			err := createCanvasAttempt(db, attempt)
			allowed := nodeType == "image" || nodeType == "panorama"
			if (err == nil) != allowed {
				t.Fatalf("node=%s accepted=%t error=%v", nodeType, err == nil, err)
			}
			graph, err := getCanvasGraph(db, scope)
			if err != nil {
				t.Fatal(err)
			}
			if !allowed && (graph.Nodes[0].CurrentAttemptID != "" || graph.Project.RuntimeRevision != 0) {
				t.Fatal("rejected image changed graph")
			}
		})
	}
}

func TestCanvasGraphVideoRequiresVideoNode(t *testing.T) {
	for _, nodeType := range []string{"audio", "text", "image", "panorama", "videoCompose", "video"} {
		t.Run(nodeType, func(t *testing.T) {
			db, scope := canvasGraphTestDB(t)
			change := graphTestChange(0, "a")
			change.Nodes[0].NodeType = nodeType
			if _, err := applyCanvasGraph(db, scope, change); err != nil {
				t.Fatal(err)
			}
			before, err := getCanvasGraph(db, scope)
			if err != nil {
				t.Fatal(err)
			}
			attempt := graphTestAttempt("video-attempt")
			attempt.Kind = "video"
			err = createCanvasAttempt(db, attempt)
			if (err == nil) != (nodeType == "video") {
				t.Fatalf("node=%s accepted=%t error=%v", nodeType, err == nil, err)
			}
			after, err := getCanvasGraph(db, scope)
			if err != nil {
				t.Fatal(err)
			}
			if nodeType != "video" && !reflect.DeepEqual(before, after) {
				t.Fatal("rejected video attempt changed graph")
			}
		})
	}
}
