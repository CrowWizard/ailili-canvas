package model

type VideoTask struct {
	ID                  string   `json:"id" gorm:"primaryKey"`
	UserID              string   `json:"userId" gorm:"index"`
	UserDisplayName     string   `json:"userDisplayName"`
	Model               string   `json:"model" gorm:"index"`
	UpstreamModel       string   `json:"-"`
	ChannelID           string   `json:"channelId" gorm:"index"`
	UserChannelID       string   `json:"userChannelId" gorm:"index"`
	ChannelName         string   `json:"channelName"`
	Source              string   `json:"source" gorm:"index"`
	SourceID            string   `json:"source_id" gorm:"index"`
	UpstreamTaskID      string   `json:"upstreamTaskId" gorm:"index"`
	UpstreamVideoID     string   `json:"upstreamVideoId" gorm:"index"`
	Status              string   `json:"status" gorm:"index:idx_video_tasks_status_created_at,priority:1"`
	ProviderStatus      string   `json:"-"`
	Progress            int      `json:"progress"`
	Seconds             string   `json:"seconds"`
	Size                string   `json:"size"`
	VideoURL            string   `json:"videoUrl" gorm:"type:text"`
	StorageKey          string   `json:"storageKey"`
	MediaExpiredAt      string   `json:"mediaExpiredAt"`
	Error               string   `json:"error" gorm:"type:text"`
	ErrorDetail         string   `json:"errorDetail" gorm:"type:text"`
	RequestBody         string   `json:"requestBody" gorm:"type:text"`
	RequestPayload      []byte   `json:"-"`
	RequestContentType  string   `json:"-"`
	VideoCapabilityJSON string   `json:"-" gorm:"type:text"`
	InputObjectIDs      []string `json:"-" gorm:"serializer:json;type:text"`
	DispatchStartedAt   string   `json:"-"`
	ResponseBody        string   `json:"responseBody" gorm:"type:text"`
	LastResponse        string   `json:"lastResponse" gorm:"type:text"`
	RecoveryOnly        bool     `json:"-" gorm:"not null;default:false"`
	BillingID           string   `json:"billingId" gorm:"index"`
	BillingUsageJSON    string   `json:"-" gorm:"type:text"`
	Credits             int      `json:"credits"`
	CreatedAt           string   `json:"createdAt" gorm:"index;index:idx_video_tasks_status_created_at,priority:2"`
	UpdatedAt           string   `json:"updatedAt" gorm:"index"`
	StartedAt           string   `json:"startedAt"`
	CompletedAt         string   `json:"completedAt"`
	LastPolledAt        string   `json:"lastPolledAt" gorm:"index"`
}
