package model

// BusinessRevision serializes snapshots and conditional writes for one account resource.
type BusinessRevision struct {
	UserID   string `gorm:"primaryKey"`
	Resource string `gorm:"primaryKey"`
	Revision int64  `gorm:"not null;default:0;check:revision >= 0"`
}

// BusinessTombstone prevents deleted snapshot entities from being reintroduced.
type BusinessTombstone struct {
	UserID   string `gorm:"primaryKey"`
	Resource string `gorm:"primaryKey"`
	EntityID string `gorm:"primaryKey"`
}
