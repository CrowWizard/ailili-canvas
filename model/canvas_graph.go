package model

// CanvasNode 的内容和布局由用户编辑，运行事实只从当前尝试读取。
type CanvasNode struct {
	UserID           string  `json:"-" gorm:"primaryKey"`
	ProjectID        string  `json:"projectId" gorm:"primaryKey;index:idx_canvas_nodes_project_live,priority:1"`
	ID               string  `json:"id" gorm:"primaryKey"`
	NodeType         string  `json:"nodeType"`
	Title            string  `json:"title"`
	ContentJSON      string  `json:"contentJson" gorm:"type:text"`
	PositionX        float64 `json:"positionX"`
	PositionY        float64 `json:"positionY"`
	Width            float64 `json:"width"`
	Height           float64 `json:"height"`
	LayoutJSON       string  `json:"layoutJson" gorm:"type:text"`
	Ordinal          int     `json:"ordinal"`
	CurrentAttemptID string  `json:"currentAttemptId" gorm:"index"`
	Revision         int     `json:"revision" gorm:"not null;default:1"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt" gorm:"index:idx_canvas_nodes_project_live,priority:3"`
	DeletedAt        string  `json:"deletedAt" gorm:"not null;default:'';index:idx_canvas_nodes_project_live,priority:2"`
}

