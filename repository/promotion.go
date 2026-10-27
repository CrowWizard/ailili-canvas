package repository

import (
	"errors"
	"math"
	"sort"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	ErrPromotionInvite           = errors.New("invalid promotion inviter")
	ErrPromotionPhone            = errors.New("verified phone required")
	ErrPromotionDuplicateCheckIn = errors.New("already checked in")
	ErrPromotionAgent            = errors.New("approved active agent required")
	ErrPromotionCustomer         = errors.New("active direct customer required")
	ErrPromotionCredits          = errors.New("invalid or insufficient promotion credits")
	ErrPromotionCard             = errors.New("invalid or redeemed recharge card")
	ErrPromotionConflict         = errors.New("promotion request conflict")
	ErrPromotionApplication      = errors.New("invalid promotion application state")
)

func GetPromotionSettings() (model.PromotionSettings, error) {
	db, err := DB()
	if err != nil {
		return model.PromotionSettings{}, err
	}
	var saved model.PromotionSettings
	err = db.First(&saved, "id = ?", 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.PromotionSettings{}, nil
	}
	return saved, err
}

func SavePromotionSettings(settings model.PromotionSettings) error {
	db, err := DB()
	if err != nil {
		return err
	}
	if settings.InviteReward < 0 || settings.CheckInReward < 0 || settings.CommissionBPS < 0 || settings.CommissionBPS > 10000 {
		return ErrPromotionCredits
	}
	settings.ID = 1
	return db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&settings).Error
}

func GetPromotionAccount(userID string) (model.PromotionAccount, error) {
	db, err := DB()
	if err != nil {
		return model.PromotionAccount{}, err
	}
	var account model.PromotionAccount
	err = db.First(&account, "user_id = ?", userID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.PromotionAccount{UserID: userID, AgentStatus: "none"}, nil
	}
	return account, err
}

func RegisterInvitedUser(user model.User, inviteCode string) (model.User, error) {
	return RegisterInvitedUserWithReward(user, inviteCode, 5)
}

func RegisterInvitedUserWithReward(user model.User, inviteCode string, reward int) (model.User, error) {
	db, err := DB()
	if err != nil {
		return user, err
	}
	return registerInvitedUserWithReward(db, user, inviteCode, reward)
}

func registerInvitedUser(db *gorm.DB, user model.User, inviteCode string) (model.User, error) {
	return registerInvitedUserWithReward(db, user, inviteCode, 5)
}

func registerInvitedUserWithReward(db *gorm.DB, user model.User, inviteCode string, reward int) (model.User, error) {
	user.Credits, user.FrozenCredits, user.AffCount, user.InviterID = 0, 0, 0, ""
	err := db.Transaction(func(tx *gorm.DB) error {
		var inviter model.User
		if inviteCode = strings.TrimSpace(inviteCode); inviteCode != "" {
			err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&inviter, "aff_code = ?", inviteCode).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrPromotionInvite
			}
			if err != nil {
				return err
			}
			if inviter.Status != model.UserStatusActive || inviter.ID == user.ID {
				return ErrPromotionInvite
			}
			if inviter.AffCount < 0 || inviter.AffCount == math.MaxInt {
				return ErrPromotionCredits
			}
			user.InviterID = inviter.ID
		}
		if err := tx.Create(&user).Error; err != nil {
			return promotionWriteError(err)
		}
		if err := addPromotionCredits(tx, &user, reward, string(model.CreditLogTypeRegistrationReward), user.ID, "注册奖励", user.CreatedAt); err != nil {
			return err
		}
		if user.InviterID == "" {
			return nil
		}
		return tx.Model(&model.User{}).Where("id = ?", inviter.ID).Update("aff_count", inviter.AffCount+1).Error
	})
	return user, err
}

func CheckIn(userID, day string, reward int, at string) (model.DailyCheckIn, error) {
	db, err := DB()
	if err != nil {
		return model.DailyCheckIn{}, err
	}
	return checkIn(db, userID, day, reward, at)
}

