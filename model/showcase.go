package model

// ShowcaseWork 保存独立于源画布和素材的不可变公开快照。
type ShowcaseWork struct {
	Price         int    `json:"price" gorm:"not null;default:0"`
	ClonedProjectID string `json:"clonedProjectId,omitempty" gorm:"-"`
    ClonedLogID string `json:"clonedLogId,omitempty" gorm:"-"`
	ID            string `json:"id" gorm:"primaryKey"`
	OwnerUserID   string `json:"ownerUserId" gorm:"index"`
	AuthorName    string `json:"authorName"`
	Title         string `json:"title"`
	Description   string `json:"description" gorm:"type:text"`
	Type          string `json:"type" gorm:"index"`
	CoverURL      string `json:"coverUrl" gorm:"-"`
	MediaURL      string `json:"mediaUrl" gorm:"-"`
	CreatedAt     string `json:"createdAt" gorm:"index"`
	UpdatedAt     string `json:"updatedAt"`
	SnapshotJSON  string `json:"-" gorm:"type:text"`
	CoverObjectID string `json:"-"`
	MediaObjectID string `json:"-"`
}

// ShowcaseFile 是作品专属媒体副本的成员记录，不从通用存储引用推导访问权限。
type ShowcaseFile struct {
	WorkID      string `json:"workId" gorm:"primaryKey"`
	ObjectID    string `json:"objectId" gorm:"primaryKey;index"`
	OwnerUserID string `json:"ownerUserId" gorm:"index"`
}

type ShowcaseList struct {
	Items []ShowcaseWork `json:"items"`
	Total int            `json:"total"`
}

// ShowcaseClone 保留每个账号的购买归属，删除画布不重复收费。
type ShowcaseClone struct {
    UserID string `json:"userId" gorm:"primaryKey"`
    WorkID string `json:"workId" gorm:"primaryKey"`
    ProjectID string `json:"projectId"`
    LogID string `json:"logId"`
    Price int `json:"price"`
    CreatedAt string `json:"createdAt"`
}
