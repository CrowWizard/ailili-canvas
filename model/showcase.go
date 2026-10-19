package model

// ShowcaseWork 保存独立于源画布和素材的不可变公开快照。
type ShowcaseWork struct {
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
