package model

import "gorm.io/datatypes"

// UserConfig 用户配置和同步数据。
type UserConfig struct {
	UserID            string         `json:"userId" gorm:"primaryKey"`
	ModelConfig       string         `json:"modelConfig" gorm:"type:text"`
	GenerationOptions datatypes.JSON `json:"generationOptions" gorm:"type:jsonb"`
	ActiveChannelID   string         `json:"activeChannelId" gorm:"type:text"`
	ImageChannelID    string         `json:"imageChannelId" gorm:"type:text"`
	VideoChannelID    string         `json:"videoChannelId" gorm:"type:text"`
	TextChannelID     string         `json:"textChannelId" gorm:"type:text"`
	AudioChannelID    string         `json:"audioChannelId" gorm:"type:text"`
	StorageProvider   string         `json:"storageProvider" gorm:"type:text"`
	ImageHistory      string         `json:"imageHistory" gorm:"type:text"`
	AssetData         string         `json:"assetData" gorm:"type:text"`
	CreatedAt         string         `json:"createdAt"`
	UpdatedAt         string         `json:"updatedAt"`
}
