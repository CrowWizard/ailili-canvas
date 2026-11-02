package repository

import (
	"errors"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"gorm.io/gorm"
)

func ListPromotionInvitations(userID string, q model.Query) ([]model.PromotionInvitation, int64, error) {
	database, err := DB()
	if err != nil {
		return nil, 0, err
	}
	return listPromotionInvitations(database, userID, q)
}

func listPromotionInvitations(database *gorm.DB, userID string, q model.Query) ([]model.PromotionInvitation, int64, error) {
	items := make([]model.PromotionInvitation, 0)
	if strings.TrimSpace(userID) == "" {
		return items, 0, ErrPromotionInvite
	}
	q.Normalize()
	var total int64
	if err := database.Model(&model.User{}).Where("inviter_id = ?", userID).Count(&total).Error; err != nil {
		return items, 0, err
	}
	rewards := database.Model(&model.CreditLog{}).
		Select("related_id, SUM(amount) AS lottery_credits, MAX(created_at) AS drawn_at").
		Where("user_id = ? AND type = ?", userID, "invite_reward").Group("related_id")
	err := database.Table("users AS u").
		Select("u.id, u.username, u.display_name, u.created_at, "+
			"(COALESCE(p.phone, '') <> '' AND COALESCE(p.phone_verified_at, '') <> '') AS phone_bound, "+
			"COALESCE(r.lottery_credits, 0) AS lottery_credits, COALESCE(r.drawn_at, '') AS drawn_at").
		Joins("LEFT JOIN promotion_accounts AS p ON p.user_id = u.id").
		Joins("LEFT JOIN (?) AS r ON r.related_id = u.id", rewards).
		Where("u.inviter_id = ?", userID).Order("u.created_at DESC, u.id DESC").
		Offset(q.Offset()).Limit(q.PageSize).Scan(&items).Error
	return items, total, err
}

func DrawPromotionInvitation(userID, inviteeID string, credits int, at string) (int, error) {
	database, err := DB()
	if err != nil {
		return 0, err
	}
	return drawPromotionInvitation(database, userID, inviteeID, credits, at)
}

func drawPromotionInvitation(database *gorm.DB, userID, inviteeID string, credits int, at string) (int, error) {
	if userID == "" || inviteeID == "" || userID == inviteeID {
		return 0, ErrPromotionInvite
	}
	if credits < 10 || credits > 50 || at == "" {
		return 0, ErrPromotionCredits
	}
	amount := 0
	err := database.Transaction(func(tx *gorm.DB) error {
		// 与手机绑定、充值共用用户行锁，使抽奖和账本入账原子提交。
		users, err := lockPromotionUsers(tx, userID, inviteeID)
		if err != nil {
			return err
		}
		inviter, ok := users[userID]
		invitee, invited := users[inviteeID]
		if !ok || !invited || inviter.Status != model.UserStatusActive ||
			invitee.Status != model.UserStatusActive || invitee.InviterID != userID {
			return ErrPromotionInvite
		}
		account, err := lockPromotionAccount(tx, inviteeID, at)
		if err != nil {
			return err
		}
		if !promotionPhoneVerified(account) {
			return ErrPromotionPhone
		}
		var existing model.CreditLog
		err = tx.Where("user_id = ? AND type = ? AND related_id = ?",
			userID, "invite_reward", inviteeID).Order("created_at, id").First(&existing).Error
		if err == nil {
			amount = existing.Amount
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := addPromotionCredits(tx, &inviter, credits, "invite_reward",
			inviteeID, "邀请好友绑定手机抽奖", at); err != nil {
			return err
		}
		amount = credits
		return nil
	})
	return amount, err
}
