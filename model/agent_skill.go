package model

import "gorm.io/gorm"

type AgentSkillSource string

const (
	AgentSkillSourceSystem AgentSkillSource = "system"
	AgentSkillSourceUser   AgentSkillSource = "user"
)

type AgentSkill struct {
	ID              string           `json:"id" gorm:"primaryKey"`
	OwnerUserID     string           `json:"ownerUserId" gorm:"index"`
	Source          AgentSkillSource `json:"source" gorm:"index"`
	Name            string           `json:"name"`
	Description     string           `json:"description"`
	CoverURL        string           `json:"coverUrl"`
	CoverStorageKey string           `json:"coverStorageKey"`
	Content         string           `json:"content" gorm:"type:text"`
	Enabled         bool             `json:"enabled"`
	Sort            int              `json:"sort"`
	CreatedAt       string           `json:"createdAt"`
	UpdatedAt       string           `json:"updatedAt"`
	DeletedAt       gorm.DeletedAt `json:"-" gorm:"index"`
	Files           []AgentSkillFile `json:"files,omitempty" gorm:"-"`
}

type AgentSkillFile struct {
	SkillID   string `json:"skillId" gorm:"primaryKey;autoIncrement:false"`
	Path      string `json:"path" gorm:"primaryKey;autoIncrement:false"`
	Kind      string `json:"kind"`
	Content   string `json:"content,omitempty" gorm:"type:text"`
	Sort      int    `json:"sort"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}
