package repository

import (
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ListUsers 分页查询用户。
func ListUsers(q model.Query) ([]model.AdminUser, int64, error) {
	db, err := DB()
	if err != nil {
		return nil, 0, err
	}
	q.Normalize()
	tx := db.Model(&model.User{}).Joins("LEFT JOIN promotion_accounts ON promotion_accounts.user_id = users.id")
	if keyword := strings.TrimSpace(q.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		tx = tx.Where("users.username LIKE ? OR users.display_name LIKE ? OR users.email LIKE ? OR promotion_accounts.phone LIKE ?", like, like, like, like)
	}

	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var users []model.AdminUser
	err = tx.Select("users.*, COALESCE(promotion_accounts.phone, '') AS phone").Order("users.created_at desc").Offset(q.Offset()).Limit(q.PageSize).Find(&users).Error
	return users, total, err
}

// CountUsers 返回用户总数。
func CountUsers() (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var total int64
	return total, db.Model(&model.User{}).Count(&total).Error
}

// HasAdmin 判断系统中是否存在管理员。
func HasAdmin() (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	var total int64
	err = db.Model(&model.User{}).Where("role = ?", model.UserRoleAdmin).Count(&total).Error
	return total > 0, err
}

// GetUserByID 根据 ID 查询用户。
func GetUserByID(id string) (model.User, bool, error) {
	db, err := DB()
	if err != nil {
		return model.User{}, false, err
	}
	return findUser(db, "id = ?", id)
}

// GetUserByUsername 根据用户名查询用户。
func GetUserByUsername(username string) (model.User, bool, error) {
	db, err := DB()
	if err != nil {
		return model.User{}, false, err
	}
	return findUser(db, "username = ?", username)
}

// SaveUser 保存资料；已有用户的余额只能通过账本事务修改。
func SaveUser(user model.User) (model.User, error) {
	db, err := DB()
	if err != nil {
		return user, err
	}
	return saveUser(db, user)
}

func saveUser(db *gorm.DB, user model.User) (model.User, error) {
	err := db.Transaction(func(tx *gorm.DB) error {
		var current model.User
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, "id = ?", user.ID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// New accounts start without an unlogged balance or frozen funds.
			user.Credits = 0
			user.FrozenCredits = 0
			return tx.Create(&user).Error
		}
		if err != nil {
			return err
		}
		user.Credits = current.Credits
		user.FrozenCredits = current.FrozenCredits
		user.InviterID = current.InviterID
		user.AffCount = current.AffCount
		return tx.Model(&model.User{}).Where("id = ?", user.ID).
			Select("*").Omit("id", "credits", "frozen_credits", "inviter_id", "aff_count").Updates(&user).Error
	})
	return user, err
}

// SaveCreditLog 保存算力点变更流水。
func SaveCreditLog(log model.CreditLog) (model.CreditLog, error) {
	db, err := DB()
	if err != nil {
		return log, err
	}
	return log, db.Save(&log).Error
}

func ListCreditLogs(q model.Query) ([]model.CreditLog, int64, error) {
	db, err := DB()
	if err != nil {
		return nil, 0, err
	}
	return listCreditLogs(db, q)
}

func listCreditLogs(db *gorm.DB, q model.Query) ([]model.CreditLog, int64, error) {
	q.Normalize()
	tx := db.Model(&model.CreditLog{}).Joins("LEFT JOIN users ON users.id = credit_logs.user_id")
	if q.Type == "freeze" {
		tx = tx.Where("credit_logs.type IN ?", []model.CreditLogType{model.CreditLogTypeAIFreeze, model.CreditLogTypeAIUnfreeze, model.CreditLogTypeAIRefund})
	} else if q.Type != "" {
		tx = tx.Where("credit_logs.type = ?", q.Type)
	}
	if keyword := strings.TrimSpace(q.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		tx = tx.Where("(credit_logs.user_id LIKE ? OR credit_logs.type LIKE ? OR credit_logs.remark LIKE ? OR credit_logs.related_id LIKE ? OR users.display_name LIKE ? OR users.username LIKE ?)", like, like, like, like, like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []model.CreditLog
	err := tx.Select("credit_logs.*, COALESCE(NULLIF(TRIM(users.display_name), ''), users.username, '') AS user_display_name").Order("credit_logs.created_at DESC, credit_logs.id DESC").Offset(q.Offset()).Limit(q.PageSize).Find(&logs).Error
	return logs, total, err
}

func ListUserCreditLogs(userID string, q model.Query) ([]model.CreditLog, int64, error) {
	db, err := DB()
	if err != nil {
		return nil, 0, err
	}
	return listUserCreditLogs(db, userID, q)
}

func listUserCreditLogs(db *gorm.DB, userID string, q model.Query) ([]model.CreditLog, int64, error) {
	q.Normalize()
	tx := db.Model(&model.CreditLog{}).Where("user_id = ?", userID)
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var logs []model.CreditLog
	err := tx.Order("created_at desc").Order("id desc").Offset(q.Offset()).Limit(q.PageSize).Find(&logs).Error
	return logs, total, err
}

func DeleteCreditLog(id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Delete(&model.CreditLog{}, "id = ?", id).Error
}

// DeleteUser 删除指定用户。
func DeleteUser(id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Delete(&model.User{}, "id = ?", id).Error
}

// findUser 查询单个用户，并将未命中转换为 ok=false。
func findUser(db *gorm.DB, query string, args ...any) (model.User, bool, error) {
	user := model.User{}
	err := db.Where(query, args...).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.User{}, false, nil
	}
	return user, err == nil, err
}