func checkIn(db *gorm.DB, userID, day string, reward int, at string) (model.DailyCheckIn, error) {
	item := model.DailyCheckIn{ID: "checkin-" + uuid.NewString(), UserID: userID, Day: day, Reward: reward, CreatedAt: at}
	if reward < 0 || day == "" {
		return item, ErrPromotionCredits
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		users, err := lockPromotionUsers(tx, userID)
		if err != nil {
			return err
		}
		user, ok := users[userID]
		if !ok || user.Status != model.UserStatusActive {
			return ErrPromotionAgent
		}
		account, err := lockPromotionAccount(tx, userID, at)
		if err != nil {
			return err
		}
		if !promotionPhoneVerified(account) {
			return ErrPromotionPhone
		}
		var existing model.DailyCheckIn
		err = tx.First(&existing, "user_id = ? AND day = ?", userID, day).Error
		if err == nil {
			item = existing
			return ErrPromotionDuplicateCheckIn
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := tx.Create(&item).Error; err != nil {
			if errors.Is(promotionWriteError(err), ErrPromotionConflict) {
				return ErrPromotionDuplicateCheckIn
			}
			return err
		}
		return addPromotionCredits(tx, &user, reward, "check_in", item.ID, "每日签到奖励", at)
	})
	return item, err
}

func ApplyAgent(userID, application, at string) (model.PromotionAccount, error) {
	db, err := DB()
	if err != nil {
		return model.PromotionAccount{}, err
	}
	return applyAgent(db, userID, application, at)
}

func applyAgent(db *gorm.DB, userID, application, at string) (model.PromotionAccount, error) {
	var account model.PromotionAccount
	err := db.Transaction(func(tx *gorm.DB) error {
		users, err := lockPromotionUsers(tx, userID)
		if err != nil {
			return err
		}
		if user, ok := users[userID]; !ok || user.Status != model.UserStatusActive {
			return ErrPromotionAgent
		}
		account, err = lockPromotionAccount(tx, userID, at)
		if err != nil {
			return err
		}
		if !promotionPhoneVerified(account) {
			return ErrPromotionPhone
		}
		if account.AgentStatus != "none" && account.AgentStatus != "" && account.AgentStatus != "rejected" {
			return ErrPromotionApplication
		}
		account.AgentStatus = "pending"
		account.Application = application
		account.ReviewRemark, account.ReviewedAt, account.CommissionBPS = "", "", 0
		account.UpdatedAt = at
		return tx.Save(&account).Error
	})
	return account, err
}

func ReviewAgent(userID, status, remark string, rateBPS int, at string) (model.PromotionAccount, error) {
	db, err := DB()
	if err != nil {
		return model.PromotionAccount{}, err
	}
	return reviewAgent(db, userID, status, remark, rateBPS, at)
}

func reviewAgent(db *gorm.DB, userID, status, remark string, rateBPS int, at string) (model.PromotionAccount, error) {
	var account model.PromotionAccount
	if (status != "approved" && status != "rejected") || rateBPS < 0 || rateBPS > 10000 {
		return account, ErrPromotionApplication
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		users, err := lockPromotionUsers(tx, userID)
		if err != nil {
			return err
		}
		if user, ok := users[userID]; !ok || user.Status != model.UserStatusActive {
			return ErrPromotionAgent
		}
		account, err = lockPromotionAccount(tx, userID, at)
		if err != nil {
			return err
		}
		if account.AgentStatus != "pending" {
			return ErrPromotionApplication
		}
		if status == "approved" && !promotionPhoneVerified(account) {
			return ErrPromotionPhone
		}
		account.AgentStatus, account.ReviewRemark, account.ReviewedAt = status, remark, at
		account.CommissionBPS = 0
		if status == "approved" {
			account.CommissionBPS = rateBPS
		}
		account.UpdatedAt = at
		return tx.Save(&account).Error
	})
	return account, err
}

func ListAgentApplications(q model.Query) ([]model.PromotionAccount, int64, error) {
	items := make([]model.PromotionAccount, 0)
	db, err := DB()
	if err != nil {
		return items, 0, err
	}
	q.Normalize()
	tx := db.Model(&model.PromotionAccount{}).Where("agent_status IN ?", []string{"pending", "approved", "rejected"})
	if keyword := strings.TrimSpace(q.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		tx = tx.Where("(user_id LIKE ? OR agent_status LIKE ?)", like, like)
	}
	if q.Type != "" {
		tx = tx.Where("agent_status = ?", q.Type)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return items, 0, err
	}
	err = tx.Order("updated_at DESC, user_id DESC").Offset(q.Offset()).Limit(q.PageSize).Find(&items).Error
	return items, total, err
}

