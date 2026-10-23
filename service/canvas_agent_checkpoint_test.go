package service

import (
	"context"
	"testing"

	"github.com/hurtener/Harbor/sdk/planner"
)

func TestCanvasAgentActionKeyIncludesStepAndSequence(t *testing.T) {
	action := AgentAction{Name: "get_canvas_summary", Arguments: map[string]any{"scope": "current"}}
	first := canvasAgentActionKey("lineage", 1, 0, action)
	secondStep := canvasAgentActionKey("lineage", 2, 0, action)
	secondSequence := canvasAgentActionKey("lineage", 1, 1, action)
	if first == secondStep || first == secondSequence || secondStep == secondSequence {
		t.Fatal("action identity must include lineage, step, and sequence")
	}
}

func TestCanvasAgentCheckpointRecoveryBlocksPendingAction(t *testing.T) {
	checkpoint := newCanvasAgentCheckpoint("")
	checkpoint.Actions["pending"] = canvasAgentCheckpointAction{Status: "pending", Step: 3, Sequence: 0}
	recovery := canvasAgentCheckpointRecovery(checkpoint)
	if recovery == nil || recovery.CanResume || recovery.BlockedReason == "" {
		t.Fatalf("pending action was not blocked: %+v", recovery)
	}
}

func TestCanvasAgentCheckpointPlannerPersistsDecision(t *testing.T) {
	checkpoint := newCanvasAgentCheckpoint("")
	plannerStep := canvasAgentCheckpointPlanner{inner: plannerStub{decision: planner.Finish{Reason: planner.FinishGoal}}, checkpoint: checkpoint}
	decision, err := plannerStep.Next(t.Context(), planner.RunContext{Query: "q", Goal: "g", Trajectory: &planner.Trajectory{}})
	if err != nil || decision == nil || checkpoint.PendingDecision == "" || checkpoint.CurrentStep != 1 {
		t.Fatalf("planner decision was not checkpointed: decision=%T err=%v checkpoint=%+v", decision, err, checkpoint)
	}
}

type plannerStub struct{ decision planner.Decision }

func (p plannerStub) Next(_ context.Context, _ planner.RunContext) (planner.Decision, error) {
	return p.decision, nil
}
