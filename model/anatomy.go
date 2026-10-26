package model

type AnatomyProject struct {
	HTML      string `json:"html,omitempty" gorm:"type:text"`
	Report    string `json:"report,omitempty" gorm:"type:text"`
	UserID    string `json:"-" gorm:"primaryKey;index:idx_anatomy_user_updated,priority:1"`
	ID        string `json:"id" gorm:"primaryKey"`
	Title     string `json:"title"`
	Prompt    string `json:"prompt" gorm:"type:text"`
	SVG       string `json:"svg" gorm:"type:text"`
	Example   string `json:"example,omitempty"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt" gorm:"index:idx_anatomy_user_updated,priority:2"`
}

// AnatomyGenerationCheckpoint stores a resumable maker state for failed runs.
type AnatomyGenerationCheckpoint struct {
	ID           string `json:"id" gorm:"primaryKey"`
	UserID       string `json:"-" gorm:"index"`
	Request      string `json:"request" gorm:"type:text"`
	State        string `json:"state" gorm:"type:text"`
	Conversation string `json:"conversation" gorm:"type:text"`
	History      string `json:"history" gorm:"type:text"`
	Round        int    `json:"round"`
	Status       string `json:"status" gorm:"index"`
	LastError    string `json:"lastError,omitempty" gorm:"type:text"`
	CreatedAt    string `json:"createdAt" gorm:"index"`
	UpdatedAt    string `json:"updatedAt" gorm:"index"`
}

// AnatomyReport records actual checks; never infer browser success from static checks.
type AnatomyReport struct {
	Design         string   `json:"design"`
	ResourcesRead  []string `json:"resourcesRead"`
	BrowserDetails string   `json:"browserDetails"`
	Engine         string   `json:"engine"`
	Steps          int      `json:"steps"`
	Warnings       []string `json:"warnings"`
	BrowserCheck   string   `json:"browserCheck"`
}