func ListPromotionCustomers(agentID string, q model.Query) ([]model.PromotionCustomer, int64, error) {
	db, err := DB()
	if err != nil {
		return make([]model.PromotionCustomer, 0), 0, err
	}
	return listPromotionCustomers(db, agentID, q)
}

func listPromotionCustomers(db *gorm.DB, agentID string, q model.Query) ([]model.PromotionCustomer, int64, error) {
	items := make([]model.PromotionCustomer, 0)
	var agent model.User
	if err := db.First(&agent, "id = ?", agentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = ErrPromotionAgent
		}
		return items, 0, err
	}
	var account model.PromotionAccount
	if err := db.First(&account, "user_id = ?", agentID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = ErrPromotionAgent
		}
		return items, 0, err
	}
	if agent.Status != model.UserStatusActive || account.AgentStatus != "approved" {
		return items, 0, ErrPromotionAgent
	}
	q.Normalize()
	tx := db.Model(&model.User{}).Where("inviter_id = ? AND status = ?", agentID, model.UserStatusActive)
	if keyword := strings.TrimSpace(q.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		tx = tx.Where("(id LIKE ? OR username LIKE ? OR display_name LIKE ?)", like, like, like)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return items, 0, err
	}
	err := tx.Select("id", "username", "display_name", "created_at", "credits").Order("created_at DESC, id DESC").
		Offset(q.Offset()).Limit(q.PageSize).Find(&items).Error
	return items, total, err
}

func TransferPromotionCredits(agentID, customerID, requestID string, credits int, at string) (model.PromotionTransfer, error) {
	db, err := DB()
	if err != nil {
		return model.PromotionTransfer{}, err
	}
	return transferPromotionCredits(db, agentID, customerID, requestID, credits, at)
}

func transferPromotionCredits(db *gorm.DB, agentID, customerID, requestID string, credits int, at string) (model.PromotionTransfer, error) {
	item := model.PromotionTransfer{ID: requestID, AgentID: agentID, CustomerID: customerID, Credits: credits, CreatedAt: at}
	if credits <= 0 {
		return item, ErrPromotionCredits
	}
	if requestID == "" {
		return item, ErrPromotionConflict
	}
	if agentID == customerID {
		return item, ErrPromotionCustomer
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		// Replays are scoped to the complete immutable payload, including owner.
		var existing model.PromotionTransfer
		if err := tx.First(&existing, "id = ?", requestID).Error; err == nil {
			if !samePromotionTransfer(existing, item) {
				return ErrPromotionConflict
			}
			item = existing
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		users, err := lockPromotionUsers(tx, agentID, customerID)
		if err != nil {
			return err
		}
		// Concurrent retries by this agent were serialized on its user row.
		if err := tx.First(&existing, "id = ?", requestID).Error; err == nil {
			if !samePromotionTransfer(existing, item) {
				return ErrPromotionConflict
			}
			item = existing
			return nil
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		agent, ok := users[agentID]
		if !ok || agent.Status != model.UserStatusActive {
			return ErrPromotionAgent
		}
		customer, ok := users[customerID]
		if !ok || customer.Status != model.UserStatusActive || customer.InviterID != agentID {
			return ErrPromotionCustomer
		}
		account, err := lockPromotionAccount(tx, agentID, at)
		if err != nil {
			return err
		}
		if !promotionPhoneVerified(account) {
			return ErrPromotionPhone
		}
		if account.AgentStatus != "approved" {
			return ErrPromotionAgent
		}
		if !validBillingBalance(agent) || credits > agent.Credits-agent.FrozenCredits || !canAddPromotionCredits(customer, credits) {
			return ErrPromotionCredits
		}
		result := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).Create(&item)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrPromotionConflict
		}
		agent.Credits -= credits
		if err := saveBillingBalance(tx, agent, at); err != nil {
			return err
		}
		if err := createPromotionLog(tx, agent, -credits, "transfer_out", item.ID, "向直属客户转出积分", at); err != nil {
			return err
		}
		return addPromotionCredits(tx, &customer, credits, "transfer_in", item.ID, "代理转入积分", at)
	})
	return item, err
}

func CreateRechargeCards(cards []model.RechargeCard) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return createRechargeCards(db, cards)
}

