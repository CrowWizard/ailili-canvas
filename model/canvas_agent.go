package model

// CanvasAssistantSession is the durable display projection for one canvas Agent conversation.
// Protocol messages and credentials are intentionally absent; messages are UI-safe JSON only.
type CanvasAssistantSession struct {
	ID             string `json:"id" gorm:"primaryKey"`
	UserID         string `json:"userId" gorm:"index:idx_canvas_agent_session_owner_project,priority:1"`
	GuestTokenHash string `json:"-" gorm:"index"`
	ProjectID      string `json:"projectId" gorm:"index:idx_canvas_agent_session_owner_project,priority:2"`
	Local          bool   `json:"local"`
	Title          string `json:"title"`
	Messages       string `json:"messages" gorm:"type:text"`
	ActiveSkillIDs string `json:"activeSkillIds" gorm:"type:text"`
	AgentState     string `json:"agentState" gorm:"type:text"`
	ActiveRunID    string `json:"activeRunId,omitempty"`
	LastRunID      string `json:"lastRunId,omitempty"`
	CreatedAt      string `json:"createdAt"`
	UpdatedAt      string `json:"updatedAt" gorm:"index"`
	ExpiresAt      string `json:"expiresAt,omitempty" gorm:"index"`
}

// CanvasAgentRun is the durable business projection of an execution.
type CanvasAgentRun struct {
	ID              string `json:"id" gorm:"primaryKey"`
	SessionID       string `json:"sessionId" gorm:"index"`
	UserID          string `json:"userId" gorm:"index"`
	GuestTokenHash  string `json:"-" gorm:"index"`
	ProjectID       string `json:"projectId" gorm:"index"`
	Status          string `json:"status" gorm:"index"`
	Prompt          string `json:"-" gorm:"type:text"`
	Text            string `json:"text" gorm:"type:text"`
	Blocks          string `json:"-" gorm:"type:text"`
	Plan            string `json:"-" gorm:"type:text"`
	ReasoningText   string `json:"-" gorm:"type:text"`
	Activity        string `json:"activity,omitempty"`
	Error           string `json:"error,omitempty" gorm:"type:text"`
	Checkpoint      string `json:"-" gorm:"type:text"`
	Project         string `json:"project,omitempty" gorm:"type:text"`
	State           string `json:"state,omitempty" gorm:"type:text"`
	Approval        string `json:"approval,omitempty" gorm:"type:text"`
	EventID         int64  `json:"eventId"`
	CancelRequested bool   `json:"-"`
	CreatedAt       string `json:"createdAt"`
	UpdatedAt       string `json:"updatedAt" gorm:"index"`
}

// CanvasAgentEvent is an append-only SSE event record. Data is already redacted projection JSON.
type CanvasAgentEvent struct {
	RunID     string `json:"runId" gorm:"primaryKey;index:idx_canvas_agent_event_run_id,priority:1"`
	ID        int64  `json:"id" gorm:"primaryKey;index:idx_canvas_agent_event_run_id,priority:2"`
	Kind      string `json:"kind"`
	Data      string `json:"data" gorm:"type:text"`
	CreatedAt string `json:"createdAt"`
}

// CanvasAgentGuest is a hash-only short-lived bearer identity for local workspaces.
type CanvasAgentGuest struct {
	TokenHash string `json:"-" gorm:"primaryKey"`
	ExpiresAt string `json:"expiresAt" gorm:"index"`
	CreatedAt string `json:"createdAt"`
}

// CanvasAgentWorkspace isolates the expiring server projection of a local canvas.
type CanvasAgentWorkspace struct {
	Scope     string `gorm:"primaryKey"`
	ProjectID string `gorm:"primaryKey"`
	Project   string `gorm:"type:text"`
	Revision  int
	ExpiresAt string `gorm:"index"`
	UpdatedAt string
}
