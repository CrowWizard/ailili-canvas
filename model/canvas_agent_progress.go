package model

// CanvasAgentBlock is a credential-free display record, never model protocol history.
type CanvasAgentBlock struct {
	ID      string                    `json:"id"`
	RunID   string                    `json:"runId"`
	Order   int                       `json:"order"`
	Kind    string                    `json:"kind"`
	Status  string                    `json:"status"`
	Text    string                    `json:"text,omitempty"`
	Title   string                    `json:"title,omitempty"`
	Tool    string                    `json:"tool,omitempty"`
	NodeIDs []string                  `json:"nodeIds,omitempty"`
	TaskIDs []string                  `json:"taskIds,omitempty"`
	Details string                    `json:"details,omitempty"`
	Media   *CanvasAgentMediaProgress `json:"media,omitempty"`
}

type CanvasAgentMediaProgress struct {
	Total     int `json:"total"`
	Completed int `json:"completed"`
	Failed    int `json:"failed"`
	Pending   int `json:"pending"`
}

type CanvasAgentPlanItem struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Status  string   `json:"status"`
	NodeIDs []string `json:"nodeIds,omitempty"`
	TaskIDs []string `json:"taskIds,omitempty"`
}