func createRechargeCards(db *gorm.DB, cards []model.RechargeCard) error {
	if len(cards) == 0 {
		return nil
	}
	for _, card := range cards {
		if card.ID == "" || card.CodeHash == "" || card.Credits <= 0 || card.RedeemedBy != "" || card.RedeemedAt != "" {
			return ErrPromotionCard
		}
	}
	return promotionWriteError(db.Transaction(func(tx *gorm.DB) error {
		return tx.Create(&cards).Error
	}))
}

func RedeemRechargeCard(userID, codeHash, at string) (model.RechargeCard, error) {
	db, err := DB()
	if err != nil {
		return model.RechargeCard{}, err
	}
	return redeemRechargeCard(db, userID, codeHash, at)
}

func ListRechargeCards(q model.Query) ([]model.RechargeCard, int64, error) {
	db, err := DB()
	if err != nil {
		return nil, 0, err
	}
	return listRechargeCards(db, q)
}

func listRechargeCards(db *gorm.DB, q model.Query) ([]model.RechargeCard, int64, error) {
	q.Normalize()
	query := db.Model(&model.RechargeCard{})
	if q.Keyword != "" {
		keyword := "%" + strings.TrimSpace(q.Keyword) + "%"
		query = query.Where("batch LIKE ? OR id LIKE ?", keyword, keyword)
	}
	switch q.Type {
	case "unused":
		query = query.Where("redeemed_by = '' AND redeemed_at = ''")
	case "redeemed":
		query = query.Where("redeemed_by <> '' OR redeemed_at <> ''")
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var cards []model.RechargeCard
	err := query.Select("id", "batch", "credits", "redeemed_by", "redeemed_at", "created_at").
		Order("created_at DESC, id DESC").Offset(q.Offset()).Limit(q.PageSize).Find(&cards).Error
	for i := range cards {
		cards[i].Status = "未兑换"
		if cards[i].RedeemedBy != "" || cards[i].RedeemedAt != "" {
			cards[i].Status = "已兑换"
		}
	}
	return cards, total, err
}
func redeemRechargeCard(db *gorm.DB, userID, codeHash, at string) (model.RechargeCard, error) {
	var card model.RechargeCard
	if codeHash == "" {
		return card, ErrPromotionCard
	}
	// Only immutable identities are read without locks. All monetary decisions
	// use the locked rows below, in the same user -> account -> card order.
	var owner model.User
	if err := db.Select("id", "inviter_id").First(&owner, "id = ?", userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			err = ErrPromotionCard
		}
		return card, err
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		ids := []string{userID}
		if owner.InviterID != "" && owner.InviterID != userID {
			ids = append(ids, owner.InviterID)
		}
		users, err := lockPromotionUsers(tx, ids...)
		if err != nil {
			return err
		}
		user, ok := users[userID]
		if !ok || user.Status != model.UserStatusActive {
			return ErrPromotionCard
		}
		if user.InviterID != owner.InviterID {
			return ErrPromotionConflict
		}
		var account model.PromotionAccount
		inviter, hasInviter := users[user.InviterID]
		if hasInviter && inviter.ID != user.ID && inviter.Status == model.UserStatusActive {
			account, err = lockPromotionAccount(tx, inviter.ID, at)
			if err != nil {
				return err
			}
		}
		err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&card, "code_hash = ?", codeHash).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPromotionCard
		}
		if err != nil {
			return err
		}
		if card.RedeemedBy != "" {
			if card.RedeemedBy == userID {
				return nil
			}
			return ErrPromotionCard
		}
		if card.RedeemedAt != "" || card.Credits <= 0 {
			return ErrPromotionCard
		}
		if !canAddPromotionCredits(user, card.Credits) {
			return ErrPromotionCredits
		}
		commission := 0
		if account.AgentStatus == "approved" {
			if account.CommissionBPS < 0 || account.CommissionBPS > 10000 {
				return ErrPromotionCredits
			}
			// Split first so even a maximum-int card cannot overflow the product.
			commission = (card.Credits/10000)*account.CommissionBPS + (card.Credits%10000)*account.CommissionBPS/10000
			if !canAddPromotionCredits(inviter, commission) {
				return ErrPromotionCredits
			}
		}
		card.RedeemedBy, card.RedeemedAt = userID, at
		if err := tx.Save(&card).Error; err != nil {
			return err
		}
		if err := addPromotionCredits(tx, &user, card.Credits, "recharge", card.ID, "充值卡兑换", at); err != nil {
			return err
		}
		if account.AgentStatus != "approved" {
			return nil
		}
		item := model.PromotionCommission{
			ID: "commission-" + uuid.NewString(), AgentID: inviter.ID, CustomerID: userID,
			RechargeID: card.ID, Credits: commission, RateBPS: account.CommissionBPS, CreatedAt: at,
		}
		if err := tx.Create(&item).Error; err != nil {
			return promotionWriteError(err)
		}
		return addPromotionCredits(tx, &inviter, commission, "commission", card.ID, "直属客户充值返佣", at)
	})
	return card, err
}

