package model

import "time"

// StorageDurationJob 与缩略图任务独立调度，索引名也须独立。
type StorageDurationJob struct {
	ObjectID    string    `json:"objectId" gorm:"primaryKey"`
	Status      string    `json:"status" gorm:"index:idx_storage_duration_work,priority:1;not null"`
	Attempts    int       `json:"attempts"`
	LeaseID     string    `json:"-"`
	LeaseUntil  time.Time `json:"-" gorm:"index"`
	AvailableAt time.Time `json:"-" gorm:"index:idx_storage_duration_work,priority:2;not null"`
	LastError   string    `json:"-"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