type CanvasEdge struct {
	UserID     string `json:"-" gorm:"primaryKey"`
	ProjectID  string `json:"projectId" gorm:"primaryKey;index"`
	ID         string `json:"id" gorm:"primaryKey"`
	FromNodeID string `json:"fromNodeId" gorm:"index"`
	ToNodeID   string `json:"toNodeId" gorm:"index"`
	EdgeType   string `json:"edgeType"`
	ConfigJSON string `json:"configJson" gorm:"type:text"`
	Ordinal    int    `json:"ordinal"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
	DeletedAt  string `json:"deletedAt" gorm:"not null;default:'';index"`
}

type CanvasProjectView struct {
	UserID              string   `json:"-" gorm:"primaryKey"`
	ProjectID           string   `json:"projectId" gorm:"primaryKey"`
	ViewportJSON        string   `json:"viewportJson" gorm:"type:text"`
	SidePanelJSON       string   `json:"sidePanelJson" gorm:"type:text"`
	AgentPanelJSON      string   `json:"agentPanelJson" gorm:"type:text"`
	BackgroundMode      string   `json:"backgroundMode"`
	ShowImageInfo       bool     `json:"showImageInfo"`
	ActiveChatID        string   `json:"activeChatId"`
	AssistantDraft      string   `json:"assistantDraft" gorm:"type:text"`
	PendingAgentRequest string   `json:"pendingAgentRequest" gorm:"type:text"`
	StorageObjectIDs    []string `json:"-" gorm:"-"`
	Revision            int      `json:"revision" gorm:"not null;default:1"`
	UpdatedAt           string   `json:"updatedAt"`
}

type CanvasGenerationAttempt struct {
	ID                   string   `json:"id" gorm:"primaryKey"`
	UserID               string   `json:"-" gorm:"index:idx_canvas_attempts_user_status,priority:1"`
	ProjectID            string   `json:"projectId" gorm:"index:idx_canvas_attempts_node,priority:1"`
	NodeID               string   `json:"nodeId" gorm:"index:idx_canvas_attempts_node,priority:2"`
	Kind                 string   `json:"kind" gorm:"index:idx_canvas_attempts_provider,priority:2"`
	ChannelID            string   `json:"-"`
	UpstreamModel        string   `json:"-"`
	ProviderTaskID       string   `json:"providerTaskId" gorm:"index:idx_canvas_attempts_provider,priority:1"`
	ProviderStatus       string   `json:"providerStatus"`
	Status               string   `json:"status" gorm:"index:idx_canvas_attempts_user_status,priority:2"`
	Progress             int      `json:"progress"`
	RequestJSON          string   `json:"-" gorm:"type:text"`
	VideoCapabilityJSON  string   `json:"-" gorm:"type:text"`
	InputObjectIDs       []string `json:"-" gorm:"serializer:json;type:text"`
	ProviderResponseJSON string   `json:"-" gorm:"type:text"`
	ErrorCode            string   `json:"errorCode"`
	ErrorMessage         string   `json:"errorMessage" gorm:"type:text"`
	BillingID            string   `json:"billingId" gorm:"index"`
	CreatedAt            string   `json:"createdAt" gorm:"index:idx_canvas_attempts_node,priority:3;index:idx_canvas_attempts_user_status,priority:3"`
	StartedAt            string   `json:"startedAt"`
	CompletedAt          string   `json:"completedAt"`
	UpdatedAt            string   `json:"updatedAt"`
	SupersededByID       string   `json:"supersededById"`
	CancelRequestedAt    string   `json:"cancelRequestedAt"`
	DispatchStartedAt    string   `json:"-"`
}

type CanvasGenerationOutput struct {
	ID              string `json:"id" gorm:"primaryKey"`
	AttemptID       string `json:"attemptId" gorm:"uniqueIndex:idx_canvas_outputs_slot,priority:1;index"`
	NodeID          string `json:"nodeId" gorm:"index"`
	Role            string `json:"role" gorm:"uniqueIndex:idx_canvas_outputs_slot,priority:2"`
	Ordinal         int    `json:"ordinal" gorm:"uniqueIndex:idx_canvas_outputs_slot,priority:3"`
	StorageObjectID string `json:"storageObjectId" gorm:"index"`
	InlineValue     string `json:"inlineValue,omitempty" gorm:"type:text"`
	MimeType        string `json:"mimeType"`
	Bytes           int64  `json:"bytes"`
	Width           int    `json:"width"`
	Height          int    `json:"height"`
	DurationMs      int64  `json:"durationMs"`
	MetadataJSON    string `json:"metadataJson" gorm:"type:text"`
	CreatedAt       string `json:"createdAt"`
}

type CanvasRevision struct {
	ID         string `json:"id" gorm:"primaryKey"`
	UserID     string `json:"-" gorm:"uniqueIndex:idx_canvas_revision_number,priority:1"`
	ProjectID  string `json:"projectId" gorm:"uniqueIndex:idx_canvas_revision_number,priority:2"`
	Revision   int    `json:"revision" gorm:"uniqueIndex:idx_canvas_revision_number,priority:3"`
	ConfigJSON string `json:"configJson" gorm:"type:text"`
	ChangeType string `json:"changeType"`
	CreatedBy  string `json:"createdBy"`
	CreatedAt  string `json:"createdAt"`
}

// 版本内容不包含当前尝试指针、进度、错误或任务输出。
type CanvasRevisionNode struct {
	RevisionID  string  `json:"revisionId" gorm:"primaryKey"`
	NodeID      string  `json:"nodeId" gorm:"primaryKey"`
	NodeType    string  `json:"nodeType"`
	Title       string  `json:"title"`
	ContentJSON string  `json:"contentJson" gorm:"type:text"`
	PositionX   float64 `json:"positionX"`
	PositionY   float64 `json:"positionY"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
	LayoutJSON  string  `json:"layoutJson" gorm:"type:text"`
	Ordinal     int     `json:"ordinal"`
}

type CanvasRevisionEdge struct {
	RevisionID string `json:"revisionId" gorm:"primaryKey"`
	EdgeID     string `json:"edgeId" gorm:"primaryKey"`
	FromNodeID string `json:"fromNodeId"`
	ToNodeID   string `json:"toNodeId"`
	EdgeType   string `json:"edgeType"`
	ConfigJSON string `json:"configJson" gorm:"type:text"`
	Ordinal    int    `json:"ordinal"`
}