func PromotionStats(userID, day string) (inviteCount int64, checkedIn bool, commissionCredits int64, err error) {
	db, err := DB()
	if err != nil {
		return 0, false, 0, err
	}
	if err = db.Model(&model.User{}).Where("inviter_id = ?", userID).Count(&inviteCount).Error; err != nil {
		return
	}
	var checkIns int64
	if err = db.Model(&model.DailyCheckIn{}).Where("user_id = ? AND day = ?", userID, day).Count(&checkIns).Error; err != nil {
		return
	}
	checkedIn = checkIns > 0
	err = db.Model(&model.PromotionCommission{}).Where("agent_id = ?", userID).
		Select("COALESCE(SUM(credits), 0)").Scan(&commissionCredits).Error
	return
}

func ListPromotionCommissions(userID string, q model.Query) ([]model.PromotionCommission, int64, error) {
	items := make([]model.PromotionCommission, 0)
	db, err := DB()
	if err != nil {
		return items, 0, err
	}
	q.Normalize()
	tx := db.Model(&model.PromotionCommission{}).Where("agent_id = ?", userID)
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return items, 0, err
	}
	err = tx.Order("created_at DESC, id DESC").Offset(q.Offset()).Limit(q.PageSize).Find(&items).Error
	return items, total, err
}

// Financial operations share billing's user-row mutex. Multi-user operations
// lock IDs in ascending order before locking any promotion account or card.
func lockPromotionUsers(tx *gorm.DB, ids ...string) (map[string]model.User, error) {
	sort.Strings(ids)
	users := make([]model.User, 0, len(ids))
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", ids).Order("id ASC").Find(&users).Error; err != nil {
		return nil, err
	}
	result := make(map[string]model.User, len(users))
	for _, user := range users {
		result[user.ID] = user
	}
	return result, nil
}

func lockPromotionAccount(tx *gorm.DB, userID, at string) (model.PromotionAccount, error) {
	account := model.PromotionAccount{UserID: userID, AgentStatus: "none", CreatedAt: at, UpdatedAt: at}
	if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoNothing: true}).Create(&account).Error; err != nil {
		return account, err
	}
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, "user_id = ?", userID).Error
	return account, err
}

func promotionPhoneVerified(account model.PromotionAccount) bool {
	return account.Phone != nil && strings.TrimSpace(*account.Phone) != "" && account.PhoneVerifiedAt != ""
}

func canAddPromotionCredits(user model.User, amount int) bool {
	return amount >= 0 && validBillingBalance(user) && amount <= math.MaxInt-user.Credits
}

func addPromotionCredits(tx *gorm.DB, user *model.User, amount int, kind, relatedID, remark, at string) error {
	if !canAddPromotionCredits(*user, amount) {
		return ErrPromotionCredits
	}
	user.Credits += amount
	if err := saveBillingBalance(tx, *user, at); err != nil {
		return err
	}
	return createPromotionLog(tx, *user, amount, kind, relatedID, remark, at)
}

func createPromotionLog(tx *gorm.DB, user model.User, amount int, kind, relatedID, remark, at string) error {
	return tx.Create(&model.CreditLog{
		ID: "credit-" + uuid.NewString(), UserID: user.ID, Type: model.CreditLogType(kind),
		Amount: amount, Balance: user.Credits, FrozenBalance: user.FrozenCredits,
		RelatedID: relatedID, Remark: remark, CreatedAt: at,
	}).Error
}

func samePromotionTransfer(a, b model.PromotionTransfer) bool {
	return a.ID == b.ID && a.AgentID == b.AgentID && a.CustomerID == b.CustomerID && a.Credits == b.Credits
}

func promotionWriteError(err error) error {
	if errors.Is(err, gorm.ErrDuplicatedKey) || isPostgresError(err, "23505") {
		return ErrPromotionConflict
	}
	return err
}
