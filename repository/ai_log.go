package repository

import (
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func CreateAICallLog(item model.AICallLog) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return CreateAICallLogWithDB(db, item)
}

func CreateAICallLogWithDB(db *gorm.DB, item model.AICallLog) error { return db.Create(&item).Error }

func ListAICallLogs(q model.Query) (model.AICallLogList, error) {
	db, err := DB()
	if err != nil {
		return model.AICallLogList{}, err
	}
	return ListAICallLogsWithDB(db, q)
}

func ListAICallLogsByBillingIDs(ids []string) ([]model.AICallLog, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	return listAICallLogsByBillingIDs(db, ids)
}

func listAICallLogsByBillingIDs(db *gorm.DB, ids []string) ([]model.AICallLog, error) {
	logs := make([]model.AICallLog, 0)
	if len(ids) == 0 {
		return logs, nil
	}
	err := db.Where("billing_id IN ?", ids).Order("created_at ASC, id ASC").Find(&logs).Error
	return logs, err
}

func ListAICallLogsWithDB(db *gorm.DB, q model.Query) (model.AICallLogList, error) {
	q.Normalize()
	tx := db.Model(&model.AICallLog{})
	if billingID := strings.TrimSpace(q.BillingID); billingID != "" {
		tx = tx.Where("billing_id = ?", billingID)
	}
	if keyword := strings.TrimSpace(q.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		filter := "user_id LIKE ? OR user_display_name LIKE ? OR endpoint LIKE ? OR method LIKE ? OR model LIKE ? OR channel_id LIKE ? OR channel_name LIKE ? OR request_body LIKE ? OR response_body LIKE ? OR error LIKE ? OR CAST(status AS TEXT) LIKE ?"
		args := make([]any, 11)
		for i := range args {
			args[i] = like
		}
		tx = tx.Where(filter, args...)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return model.AICallLogList{}, err
	}
	var items []model.AICallLog
	if err := tx.Order("created_at DESC").Order("id DESC").Offset(q.Offset()).Limit(q.PageSize).Find(&items).Error; err != nil {
		return model.AICallLogList{}, err
	}
	if items == nil {
		items = []model.AICallLog{}
	}
	userIDs := make([]string, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.UserDisplayName) == "" && item.UserID != "" {
			userIDs = append(userIDs, item.UserID)
		}
	}
	if len(userIDs) > 0 {
		var users []model.User
		if err := db.Select("id, display_name, username").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
			return model.AICallLogList{}, err
		}
		byID := make(map[string]string, len(users))
		for _, user := range users {
			name := strings.TrimSpace(user.DisplayName)
			if name == "" {
				name = strings.TrimSpace(user.Username)
			}
			byID[user.ID] = name
		}
		for i := range items {
			if items[i].UserDisplayName == "" {
				items[i].UserDisplayName = byID[items[i].UserID]
			}
		}
	}
	return model.AICallLogList{Items: items, Total: int(total)}, nil
}

func DeleteAICallLogsOlderThan(days int) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	return DeleteAICallLogsOlderThanWithDB(db, days)
}

func DeleteAICallLogsOlderThanWithDB(db *gorm.DB, days int) (int64, error) {
	if days <= 0 {
		days = 7
	}
	cutoff := time.Now().AddDate(0, 0, -days).Format(time.RFC3339Nano)
	result := db.Where("created_at < ?", cutoff).Delete(&model.AICallLog{})
	return result.RowsAffected, result.Error
}
