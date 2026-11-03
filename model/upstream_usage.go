package model

type UpstreamUsageLog struct {
	ID            string `json:"id" gorm:"primaryKey"`
	ChannelID     string `json:"channelId" gorm:"uniqueIndex:idx_upstream_channel_log;index"`
	ChannelName   string `json:"channelName"`
	UpstreamLogID int64  `json:"upstreamLogId" gorm:"uniqueIndex:idx_upstream_channel_log"`
	Type          int    `json:"type"`
	Content       string `json:"content"`
	ModelName     string `json:"modelName" gorm:"index"`
	Quota         int64  `json:"quota"`
	CreatedAt     int64  `json:"createdAt" gorm:"index"`
	SyncedAt      string `json:"syncedAt"`
}

type UpstreamUsageSyncState struct {
	ChannelID   string `json:"channelId" gorm:"primaryKey"`
	LastSuccess int64  `json:"lastSuccess"`
	LastError   string `json:"lastError" gorm:"type:text"`
	UpdatedAt   string `json:"updatedAt"`
}

type UsageReportDelivery struct {
	ID        string `json:"id" gorm:"primaryKey"`
	Kind      string `json:"kind" gorm:"uniqueIndex:idx_usage_report_delivery"`
	Period    string `json:"period" gorm:"uniqueIndex:idx_usage_report_delivery"`
	ChannelID string `json:"channelId" gorm:"uniqueIndex:idx_usage_report_delivery"`
	ClaimedAt string `json:"claimedAt"`
	SentAt    string `json:"sentAt"`
	LastError string `json:"lastError" gorm:"type:text"`
}

type UpstreamUsageSummary struct {
	Logs   []UpstreamUsageLog       `json:"logs"`
	States []UpstreamUsageSyncState `json:"states"`
}
