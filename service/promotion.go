package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

const maxPromotionCredits = 1_000_000_000

func promotionSettings() (model.PromotionSettings, error) {
	settings, err := repository.GetPromotionSettings()
	if err == nil && settings.ID == 0 {
		settings = model.PromotionSettings{ID: 1, InviteReward: 100, CheckInReward: 10, CommissionBPS: 1000}
	}
	return settings, err
}

func promotionDay() string {
	return time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("2006-01-02")
}

func promotionSMSEnabled(s model.PromotionSettings) bool {
	return s.AliyunAccessKeyID != "" && s.AliyunAccessKeySecret != "" && s.AliyunSignName != "" && s.AliyunTemplateCode != ""
}

func GetPromotion(userID string) (model.PromotionOverview, error) {
	s, err := promotionSettings()
	if err != nil {
		return model.PromotionOverview{}, err
	}
	user, ok, err := repository.GetUserByID(userID)
	if err != nil {
		return model.PromotionOverview{}, err
	}
	if !ok {
		return model.PromotionOverview{}, promotionError(repository.ErrBillingUserNotFound)
	}
	account, err := repository.GetPromotionAccount(userID)
	if err != nil {
		return model.PromotionOverview{}, err
	}
	count, checked, commission, err := repository.PromotionStats(userID, promotionDay())
	return model.PromotionOverview{
		AffCode: user.AffCode, InviteCount: count, Account: account, CheckedIn: checked, CommissionCredits: commission,
		Settings: model.PublicPromotionSettings{InviteReward: s.InviteReward, CheckInReward: s.CheckInReward, CommissionBPS: s.CommissionBPS, PurchaseURL: s.PurchaseURL, SMSEnabled: promotionSMSEnabled(s)},
	}, err
}

func PromotionCheckIn(userID string) (model.DailyCheckIn, error) {
	s, err := promotionSettings()
	if err != nil {
		return model.DailyCheckIn{}, err
	}
	row, err := repository.CheckIn(userID, promotionDay(), s.CheckInReward, now())
	return row, promotionError(err)
}

func PromotionApplyAgent(userID, application string) (model.PromotionAccount, error) {
	application = strings.TrimSpace(application)
	if application == "" || utf8.RuneCountInString(application) > 1000 {
		return model.PromotionAccount{}, safeMessageError{message: "请填写代理申请说明，最多 1000 字"}
	}
	row, err := repository.ApplyAgent(userID, application, now())
	return row, promotionError(err)
}

func PromotionReviewAgent(userID, status, remark string, rate int) (model.PromotionAccount, error) {
	userID, remark = strings.TrimSpace(userID), strings.TrimSpace(remark)
	if userID == "" || (status != "approved" && status != "rejected") || rate < 0 || rate > 10000 || utf8.RuneCountInString(remark) > 1000 {
		return model.PromotionAccount{}, safeMessageError{message: "请检查审核状态、审核说明和返佣比例"}
	}
	row, err := repository.ReviewAgent(userID, status, remark, rate, now())
	return row, promotionError(err)
}

func PromotionCustomers(userID string, q model.Query) (map[string]any, error) {
	items, total, err := repository.ListPromotionCustomers(userID, q)
	return map[string]any{"items": items, "total": total}, promotionError(err)
}

func PromotionAgents(q model.Query) (map[string]any, error) {
	items, total, err := repository.ListAgentApplications(q)
	return map[string]any{"items": items, "total": total}, err
}

func PromotionCommissions(userID string, q model.Query) (map[string]any, error) {
	items, total, err := repository.ListPromotionCommissions(userID, q)
	return map[string]any{"items": items, "total": total}, promotionError(err)
}

func PromotionTransfer(userID, customerID, requestID string, credits int) (model.PromotionTransfer, error) {
	customerID, requestID = strings.TrimSpace(customerID), strings.TrimSpace(requestID)
	if customerID == "" || customerID == userID || requestID == "" || len(requestID) > 100 || credits <= 0 || credits > maxPromotionCredits {
		return model.PromotionTransfer{}, safeMessageError{message: "请选择直属客户，填写有效转账编号和正整数积分"}
	}
	row, err := repository.TransferPromotionCredits(userID, customerID, requestID, credits, now())
	return row, promotionError(err)
}

func AdminPromotionSettings() (map[string]any, error) {
	s, err := promotionSettings()
	if err != nil {
		return nil, err
	}
	configured := promotionSMSEnabled(s)
	s.AliyunAccessKeySecret = ""
	return map[string]any{"inviteReward": s.InviteReward, "checkInReward": s.CheckInReward, "commissionBps": s.CommissionBPS, "purchaseUrl": s.PurchaseURL, "aliyunAccessKeyId": s.AliyunAccessKeyID, "aliyunAccessKeySecret": "", "aliyunSignName": s.AliyunSignName, "aliyunTemplateCode": s.AliyunTemplateCode, "smsConfigured": configured, "updatedAt": s.UpdatedAt}, nil
}

