package model

import "encoding/json"

type SettingKey string

const (
	SettingKeyPrivate SettingKey = "private"

	StorageProviderTypeS3     = "s3"
	StorageProviderTypeWebDAV = "webdav"
)

// ModelChannel 模型渠道配置。
type ModelChannel struct {
	ID            string               `json:"id"`
	Protocol      string               `json:"protocol"`
	Name          string               `json:"name"`
	BaseURL       string               `json:"baseUrl"`
	APIKey        string               `json:"apiKey"`
	Models        []string             `json:"models"`
	ModelAliases  map[string]string    `json:"modelAliases,omitempty"`
	Weight        int                  `json:"weight"`
	Timeout       int                  `json:"timeout"`
	Enabled       bool                 `json:"enabled"`
	Remark        string               `json:"remark"`
	TextAPIMode   string               `json:"textApiMode,omitempty"`
	UpstreamUsage UpstreamUsageSetting `json:"upstreamUsage,omitempty"`
}

// PlatformModels returns exposed names in upstream order.
func (c ModelChannel) PlatformModels() []string {
	models := make([]string, 0, len(c.Models))
	for _, upstream := range c.Models {
		platform := upstream
		if alias, ok := c.ModelAliases[upstream]; ok {
			platform = alias
		}
		models = append(models, platform)
	}
	return models
}

// UpstreamModel resolves exposed names only; callers must first match PlatformModels.
func (c ModelChannel) UpstreamModel(platform string) string {
	for _, upstream := range c.Models {
		name := upstream
		if alias, ok := c.ModelAliases[upstream]; ok {
			name = alias
		}
		if name == platform {
			return upstream
		}
	}
	return platform
}

type UpstreamUsageSetting struct {
	Enabled        bool  `json:"enabled"`
	DailyThreshold int64 `json:"dailyThreshold"`
	PageSize       int   `json:"pageSize"`
	OverlapMinutes int   `json:"overlapMinutes,omitempty"`
}

// ModelCost 保存模型的计量规则，未配置的模型不可发起共享渠道调用。
type ModelCost struct {
	Model          string             `json:"model"`
	Type           AIModelType        `json:"type"`
	UsageSource    string             `json:"usageSource,omitempty"`
	ReserveCredits int                `json:"reserveCredits"`
	Text           *TextModelPrice    `json:"text,omitempty"`
	Image          *ImageModelPrice   `json:"image,omitempty"`
	Video          *VideoModelPrice   `json:"video,omitempty"`
	Audio          *RequestModelPrice `json:"audio,omitempty"`
}

// PublicModelChannelSetting 公开模型渠道配置。
type PublicModelChannelSetting struct {
	AvailableModels        []string                 `json:"availableModels"`
	ModelCosts             []ModelCost              `json:"modelCosts"`
	Channels               []PublicModelChannelInfo `json:"channels"`
	DefaultModel           string                   `json:"defaultModel"`
	DefaultImageModel      string                   `json:"defaultImageModel"`
	DefaultVideoModel      string                   `json:"defaultVideoModel"`
	DefaultAudioModel      string                   `json:"defaultAudioModel"`
	DefaultTextModel       string                   `json:"defaultTextModel"`
	SystemPrompt           string                   `json:"systemPrompt"`
	SystemPrompts          SystemPromptSetting      `json:"systemPrompts"`
	AllowCustomChannel     *bool                    `json:"allowCustomChannel"`
	AllowUserRemoteChannel *bool                    `json:"allowUserRemoteChannel"`
}

type SystemPromptSetting struct {
	Image         string `json:"image"`
	Video         string `json:"video"`
	Text          string `json:"text"`
	Workflow      string `json:"workflow"`
	WorkflowAgent string `json:"workflowAgent"`
}

type PublicModelChannelInfo struct {
	ID          string   `json:"id"`
	Protocol    string   `json:"protocol"`
	Name        string   `json:"name"`
	BaseURL     string   `json:"baseUrl"`
	Models      []string `json:"models"`
	Weight      int      `json:"weight"`
	Timeout     int      `json:"timeout"`
	Enabled     bool     `json:"enabled"`
	Remark      string   `json:"remark"`
	TextAPIMode string   `json:"textApiMode,omitempty"`
}

