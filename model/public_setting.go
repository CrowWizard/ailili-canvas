package model

type PublicConfig struct {
	ID                      int `gorm:"primaryKey;check:public_config_singleton,id = 1"`
	DefaultModel            string
	DefaultImageModel       string
	DefaultVideoModel       string
	DefaultTextModel        string
	DefaultAudioModel       string
	SystemPrompt            string
	ImageSystemPrompt       string
	VideoSystemPrompt       string
	TextSystemPrompt        string
	WorkflowSystemPrompt    string
	WorkflowAgentPrompt     string
	AllowCustomChannel      *bool
	AllowUserRemoteChannel  *bool
	AllowRegister           *bool
	StorageMode             string
	AllowUserProvider       bool
	AllowUserGlobalProvider bool
	VideoReferenceInputMode string
	CreatedAt               string
	UpdatedAt               string
}

type PublicModelOption struct {
	Model    string `gorm:"primaryKey"`
	Position int
}

type ModelPrice struct {
	Model              string `gorm:"primaryKey"`
	Type               AIModelType
	Position           int
	ReserveCredits     int
	UsageSource        string
	InputCredits       int64
	OutputCredits      int64
	CachedInputCredits int64
	AudioCredits       int
	ImageUnit          string
	VideoUnit          string
	VideoTokenField    string
}

type ImagePriceTier struct {
	Model    string `gorm:"primaryKey"`
	Size     string `gorm:"primaryKey"`
	Quality  string `gorm:"primaryKey"`
	Credits  int
	Position int
}

type VideoPriceTier struct {
	Model    string `gorm:"primaryKey"`
	Size     string `gorm:"primaryKey"`
	Audio    string `gorm:"primaryKey"`
	RefVideo string `gorm:"primaryKey;default:any"`
	Credits  int
	Position int
}
