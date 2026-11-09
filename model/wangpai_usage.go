package model

// WangpaiUsageDay 保存王牌 AI /api/v1/usage 的逐日快照；creditsSpent 为上游飞行币，不是平台算力点，且含进行中任务。
type WangpaiUsageDay struct {
	ID           string `json:"id" gorm:"primaryKey"`
	ChannelID    string `json:"channelId" gorm:"uniqueIndex:idx_wangpai_usage_day"`
	Date         string `json:"date" gorm:"uniqueIndex:idx_wangpai_usage_day"`
	Total        int    `json:"total"`
	Done         int    `json:"done"`
	Failed       int    `json:"failed"`
	Processing   int    `json:"processing"`
	CreditsSpent int64  `json:"creditsSpent"`
	SyncedAt     string `json:"syncedAt"`
}
