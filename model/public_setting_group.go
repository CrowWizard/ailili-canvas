package model

type PublicSettingsGroup string

const (
	PublicSettingsModels  PublicSettingsGroup = "models"
	PublicSettingsPricing PublicSettingsGroup = "pricing"
	PublicSettingsPrompts PublicSettingsGroup = "prompts"
	PublicSettingsAccess  PublicSettingsGroup = "access"
)

type PublicModelDefaults struct {
	AvailableModels   []string `json:"availableModels"`
	DefaultModel      string   `json:"defaultModel"`
	DefaultImageModel string   `json:"defaultImageModel"`
	DefaultVideoModel string   `json:"defaultVideoModel"`
	DefaultTextModel  string   `json:"defaultTextModel"`
	DefaultAudioModel string   `json:"defaultAudioModel"`
}

type PublicAccessSettings struct {
	AllowRegister      *bool `json:"allowRegister"`
	AllowCustomChannel *bool `json:"allowCustomChannel"`
}
