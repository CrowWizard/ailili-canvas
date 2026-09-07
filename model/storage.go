package model

// StorageObject 存储对象（S3/R2、WebDAV 共用文件索引）。
type StorageObject struct {
	ID         string `json:"id" gorm:"primaryKey"`
	ProviderID string `json:"providerId" gorm:"index"`
	Bucket     string `json:"bucket"`
	ObjectKey  string `json:"objectKey" gorm:"uniqueIndex"`
	PublicURL  string `json:"publicUrl"`
	MimeType   string `json:"mimeType"`
	Bytes      int64  `json:"bytes"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	SHA256     string `json:"sha256"`
	Direct     bool   `json:"direct"`
	CreatedBy  string `json:"createdBy" gorm:"index"`
	CreatedAt  string `json:"createdAt"`
	DeletedAt  string `json:"deletedAt"`
}

// PendingStorageUpload 记录已签发但尚未完成登记的浏览器直传对象。
type PendingStorageUpload struct {
	ID        string `gorm:"primaryKey"`
	ObjectKey string `gorm:"uniqueIndex;not null"`
	CreatedBy string `gorm:"index;not null"`
	ExpiresAt string `gorm:"index;not null"`
	CreatedAt string `gorm:"not null"`
}
