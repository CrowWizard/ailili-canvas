package model

type PromotionSettings struct {
	ID                    uint   `json:"-" gorm:"primaryKey"`
	InviteReward          int    `json:"inviteReward"`
	CheckInReward         int    `json:"checkInReward"`
	CommissionBPS         int    `json:"commissionBps"`
	PurchaseURL           string `json:"purchaseUrl"`
	AliyunAccessKeyID     string `json:"aliyunAccessKeyId"`
	AliyunAccessKeySecret string `json:"aliyunAccessKeySecret"`
	AliyunSignName        string `json:"aliyunSignName"`
	AliyunTemplateCode    string `json:"aliyunTemplateCode"`
	UpdatedAt             string `json:"updatedAt"`
}

type PromotionAccount struct {
	UserID          string  `json:"userId" gorm:"primaryKey"`
	Phone           *string `json:"phone" gorm:"uniqueIndex"`
	PhoneVerifiedAt string  `json:"phoneVerifiedAt"`
	AgentStatus     string  `json:"agentStatus"`
	Application     string  `json:"application"`
	ReviewRemark    string  `json:"reviewRemark"`
	ReviewedAt      string  `json:"reviewedAt"`
	CommissionBPS   int     `json:"commissionBps"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

type DailyCheckIn struct {
	ID        string `json:"id" gorm:"primaryKey"`
	UserID    string `json:"userId" gorm:"uniqueIndex:idx_check_in_user_day"`
	Day       string `json:"day" gorm:"uniqueIndex:idx_check_in_user_day"`
	Reward    int    `json:"reward"`
	CreatedAt string `json:"createdAt"`
}

type PhoneVerification struct {
	UserID     string `gorm:"primaryKey"`
	Phone      string
	CodeHash   string
	Attempts   int
	ExpiresAt  string
	SentAt     string
	DailyCount int
	Day        string
}

type RechargeCard struct {
	ID         string `json:"id" gorm:"primaryKey"`
	CodeHash   string `json:"-" gorm:"uniqueIndex"`
	Batch      string `json:"batch"`
	Credits    int    `json:"credits"`
	RedeemedBy string `json:"redeemedBy" gorm:"index"`
	RedeemedAt string `json:"redeemedAt"`
	CreatedAt  string `json:"createdAt"`
}

type PromotionTransfer struct {
	ID         string `json:"id" gorm:"primaryKey"`
	AgentID    string `json:"agentId" gorm:"index"`
	CustomerID string `json:"customerId" gorm:"index"`
	Credits    int    `json:"credits"`
	CreatedAt  string `json:"createdAt"`
}

type PromotionCommission struct {
	ID         string `json:"id" gorm:"primaryKey"`
	AgentID    string `json:"agentId" gorm:"index"`
	CustomerID string `json:"customerId" gorm:"index"`
	RechargeID string `json:"rechargeId" gorm:"uniqueIndex"`
	Credits    int    `json:"credits"`
	RateBPS    int    `json:"rateBps"`
	CreatedAt  string `json:"createdAt"`
}

type PromotionCustomer struct {
	ID          string `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	CreatedAt   string `json:"createdAt"`
	Credits     int    `json:"credits"`
}

type PublicPromotionSettings struct {
	InviteReward  int    `json:"inviteReward"`
	CheckInReward int    `json:"checkInReward"`
	CommissionBPS int    `json:"commissionBps"`
	PurchaseURL   string `json:"purchaseUrl"`
	SMSEnabled    bool   `json:"smsEnabled"`
}

type PromotionOverview struct {
	AffCode           string                  `json:"affCode"`
	InviteCount       int64                   `json:"inviteCount"`
	Settings          PublicPromotionSettings `json:"settings"`
	Account           PromotionAccount        `json:"account"`
	CheckedIn         bool                    `json:"checkedIn"`
	CommissionCredits int64                   `json:"commissionCredits"`
}

type PhoneVerificationQuota struct {
	Phone      string `gorm:"primaryKey"`
	SentAt     string
	Day        string
	DailyCount int
}
