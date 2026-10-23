package service

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/CrowWizard/canvas/model"
)

type AgentAction struct {
	ID        string         `json:"id,omitempty"`
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

type AgentToolResult = map[string]any

// AgentExecution contains only this run's business state. Credentials live in Config
// for the run lifetime and must never be persisted or projected to events.
type AgentExecution struct {
	Mu                sync.Mutex
	User              model.AuthUser
	SessionID         string
	RunID             string
	Local             bool
	Project           map[string]any
	Config            map[string]any
	SelectedNodeIDs   []string
	State             map[string]any
	Plan              []model.CanvasAgentPlanItem
	Skills            map[string]model.AgentSkill
	Checkpoint        *canvasAgentCheckpoint
	PersistCheckpoint func(context.Context) error
	Persist           func(context.Context, map[string]any, map[string]any) error
	PersistMedia      func(context.Context, []map[string]any) (map[string]any, error)
	Emit              func(string, any)
	Approve           func(context.Context, AgentAction) error
	Progress          func(stage string, action AgentAction, result AgentToolResult, err error)
	ReadResult        func(context.Context, string, int) (AgentToolResult, error)
}

type AgentRunRequest struct {
	Prompt          string           `json:"prompt"`
	Project         json.RawMessage  `json:"project"`
	Local           bool             `json:"local"`
	SelectedNodeIDs []string         `json:"selectedNodeIds"`
	SkillIDs        []string         `json:"skillIds"`
	References      []map[string]any `json:"references"`
	Config          map[string]any   `json:"config"`
	AgentConfig     map[string]any   `json:"agentConfig"`
	ResumeRunID     string           `json:"resumeRunId,omitempty"`
	recovery        *canvasAgentCheckpoint
}

type AgentEvent struct {
	ID   int64           `json:"id"`
	Kind string          `json:"kind"`
	Data json.RawMessage `json:"data"`
}