// PublicSetting 公开配置。
type PublicSetting struct {
	ModelChannel PublicModelChannelSetting `json:"modelChannel"`
	Auth         PublicAuthSetting         `json:"auth"`
	Storage      PublicStorageSetting      `json:"storage"`
}

type PublicStorageSetting struct {
	Mode                    string `json:"mode"`
	AllowUserProvider       bool   `json:"allowUserProvider"`
	AllowUserGlobalProvider bool   `json:"allowUserGlobalProvider"`
	VideoReferenceInputMode string `json:"videoReferenceInputMode"`
}

type PublicAuthSetting struct {
	AllowRegister *bool `json:"allowRegister"`
}

// PrivateSetting 私有配置。
type PrivateSetting struct {
	Channels    []ModelChannel     `json:"channels"`
	UsageReport UsageReportSetting `json:"usageReport"`
	PromptSync  PromptSyncSetting  `json:"promptSync"`
	AILog       AILogSetting       `json:"aiLog"`

	Storage PrivateStorageSetting `json:"storage"`
}

type UsageReportSetting struct {
	Enabled                bool   `json:"enabled"`
	DailyEnabled           *bool  `json:"dailyEnabled,omitempty"`
	ThresholdAlertsEnabled *bool  `json:"thresholdAlertsEnabled,omitempty"`
	WebhookURL             string `json:"webhookUrl"`
	DailyCron              string `json:"dailyCron"`
	SyncCron               string `json:"syncCron"`
	OverlapMinutes         int    `json:"overlapMinutes,omitempty"`
}

type AILogSetting struct {
	LocalDirectReportEnabled *bool               `json:"localDirectReportEnabled"`
	Cleanup                  AILogCleanupSetting `json:"cleanup"`
}

type AILogCleanupSetting struct {
	Enabled       *bool  `json:"enabled"`
	RetentionDays int    `json:"retentionDays"`
	Cron          string `json:"cron"`
}

type PrivateStorageSetting struct {
	Mode                    string                      `json:"mode"`
	AllowUserProvider       bool                        `json:"allowUserProvider"`
	AllowUserGlobalProvider bool                        `json:"allowUserGlobalProvider"`
	Providers               []StorageProvider           `json:"providers"`
	RoundRobinCursor        int                         `json:"roundRobinCursor"`
	CapacityCheck           StorageCapacityCheckSetting `json:"capacityCheck"`
	CapacityLimitBytes      int64                       `json:"capacityLimitBytes"`
}

type StorageProvider struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Type              string `json:"type"`
	Endpoint          string `json:"endpoint"`
	Region            string `json:"region"`
	Bucket            string `json:"bucket"`
	AccessKeyID       string `json:"accessKeyId"`
	SecretAccessKey   string `json:"secretAccessKey"`
	PublicBaseURL     string `json:"publicBaseUrl"`
	PathPrefix        string `json:"pathPrefix"`
	UsePathStyle      bool   `json:"-"`
	Username          string `json:"username"`
	Password          string `json:"password"`
	Weight            int    `json:"weight"`
	Enabled           bool   `json:"enabled"`
	OwnerUserID       string `json:"ownerUserId"`
	CapacityBytes     int64  `json:"capacityBytes"`
	CapacityCheckedAt string `json:"capacityCheckedAt"`
	CapacityExceeded  bool   `json:"capacityExceeded"`
}

type StorageCapacityCheckSetting struct {
	Enabled *bool  `json:"enabled"`
	Cron    string `json:"cron"`
}

// PromptSyncSetting 提示词定时同步配置。
type PromptSyncSetting struct {
	Enabled *bool  `json:"enabled"`
	Cron    string `json:"cron"`
}

// Setting 系统配置。
type Setting struct {
	Key       SettingKey      `json:"key" gorm:"primaryKey"`
	Value     json.RawMessage `json:"value" gorm:"serializer:json"`
	CreatedAt string          `json:"createdAt"`
	UpdatedAt string          `json:"updatedAt"`
}

// Settings 系统公开和私有配置。
type Settings struct {
	Public  PublicSetting  `json:"public"`
	Private PrivateSetting `json:"private"`
}
