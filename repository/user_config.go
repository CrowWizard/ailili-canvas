package repository

import (
	"context"
	"errors"
	"time"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func userConfigTimestamp() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func GetUserConfig(ctx context.Context, userID string) (model.UserConfig, bool, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return model.UserConfig{}, false, err
	}

	var config model.UserConfig
	err = db.First(&config, "user_id = ?", userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.UserConfig{}, false, nil
	}
	if err != nil {
		return model.UserConfig{}, false, err
	}
	return config, true, nil
}

func SaveUserConfig(ctx context.Context, config model.UserConfig, fields []string) (model.UserConfig, error) {
	db, err := DBContext(ctx)
	if err != nil {
		return config, err
	}

	config.UpdatedAt = userConfigTimestamp()
	columns := append(append([]string{}, fields...), "updated_at")
	createColumns := append(append([]string{}, columns...), "user_id", "created_at")
	err = db.Select(createColumns).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns(columns),
	}).Create(&config).Error
	return config, err
}
