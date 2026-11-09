package model

type AIModelType string

const (
	AIModelTypeText  AIModelType = "text"
	AIModelTypeImage AIModelType = "image"
	AIModelTypeVideo AIModelType = "video"
	AIModelTypeAudio AIModelType = "audio"
)

type AIModel struct {
	ID                  string      `json:"id" gorm:"primaryKey"`
	ModelID             string      `json:"modelId" gorm:"uniqueIndex;not null"`
	DisplayName         string      `json:"displayName"`
	ModelType           AIModelType `json:"modelType" gorm:"index;not null"`
	Provider            string      `json:"provider"`
	Enabled             bool        `json:"enabled"`
	SortOrder           int         `json:"sortOrder"`
	Capabilities        string      `json:"capabilities" gorm:"type:jsonb"`
	ContextWindowTokens int         `json:"contextWindowTokens" gorm:"not null;default:32768"`
	VIPOnly             bool        `json:"vipOnly" gorm:"not null;default:false"`

	IsDefaultText bool   `json:"isDefaultText,omitempty" gorm:"column:is_default_text;->"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

type UserAIModel struct {
	ID             string `json:"id" gorm:"primaryKey"`
	UserID         string `json:"userId" gorm:"uniqueIndex:idx_user_ai_model;not null"`
	AIModelID      string `json:"aiModelId" gorm:"uniqueIndex:idx_user_ai_model;not null"`
	IsDefaultText  bool   `json:"isDefaultText"`
	IsDefaultImage bool   `json:"isDefaultImage"`
	IsDefaultVideo bool   `json:"isDefaultVideo"`
	IsDefaultAudio bool   `json:"isDefaultAudio"`

	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}
