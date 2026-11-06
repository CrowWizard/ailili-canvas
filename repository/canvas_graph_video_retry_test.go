package repository

import (
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasGraphVideoRetryRequiresConfirmedTerminalFailure(t *testing.T) {
	for _, test := range []struct {
		name, status string
		clearPointer bool
		cancelIntent bool
		allowed      bool
	}{
		{name: "queued", status: "queued"},
		{name: "processing", status: "processing"},
		{name: "unconfirmed_without_pointer", status: "processing", clearPointer: true},
		{name: "queued_without_pointer", status: "queued", clearPointer: true},
		{name: "cancel_intent", status: "queued", cancelIntent: true},
		{name: "completed", status: "completed"},
		{name: "failed", status: "failed", allowed: true},
		{name: "cancelled", status: "cancelled", allowed: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			db, scope := canvasGraphTestDB(t)
			change := graphTestChange(0, "a")
			change.Nodes[0].NodeType = "video"
			if _, err := applyCanvasGraph(db, scope, change); err != nil {
				t.Fatal(err)
			}
			original := graphTestAttempt("original")
			original.Kind = "video"
			if err := createCanvasAttempt(db, original); err != nil {
				t.Fatal(err)
			}
			result := CanvasAttemptResult{Status: test.status, StartedAt: "prepared"}
			if test.status == "completed" {
				result = graphTestOutput("result")
			}
			if test.name == "unconfirmed_without_pointer" {
				result.ErrorCode = "VIDEO_RESULT_UNCONFIRMED"
			}
			if err := saveCanvasAttemptResult(db, scope, original.ID, result); err != nil {
				t.Fatal(err)
			}
			if test.clearPointer {
				if err := db.Model(&model.CanvasNode{}).Where("user_id = ? AND project_id = ? AND id = ?",
					scope.UserID, scope.ProjectID, "a").Update("current_attempt_id", "").Error; err != nil {
					t.Fatal(err)
				}
			}
			if test.cancelIntent {
				if err := requestCanvasAttemptCancel(db, scope, original.ID, "intent"); err != nil {
					t.Fatal(err)
				}
			}
			before, err := getCanvasGraph(db, scope)
			if err != nil {
				t.Fatal(err)
			}
			retry := original
			retry.ID = "retry"
			if err := createCanvasAttempt(db, retry); (err == nil) != test.allowed {
				t.Fatalf("retry allowed=%t, want %t: %v", err == nil, test.allowed, err)
			}
			after, err := getCanvasGraph(db, scope)
			if err != nil || !test.allowed && !reflect.DeepEqual(before, after) {
				t.Fatal("rejected retry changed graph", err)
			}
		})
	}
}

func TestCanvasGraphVideoConcurrentSubmissionsAcceptOnlyOne(t *testing.T) {
	db, scope := canvasGraphTestDB(t)
	change := graphTestChange(0, "a")
	change.Nodes[0].NodeType = "video"
	if _, err := applyCanvasGraph(db, scope, change); err != nil {
		t.Fatal(err)
	}
	var accepted atomic.Int32
	var workers sync.WaitGroup
	start := make(chan struct{})
	for i := range 8 {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			<-start
			attempt := graphTestAttempt(fmt.Sprintf("video-%d", i))
			attempt.Kind = "video"
			if createCanvasAttempt(db, attempt) == nil {
				accepted.Add(1)
			}
		}(i)
	}
	close(start)
	workers.Wait()
	graph, err := getCanvasGraph(db, scope)
	if err != nil || accepted.Load() != 1 || len(graph.Attempts) != 1 || graph.Project.RuntimeRevision != 1 {
		t.Fatal("concurrent submissions created duplicate attempts", accepted.Load(), graph.Project.RuntimeRevision, err)
	}
}
