package model

// Token 单价均为每百万 Token 的算力点，余额和最终账单使用整数点。
type TextModelPrice struct {
	InputCredits       int64 `json:"inputCredits"`
	OutputCredits      int64 `json:"outputCredits"`
	CachedInputCredits int64 `json:"cachedInputCredits"`
}

type RequestModelPrice struct {
	Credits int `json:"credits"`
}

type ImageModelPrice struct {
	Unit  string           `json:"unit,omitempty"`
	Rules []ImagePriceRule `json:"rules"`
}

type ImagePriceRule struct {
	Size    string `json:"size"`
	Quality string `json:"quality"`
	Credits int    `json:"credits"`
}

type VideoModelPrice struct {
	Unit       string           `json:"unit"`       // second、request、token
	TokenField string           `json:"tokenField"` // output、total；仅 token 单位使用
	Rules      []VideoPriceRule `json:"rules"`
}

type VideoPriceRule struct {
	Size     string `json:"size"`
	Audio    string `json:"audio"`    // any、on、off
	RefVideo string `json:"refVideo"` // any、on、off；是否带参考视频
	Credits  int    `json:"credits"`  // 点/秒、点/条或点/百万 Token
}

// BillingRequest 只保留计价参数，不保存提示词、媒体数据或渠道凭据。
type BillingRequest struct {
	Size                 string `json:"size"`
	Quality              string `json:"quality"`
	Audio                string `json:"audio"`
	RefVideo             string `json:"refVideo"`
	Count                int    `json:"count"`
	DurationMillis       int64  `json:"durationMillis"`
	EstimatedInputTokens int64  `json:"estimatedInputTokens"`
}

// Reported 区分供应商明确报告零用量与缺失用量。
// Requested 标识确认成功后按账单请求快照计量，不代表供应商返回用量。
// Estimated 标识成功完整响应缺少供应商用量时的本地 Token 估算。
type BillingUsage struct {
	Reported             bool   `json:"reported"`
	Requested            bool   `json:"requested,omitempty"`
	Estimated            bool   `json:"estimated,omitempty"`
	InputTokens          int64  `json:"inputTokens"`
	OutputTokens         int64  `json:"outputTokens"`
	CachedInputTokens    int64  `json:"cachedInputTokens"`
	TotalTokens          int64  `json:"totalTokens"`
	OutputTokensReported bool   `json:"outputTokensReported"`
	TotalTokensReported  bool   `json:"totalTokensReported"`
	Images               int    `json:"images"`
	DurationMillis       int64  `json:"durationMillis"`
	Size                 string `json:"size"`
	Quality              string `json:"quality"`
	Audio                string `json:"audio"`
}

type BillingStatus string

const (
	BillingReserved        BillingStatus = "reserved"
	BillingAwaitingUsage   BillingStatus = "awaiting_usage"
	BillingAwaitingPayment BillingStatus = "awaiting_payment"
	BillingSettled         BillingStatus = "settled"
	BillingRefunded        BillingStatus = "refunded"
)

// BillingCharge 的价格快照、用量和状态共同保证重复回调只结算一次。
type BillingCharge struct {
	ID              string        `json:"id" gorm:"primaryKey"`
	UserID          string        `json:"userId" gorm:"index"`
	Model           string        `json:"model" gorm:"index"`
	Type            AIModelType   `json:"type"`
	Endpoint        string        `json:"endpoint"`
	Status          BillingStatus `json:"status" gorm:"index"`
	ReservedCredits int           `json:"reservedCredits"`
	ActualCredits   int           `json:"actualCredits"`
	PricingJSON     string        `json:"pricing" gorm:"type:text"`
	RequestJSON     string        `json:"request" gorm:"type:text"`
	UsageJSON       string        `json:"usage" gorm:"type:text"`
	Reason          string        `json:"reason" gorm:"type:text"`
	CreatedAt       string        `json:"createdAt" gorm:"index"`
	UpdatedAt       string        `json:"updatedAt"`
}

type BillingChargeList struct {
	Items []BillingCharge `json:"items"`
	Total int             `json:"total"`
}
