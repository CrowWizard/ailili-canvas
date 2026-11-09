package repository

import (
	"errors"
	"time"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func InsertUpstreamUsageLogs(items []model.UpstreamUsageLog) (int64, error) {
	db, err := DB()
	if err != nil || len(items) == 0 {
		return 0, err
	}
	result := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "channel_id"}, {Name: "upstream_log_id"}}, DoNothing: true}).Create(&items)
	return result.RowsAffected, result.Error
}

func GetUpstreamUsageSyncState(channelID string) (model.UpstreamUsageSyncState, error) {
	db, err := DB()
	if err != nil {
		return model.UpstreamUsageSyncState{}, err
	}
	var state model.UpstreamUsageSyncState
	err = db.First(&state, "channel_id = ?", channelID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.UpstreamUsageSyncState{ChannelID: channelID}, nil
	}
	return state, err
}

func SaveUpstreamUsageSyncState(state model.UpstreamUsageSyncState) error {
	db, err := DB()
	if err != nil {
		return err
	}
	state.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "channel_id"}}, DoUpdates: clause.AssignmentColumns([]string{"last_success", "last_error", "updated_at"})}).Create(&state).Error
}

func ListUpstreamUsageLogs(start, end int64) ([]model.UpstreamUsageLog, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	items := make([]model.UpstreamUsageLog, 0)
	err = db.Where("created_at >= ? AND created_at < ?", start, end).Order("created_at, channel_id, upstream_log_id").Find(&items).Error
	return items, err
}

func CreditLogTotals(start, end string) (added, recharged, consumed int64, err error) {
	db, err := DB()
	if err != nil {
		return
	}
	var rows []struct {
		Type   model.CreditLogType
		Amount int64
	}
	err = db.Model(&model.CreditLog{}).Select("type, COALESCE(SUM(amount), 0) AS amount").Where("created_at >= ? AND created_at < ?", start, end).Group("type").Scan(&rows).Error
	for _, row := range rows {
		if row.Amount > 0 && row.Type != model.CreditLogTypeAISettle {
			added += row.Amount
			if string(row.Type) == "recharge" {
				recharged += row.Amount
			}
		}
		if row.Type == model.CreditLogTypeAISettle {
			consumed += row.Amount
		} else if row.Type == model.CreditLogTypeAIConsume && row.Amount < 0 {
			consumed -= row.Amount
		}
	}
	return
}

func ListUpstreamUsageSyncStates() ([]model.UpstreamUsageSyncState, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	items := make([]model.UpstreamUsageSyncState, 0)
	err = db.Order("channel_id").Find(&items).Error
	return items, err
}

func GetUsageReportDelivery(kind, period, channelID string) (model.UsageReportDelivery, error) {
	db, err := DB()
	if err != nil {
		return model.UsageReportDelivery{}, err
	}
	var item model.UsageReportDelivery
	err = db.Where("kind = ? AND period = ? AND channel_id = ?", kind, period, channelID).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.UsageReportDelivery{}, nil
	}
	return item, err
}

func ClaimUsageReportDelivery(item model.UsageReportDelivery, now, staleBefore string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	return claimUsageReportDelivery(db, item, now, staleBefore)
}

func claimUsageReportDelivery(db *gorm.DB, item model.UsageReportDelivery, now, staleBefore string) (bool, error) {
	item.ClaimedAt = now
	claimed := false
	err := db.Transaction(func(tx *gorm.DB) error {
		result := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "kind"}, {Name: "period"}, {Name: "channel_id"}},
			DoNothing: true,
		}).Create(&item)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 1 {
			claimed = true
			return nil
		}
		result = tx.Model(&model.UsageReportDelivery{}).
			Where("kind = ? AND period = ? AND channel_id = ? AND sent_at = '' AND (claimed_at = '' OR claimed_at < ?)", item.Kind, item.Period, item.ChannelID, staleBefore).
			Updates(map[string]any{"id": item.ID, "claimed_at": now, "last_error": ""})
		claimed = result.RowsAffected == 1
		return result.Error
	})
	return claimed, err
}

func FinishUsageReportDelivery(kind, period, channelID, claimedAt, sentAt, lastError string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.UsageReportDelivery{}).
		Where("kind = ? AND period = ? AND channel_id = ? AND claimed_at = ?", kind, period, channelID, claimedAt).
		Updates(map[string]any{"claimed_at": "", "sent_at": sentAt, "last_error": lastError}).Error
}

func SaveUsageReportDelivery(item model.UsageReportDelivery) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "kind"}, {Name: "period"}, {Name: "channel_id"}}, DoUpdates: clause.AssignmentColumns([]string{"sent_at", "last_error"})}).Create(&item).Error
}

func UpsertWangpaiUsageDays(items []model.WangpaiUsageDay) error {
	db, err := DB()
	if err != nil || len(items) == 0 {
		return err
	}
	return db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "channel_id"}, {Name: "date"}}, DoUpdates: clause.AssignmentColumns([]string{"total", "done", "failed", "processing", "credits_spent", "synced_at"})}).Create(&items).Error
}