func SavePromotionSettings(s model.PromotionSettings) (map[string]any, error) {
	if s.InviteReward < 0 || s.InviteReward > maxPromotionCredits || s.CheckInReward < 0 || s.CheckInReward > maxPromotionCredits || s.CommissionBPS < 0 || s.CommissionBPS > 10000 {
		return nil, safeMessageError{message: "奖励必须为 0 至 10 亿的整数积分，返佣比例须在 0% 至 100% 之间"}
	}
	s.PurchaseURL = strings.TrimSpace(s.PurchaseURL)
	if s.PurchaseURL != "" {
		u, err := url.Parse(s.PurchaseURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(s.PurchaseURL) > 2000 {
			return nil, safeMessageError{message: "购卡地址必须是有效的 HTTPS 链接"}
		}
	}
	old, err := promotionSettings()
	if err != nil {
		return nil, err
	}
	s.AliyunAccessKeyID = strings.TrimSpace(s.AliyunAccessKeyID)
	s.AliyunAccessKeySecret = strings.TrimSpace(s.AliyunAccessKeySecret)
	s.AliyunSignName = strings.TrimSpace(s.AliyunSignName)
	s.AliyunTemplateCode = strings.TrimSpace(s.AliyunTemplateCode)
	if s.AliyunAccessKeySecret == "" {
		s.AliyunAccessKeySecret = old.AliyunAccessKeySecret
	}
	if len(s.AliyunAccessKeyID) > 256 || len(s.AliyunAccessKeySecret) > 512 || len(s.AliyunSignName) > 256 || len(s.AliyunTemplateCode) > 256 {
		return nil, safeMessageError{message: "短信配置字段过长"}
	}
	s.ID, s.UpdatedAt = 1, now()
	if err := repository.SavePromotionSettings(s); err != nil {
		return nil, err
	}
	return AdminPromotionSettings()
}

func PromotionCreateCards(count, credits int, batch string) (map[string]any, error) {
	batch = strings.TrimSpace(batch)
	if count <= 0 || count > 1000 || credits <= 0 || credits > maxPromotionCredits || utf8.RuneCountInString(batch) > 80 {
		return nil, safeMessageError{message: "每批生成 1 至 1000 张，面额为 1 至 10 亿积分，批次名称最多 80 字"}
	}
	if batch == "" {
		batch = newID("batch")
	}
	cards := make([]model.RechargeCard, 0, count)
	codes := make([]string, 0, count)
	at := now()
	for range count {
		var random [24]byte
		if _, err := rand.Read(random[:]); err != nil {
			return nil, err
		}
		code := strings.ToUpper(hex.EncodeToString(random[:]))
		codes = append(codes, code)
		cards = append(cards, model.RechargeCard{ID: newID("recharge"), CodeHash: promotionCardHash(code), Batch: batch, Credits: credits, CreatedAt: at})
	}
	if err := repository.CreateRechargeCards(cards); err != nil {
		return nil, err
	}
	return map[string]any{"codes": codes, "batch": batch}, nil
}

func promotionCardHash(code string) string {
	sum := sha256.Sum256([]byte(strings.ToUpper(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}

func PromotionRedeem(userID, code string) (model.RechargeCard, error) {
	code = strings.TrimSpace(code)
	if len(code) != 48 {
		return model.RechargeCard{}, safeMessageError{message: "请输入有效的 48 位充值卡密"}
	}
	if _, err := hex.DecodeString(code); err != nil {
		return model.RechargeCard{}, safeMessageError{message: "充值卡密格式不正确"}
	}
	card, err := repository.RedeemRechargeCard(userID, promotionCardHash(code), now())
	return card, promotionError(err)
}

func promotionError(err error) error {
	if err == nil {
		return nil
	}
	message := ""
	switch {
	case errors.Is(err, repository.ErrPromotionInvite):
		message = "邀请码无效或邀请人账号不可用"
	case errors.Is(err, repository.ErrPromotionPhone):
		message = "请先完成手机验证"
	case errors.Is(err, repository.ErrPromotionDuplicateCheckIn):
		message = "今天已签到，请明天再来"
	case errors.Is(err, repository.ErrPromotionAgent):
		message = "仅审核通过的代理商可使用此功能"
	case errors.Is(err, repository.ErrPromotionCustomer):
		message = "只能向自己直接邀请的有效客户转币"
	case errors.Is(err, repository.ErrPromotionCredits):
		message = "可用积分不足或积分超出允许范围"
	case errors.Is(err, repository.ErrPromotionCard):
		message = "充值卡不存在或已被使用"
	case errors.Is(err, repository.ErrPromotionConflict):
		message = "该转账编号已用于其他操作，请刷新后重试"
	case errors.Is(err, repository.ErrPromotionApplication):
		message = "申请状态已改变，请刷新后重试"
	case errors.Is(err, repository.ErrBillingUserNotFound):
		message = "用户不存在"
	}
	if message != "" {
		return safeMessageError{message: message}
	}
	return err
}
