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

func CreateAICallLogWithDB(db *gorm.DB, item model.AICallLog) error {
	return db.Create(&item).Error
}

func ListAICallLogs(q model.Query) (model.AICallLogList, error) {
	db, err := DB()
	if err != nil {
		return model.AICallLogList{}, err
	}
	return ListAICallLogsWithDB(db, q)
}

func ListAICallLogsWithDB(db *gorm.DB, q model.Query) (model.AICallLogList, error) {
	q.Normalize()
	tx := db.Model(&model.AICallLog{})
	if keyword := strings.TrimSpace(q.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		filter := "user_id LIKE ? OR endpoint LIKE ? OR method LIKE ? OR model LIKE ? OR channel_id LIKE ? OR channel_name LIKE ? OR request_body LIKE ? OR response_body LIKE ? OR error LIKE ? OR CAST(status AS TEXT) LIKE ?"
		return listAICallLogsBySearch(tx, filter, like, q)
	}
	return listAICallLogsBySearch(tx, "", "", q)
}

func listAICallLogsBySearch(tx *gorm.DB, filter string, like string, q model.Query) (model.AICallLogList, error) {
	if filter != "" {
		args := make([]any, 10)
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
