package model

import "time"

const (
	StorageThumbnailPending = "pending"
	StorageThumbnailRunning = "running"
	StorageThumbnailReady   = "ready"
	StorageThumbnailFailed  = "failed"
)

// StorageThumbnailJob stores only the durable source identity, never media bytes or signed URLs.
type StorageThumbnailJob struct {
	ObjectID    string    `json:"objectId" gorm:"primaryKey"`
	Status      string    `json:"status" gorm:"index:idx_storage_thumbnail_work,priority:1;not null"`
	Attempts    int       `json:"attempts"`
	LeaseID     string    `json:"-"`
	LeaseUntil  time.Time `json:"-" gorm:"index"`
	AvailableAt time.Time `json:"-" gorm:"index:idx_storage_thumbnail_work,priority:2;not null"`
	LastError   string    `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
