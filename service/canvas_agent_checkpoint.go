package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hurtener/Harbor/sdk/planner"
)

const canvasAgentCheckpointVersion = 2
const canvasAgentCheckpointLimit = 512 * 1024

type canvasAgentCheckpoint struct {
	Version           int                                    `json:"version"`
	LineageID         string                                 `json:"lineageId,omitempty"`
	Query             string                                 `json:"query,omitempty"`
	Goal              string                                 `json:"goal,omitempty"`
	LastCompletedStep int                                    `json:"lastCompletedStep"`
	CurrentStep       int                                    `json:"currentStep"`
	Trajectory        string                                 `json:"trajectory,omitempty"`
	PendingDecision   string                                 `json:"pendingDecision,omitempty"`
	BlockedReason     string                                 `json:"blockedReason,omitempty"`
	Steps             []canvasAgentCheckpointStep            `json:"steps,omitempty"`
	Actions           map[string]canvasAgentCheckpointAction `json:"actions,omitempty"`
}

type canvasAgentCheckpointStep struct {
	Index   int    `json:"index"`
	Status  string `json:"status"`
	Context string `json:"context,omitempty"`
}

type canvasAgentCheckpointAction struct {
	Name      string          `json:"name"`
	Arguments map[string]any  `json:"arguments"`
	Step      int             `json:"step"`
	Sequence  int             `json:"sequence"`
	Result    AgentToolResult `json:"result,omitempty"`
	Status    string          `json:"status"`
}

func newCanvasAgentCheckpoint(raw string) *canvasAgentCheckpoint {
	checkpoint := &canvasAgentCheckpoint{Version: canvasAgentCheckpointVersion, Actions: map[string]canvasAgentCheckpointAction{}}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), checkpoint)
	}
	if checkpoint.Version == 0 {
		checkpoint.Version = canvasAgentCheckpointVersion
	}
	if checkpoint.Actions == nil {
		checkpoint.Actions = map[string]canvasAgentCheckpointAction{}
	}
	return checkpoint
}

func canvasAgentCheckpointJSON(checkpoint *canvasAgentCheckpoint) string {
	if checkpoint == nil {
		return ""
	}
	raw, err := json.Marshal(checkpoint)
	if err != nil || len(raw) > canvasAgentCheckpointLimit {
		return ""
	}
	return string(raw)
}

func canvasAgentActionKey(lineage string, step, sequence int, action AgentAction) string {
	raw, _ := json.Marshal(struct {
		Lineage   string         `json:"lineage"`
		Step      int            `json:"step"`
		Sequence  int            `json:"sequence"`
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}{lineage, step, sequence, action.Name, action.Arguments})
	sum := sha256.Sum256(raw)
	return "a_" + hex.EncodeToString(sum[:])
}

func recordCanvasAgentPlannerDecision(checkpoint *canvasAgentCheckpoint, rc planner.RunContext, decision planner.Decision) error {
	if checkpoint == nil || decision == nil {
		return nil
	}
	checkpoint.Query = rc.Query
	checkpoint.Goal = rc.Goal
	if checkpoint.CurrentStep <= 0 {
		checkpoint.CurrentStep = 1
		if rc.Trajectory != nil {
			checkpoint.CurrentStep = len(rc.Trajectory.Steps) + 1
		}
	}
	if rc.Trajectory != nil {
		raw, err := rc.Trajectory.Serialize()
		if err != nil {
			return fmt.Errorf("serialize planner trajectory: %w", err)
		}
		checkpoint.Trajectory = string(raw)
	}
	raw, err := json.Marshal(decision)
	if err != nil {
		return fmt.Errorf("serialize planner decision: %w", err)
	}
	checkpoint.PendingDecision = string(raw)
	return nil
}

func canvasAgentCheckpointRecovery(checkpoint *canvasAgentCheckpoint) *CanvasAgentRecovery {
	if checkpoint == nil || checkpoint.Version < 2 || (checkpoint.Trajectory == "" && checkpoint.PendingDecision == "" && len(checkpoint.Actions) == 0) {
		return nil
	}
	if checkpoint.BlockedReason == "" {
		for _, action := range checkpoint.Actions {
			if action.Status == "pending" {
				checkpoint.BlockedReason = "上一次执行的动作结果未知，请先核对后再继续"
				break
			}
		}
	}
	return &CanvasAgentRecovery{CanResume: checkpoint.BlockedReason == "", LastCompletedStep: checkpoint.LastCompletedStep, CurrentStep: checkpoint.CurrentStep, BlockedReason: checkpoint.BlockedReason}
}

func canvasAgentCheckpointContext(checkpoint *canvasAgentCheckpoint) string {
	if checkpoint == nil {
		return ""
	}
	raw, _ := json.Marshal(map[string]any{
		"lineageId":         checkpoint.LineageID,
		"query":             checkpoint.Query,
		"goal":              checkpoint.Goal,
		"trajectory":        checkpoint.Trajectory,
		"pendingDecision":   checkpoint.PendingDecision,
		"actions":           checkpoint.Actions,
		"lastCompletedStep": checkpoint.LastCompletedStep,
		"currentStep":       checkpoint.CurrentStep,
		"blockedReason":     checkpoint.BlockedReason,
	})
	if len(raw) > 120*1024 {
		raw = raw[:120*1024]
	}
	return fmt.Sprintf("恢复检查点仅作为历史证据。已完成步骤：%d；当前步骤：%d。不要重复执行已完成动作；待核对动作不可重发。\n%s", checkpoint.LastCompletedStep, checkpoint.CurrentStep, string(raw))
}

type canvasAgentCheckpointPlanner struct {
	inner      planner.Planner
	checkpoint *canvasAgentCheckpoint
	persist    func(context.Context) error
}

func (p canvasAgentCheckpointPlanner) Next(ctx context.Context, rc planner.RunContext) (planner.Decision, error) {
	decision, err := p.inner.Next(ctx, rc)
	if err != nil || decision == nil {
		return decision, err
	}
	if err := recordCanvasAgentPlannerDecision(p.checkpoint, rc, decision); err != nil {
		return nil, err
	}
	if p.persist != nil {
		if err := p.persist(ctx); err != nil {
			return nil, err
		}
	}
	return decision, nil
}

type canvasAgentCheckpointRequestPlanner struct{ canvasAgentCheckpointPlanner }

func (canvasAgentCheckpointRequestPlanner) PreparesRequestContext() {}
