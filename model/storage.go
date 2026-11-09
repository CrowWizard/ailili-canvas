package model

// StorageObject 存储对象（S3/R2、WebDAV 共用文件索引）。
type StorageObject struct {
	ID              string `json:"id" gorm:"primaryKey"`
	ProviderID      string `json:"providerId" gorm:"index"`
	Bucket          string `json:"bucket"`
	ObjectKey       string `json:"objectKey" gorm:"uniqueIndex"`
	PublicURL       string `json:"-"` // Legacy database column only; API URLs are issued separately and persisted media uses logical file paths.
	MimeType        string `json:"mimeType"`
	Bytes           int64  `json:"bytes"`
	DurationMs      int64  `json:"durationMs"`
	DurationSource  string `json:"durationSource,omitempty"`
	Width           int    `json:"width"`
	Height          int    `json:"height"`
	SHA256          string `json:"sha256"`
	Direct          bool   `json:"direct"`
	CreatedBy       string `json:"createdBy" gorm:"index"`
	SourceProjectID string `json:"sourceProjectId"`
	SourceTitle     string `json:"sourceTitle"`
	Prompt          string `json:"prompt" gorm:"type:text"`
	OriginJSON      string `json:"originJson" gorm:"type:text"`
	CreatedAt       string `json:"createdAt"`
	DeletedAt       string `json:"deletedAt"`
}

const (
	StorageRefProject                 = "project"
	StorageRefCanvasGenerationOutput  = "canvas_generation_output"
	StorageRefCanvasGenerationAttempt = "canvas_generation_attempt"
	StorageRefAsset                   = "asset"
	StorageRefImageLog                = "image_log"
	StorageRefVideoLog                = "video_log"
	StorageRefVideoTask               = "video_task"
	StorageRefCanvasImageTask         = "canvas_image_task"
	StorageRefCanvasAudioTask         = "canvas_audio_task"
	StorageRefImageOperation          = "image_operation"
	StorageRefShowcase                = "showcase"
)

// StorageObjectRef 存储对象与业务数据的引用。
type StorageObjectRef struct {
	ObjectID string `json:"objectId" gorm:"primaryKey;index:idx_storage_object_refs_user_object,priority:2"`
	RefType  string `json:"refType" gorm:"primaryKey;index:idx_storage_object_refs_user_type_id,priority:2"`
	RefID    string `json:"refId" gorm:"primaryKey;index:idx_storage_object_refs_user_type_id,priority:3"`
	UserID   string `json:"userId" gorm:"primaryKey;index:idx_storage_object_refs_user_type_id,priority:1;index:idx_storage_object_refs_user_object,priority:1"`
}

// PendingStorageUpload 记录已签发但尚未完成登记的浏览器直传对象。
type PendingStorageUpload struct {
	ID        string `gorm:"primaryKey"`
	ObjectKey string `gorm:"uniqueIndex;not null"`
	CreatedBy string `gorm:"index;not null"`
	ExpiresAt string `gorm:"index;not null"`
	CreatedAt string `gorm:"not null"`
}
