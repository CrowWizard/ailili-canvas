package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

// ModelBilling represents one logical shared-channel inference. A nil receiver
// deliberately represents BYOK and never reads prices or changes an account.
// Database row locks, rather than this local mutex, protect cross-process retries.
type ModelBilling struct {
	Charge model.BillingCharge
	mu     sync.Mutex
}

func BeginModelBilling(userID, modelName, endpoint string, body []byte, contentType string) (*ModelBilling, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil, safeMessageError{message: "请先登录后使用共享模型"}
	}
	price, err := GetModelPrice(modelName)
	if err != nil {
		return nil, err
	}
	request, reserved, err := QuoteModelBilling(price, body, contentType)
	if err != nil {
		return nil, err
	}
	pricingJSON, err := json.Marshal(price)
	if err != nil {
		return nil, err
	}
	requestJSON, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	timestamp := now()
	charge, err := repository.ReserveBillingCharge(model.BillingCharge{
		ID: newID("billing"), UserID: userID, Model: price.Model, Type: price.Type,
		Endpoint: endpoint, ReservedCredits: reserved,
		PricingJSON: string(pricingJSON), RequestJSON: string(requestJSON),
		CreatedAt: timestamp, UpdatedAt: timestamp,
	})
	if err != nil {
		return nil, billingServiceError(err)
	}
	return &ModelBilling{Charge: charge}, nil
}

func LoadModelBilling(id string) (*ModelBilling, error) {
	charge, err := repository.GetBillingCharge(strings.TrimSpace(id))
	if err != nil {
		return nil, billingServiceError(err)
	}
	return &ModelBilling{Charge: charge}, nil
}

func (billing *ModelBilling) ID() string {
	if billing == nil {
		return ""
	}
	billing.mu.Lock()
	defer billing.mu.Unlock()
	return billing.Charge.ID
}

// Credits reports a committed actual debit, never a reservation or pending due.
func (billing *ModelBilling) Credits() int {
	if billing == nil {
		return 0
	}
	billing.mu.Lock()
	defer billing.mu.Unlock()
	if billing.Charge.Status != model.BillingSettled {
		return 0
	}
	return billing.Charge.ActualCredits
}

func (billing *ModelBilling) Settle(usage model.BillingUsage) error {
	return billing.settleUsage(usage, "")
}

func (billing *ModelBilling) settleUsage(usage model.BillingUsage, reason string) error {
	if billing == nil {
		return nil
	}
	billing.mu.Lock()
	defer billing.mu.Unlock()
	charge, err := repository.GetBillingCharge(billing.Charge.ID)
	if err != nil {
		return billingServiceError(err)
	}
	billing.Charge = charge
	if charge.Status == model.BillingSettled || charge.Status == model.BillingRefunded {
		return nil
	}
	// A later automatic callback must not replace previously established usage.
	if charge.Status == model.BillingAwaitingPayment && reason == "" {
		if json.Unmarshal([]byte(charge.UsageJSON), &usage) != nil {
			return safeMessageError{message: "账单已待补款，但用量快照异常，请管理员核对"}
		}
	}
	if billingUsesRequest(charge) {
		if err := validateBillingUsage(usage); err != nil {
			return billing.holdUnavailableUsage("缺少成功确认，预授权已保留，需管理员核对", "")
		}
		usage, err = billingConfirmedUsage(charge, usage)
		if err != nil {
			return billing.holdUnavailableUsage("账单请求快照异常，需管理员核对", "")
		}
	}
	usageJSON, err := json.Marshal(usage)
	if err != nil {
		return billing.holdUnavailableUsage("供应商用量无法保存，预授权已保留，需管理员核对", "")
	}
	var price model.ModelCost
	var request model.BillingRequest
	if json.Unmarshal([]byte(charge.PricingJSON), &price) != nil ||
		json.Unmarshal([]byte(charge.RequestJSON), &request) != nil {
		return billing.holdUnavailableUsage("账单计价快照异常，需管理员核对", string(usageJSON))
	}
	actual, err := CalculateModelBilling(price, request, usage)
	if err != nil {
		return billing.holdUnavailableUsage("供应商用量缺失或无效，预授权已保留，需管理员核对", string(usageJSON))
	}
	charge, err = repository.SettleBillingCharge(charge.ID, string(usageJSON), actual, reason, now())
	if err != nil {
		return billingServiceError(err)
	}
	billing.Charge = charge
	if charge.Status == model.BillingAwaitingPayment {
		return billingServiceError(repository.ErrBillingAwaitingPayment)
	}
	return nil
}

func (billing *ModelBilling) SettleResponse(payload []byte, contentType string) error {
	if billing == nil {
		return nil
	}
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") || bytes.HasPrefix(bytes.TrimSpace(payload), []byte("data:")) || bytes.HasPrefix(bytes.TrimSpace(payload), []byte("event:")) {
		billing.mu.Lock()
		kind := billing.Charge.Type
		billing.mu.Unlock()
		capture := NewBillingUsageCapture(kind)
		_, _ = capture.Write(payload)
		return billing.SettleCapture(capture)
	}
	billing.mu.Lock()
	charge := billing.Charge
	billing.mu.Unlock()
	if charge.Status == model.BillingSettled || charge.Status == model.BillingRefunded || charge.Status == model.BillingAwaitingPayment {
		return billing.Settle(model.BillingUsage{})
	}
	usage, err := billingResponseUsage(charge, payload, contentType)
	return billing.settleResponseUsage(usage, err)
}

// SettleCapture is called only after the upstream copy/conversion completed.
// Transport failures must hold the reservation without attempting local fallback.
func (billing *ModelBilling) SettleCapture(capture *BillingUsageCapture) error {
	if billing == nil {
		return nil
	}
	billing.mu.Lock()
	charge := billing.Charge
	billing.mu.Unlock()
	if charge.Status == model.BillingSettled || charge.Status == model.BillingRefunded || charge.Status == model.BillingAwaitingPayment {
		return billing.Settle(model.BillingUsage{})
	}
	usage, err := billingCaptureUsage(charge, capture)
	return billing.settleResponseUsage(usage, err)
}

func (billing *ModelBilling) settleResponseUsage(usage model.BillingUsage, err error) error {
	if err == nil {
		return billing.Settle(usage)
	}
	billing.mu.Lock()
	defer billing.mu.Unlock()
	usageJSON, _ := json.Marshal(usage)
	return billing.holdUnavailableUsage("供应商未返回可靠用量，预授权已保留，需管理员核对", string(usageJSON))
}

func billingResponseUsage(charge model.BillingCharge, payload []byte, contentType string) (model.BillingUsage, error) {
	if billingUsesRequest(charge) {
		if !billingResponseCompleted(charge.Type, payload, contentType) {
			return model.BillingUsage{}, errBillingUsageMissing
		}
		return billingConfirmedUsage(charge, model.BillingUsage{})
	}
	usage, err := ParseBillingUsage(charge.Type, payload, contentType)
	if err == nil || charge.Type != model.AIModelTypeText {
		return usage, err
	}
	root, parseErr := billingJSONObject(payload)
	if parseErr != nil || billingHasUsage(root) {
		return usage, err
	}
	return estimateTextBillingUsage(charge, payload)
}

func billingCaptureUsage(charge model.BillingCharge, capture *BillingUsageCapture) (model.BillingUsage, error) {
	if capture == nil {
		return model.BillingUsage{}, errBillingUsageMissing
	}
	if billingUsesRequest(charge) {
		return billingRequestedCaptureUsage(charge, capture)
	}
	usage, err := capture.Usage()
	if err == nil || charge.Type != model.AIModelTypeText || capture.hasUsage {
		return usage, err
	}
	payload, err := capture.textResponse()
	if err != nil {
		return usage, err
	}
	return estimateTextBillingUsage(charge, payload)
}

func estimateTextBillingUsage(charge model.BillingCharge, payload []byte) (model.BillingUsage, error) {
	var request struct {
		EstimatedInputTokens *int64 `json:"estimatedInputTokens"`
	}
	if json.Unmarshal([]byte(charge.RequestJSON), &request) != nil || request.EstimatedInputTokens == nil || *request.EstimatedInputTokens < 0 {
		return model.BillingUsage{}, errors.New("账单缺少可靠的输入 Token 估算快照")
	}
	output, err := EstimateBillingOutputTokens(charge.Model, payload)
	if err != nil {
		return model.BillingUsage{}, err
	}
	input := *request.EstimatedInputTokens
	if output < 0 || input > int64(^uint64(0)>>1)-output {
		return model.BillingUsage{}, errors.New("估算 Token 用量溢出")
	}
	usage := model.BillingUsage{Estimated: true, InputTokens: input, OutputTokens: output, TotalTokens: input + output}
	return usage, validateBillingUsage(usage)
}

// holdUnavailableUsage is called with mu held. The error is returned after the
// hold commits, so a missing-usage response can never look like a free success.
func (billing *ModelBilling) holdUnavailableUsage(reason, usageJSON string) error {
	charge, err := repository.HoldBillingCharge(billing.Charge.ID, reason, now(), usageJSON)
	if err != nil {
		return billingServiceError(err)
	}
	billing.Charge = charge
	if charge.Status == model.BillingSettled || charge.Status == model.BillingRefunded {
		return nil
	}
	if charge.Status == model.BillingAwaitingPayment {
		return billingServiceError(repository.ErrBillingAwaitingPayment)
	}
	return safeMessageError{message: reason}
}

func (billing *ModelBilling) Refund(reason string) error {
	if billing == nil {
		return nil
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return safeMessageError{message: "退款必须填写明确失败原因"}
	}
	billing.mu.Lock()
	defer billing.mu.Unlock()
	charge, err := repository.RefundBillingCharge(billing.Charge.ID, reason, now())
	if err != nil {
		return billingServiceError(err)
	}
	billing.Charge = charge
	return nil
}

func (billing *ModelBilling) Hold(reason string) error {
	if billing == nil {
		return nil
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "供应商结果未确认，预授权已保留，需管理员核对"
	}
	billing.mu.Lock()
	defer billing.mu.Unlock()
	charge, err := repository.HoldBillingCharge(billing.Charge.ID, reason, now(), "")
	if err != nil {
		return billingServiceError(err)
	}
	billing.Charge = charge
	return nil
}

func ListBillingCharges(ctx context.Context, q model.Query, status string, admin bool) (model.BillingChargeList, error) {
	actor, err := billingActor(ctx, admin)
	if err != nil {
		return model.BillingChargeList{}, err
	}
	status = strings.TrimSpace(status)
	if !validBillingStatusFilter(status) {
		return model.BillingChargeList{}, safeMessageError{message: "账单状态无效"}
	}
	userID := actor.ID
	if admin {
		userID = ""
	}
	items, total, err := repository.ListBillingCharges(q, status, userID)
	if err != nil {
		return model.BillingChargeList{}, billingServiceError(err)
	}
	return model.BillingChargeList{Items: items, Total: int(total)}, nil
}

func ResolveBillingCharge(ctx context.Context, id string, usage *model.BillingUsage, refund bool, reason string) (model.BillingCharge, error) {
	if _, err := billingActor(ctx, true); err != nil {
		return model.BillingCharge{}, err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return model.BillingCharge{}, safeMessageError{message: "人工处理账单必须填写原因"}
	}
	billing, err := LoadModelBilling(id)
	if err != nil {
		return model.BillingCharge{}, err
	}
	charge := billing.Charge
	if refund {
		if charge.Status == model.BillingSettled {
			return charge, safeMessageError{message: "账单已结算，不能按未完成调用退款"}
		}
		billing.Charge, err = repository.RefundAdminBillingCharge(charge.ID, reason, now())
		err = billingServiceError(err)
		if err == nil && billing.Charge.Status != model.BillingRefunded {
			err = safeMessageError{message: "账单已被其他请求结算，未重复退款"}
		}
		return billing.Charge, err
	}
	if charge.Status == model.BillingRefunded {
		return charge, safeMessageError{message: "账单已退款，不能重复结算"}
	}
	if charge.Status == model.BillingSettled {
		return charge, nil
	}
	if usage == nil {
		if charge.Status != model.BillingAwaitingPayment || charge.UsageJSON == "" {
			return charge, safeMessageError{message: "结算需要填写供应商确认的实际用量"}
		}
		usage = &model.BillingUsage{}
		if json.Unmarshal([]byte(charge.UsageJSON), usage) != nil {
			return charge, safeMessageError{message: "已保存的实际用量异常，请重新填写确认用量"}
		}
	}
	err = billing.settleUsage(*usage, reason)
	if err == nil && billing.Charge.Status != model.BillingSettled {
		err = safeMessageError{message: "账单已被其他请求退款，未重复结算"}
	}
	return billing.Charge, err
}

type UserFrozenCleanupPreview struct {
	Total    int                     `json:"total"`
	Eligible int                     `json:"eligible"`
	Credits  int                     `json:"credits"`
	Charges  []UserFrozenCleanupItem `json:"charges"`
}
type UserFrozenCleanupItem struct {
	ID       string              `json:"id"`
	Status   model.BillingStatus `json:"status"`
	Credits  int                 `json:"credits"`
	Eligible bool                `json:"eligible"`
	Reason   string              `json:"reason,omitempty"`
}

func PreviewUserFrozenCleanup(ctx context.Context, userID string) (UserFrozenCleanupPreview, error) {
	user, exists, err := repository.GetUserByID(userID)
	if err != nil {
		return UserFrozenCleanupPreview{}, err
	} else if !exists {
		return UserFrozenCleanupPreview{}, errors.New("用户不存在")
	}
	if _, err := billingActor(ctx, true); err != nil {
		return UserFrozenCleanupPreview{}, err
	}
	charges, err := repository.ListUserFrozenBillingCharges(userID)
	if err != nil {
		return UserFrozenCleanupPreview{}, err
	}
	preview := UserFrozenCleanupPreview{Total: len(charges), Credits: user.FrozenCredits, Charges: make([]UserFrozenCleanupItem, 0, len(charges))}
	if user.FrozenCredits > 0 {
		preview.Eligible = 1
	}
	for _, charge := range charges {
		item := UserFrozenCleanupItem{ID: charge.ID, Status: charge.Status, Credits: charge.ReservedCredits}
		item.Eligible = true
		preview.Charges = append(preview.Charges, item)
	}
	return preview, nil
}

func CleanupUserFrozenCredits(ctx context.Context, userID, code string) (UserFrozenCleanupPreview, error) {
	admin, err := billingActor(ctx, true)
	if err != nil {
		return UserFrozenCleanupPreview{}, err
	}
	if err := VerifyAdminPhoneCode(ctx, admin.ID, code); err != nil {
		return UserFrozenCleanupPreview{}, err
	}
	if _, exists, err := repository.GetUserByID(userID); err != nil {
		return UserFrozenCleanupPreview{}, err
	} else if !exists {
		return UserFrozenCleanupPreview{}, errors.New("用户不存在")
	}
	releasedReason := "管理员 " + admin.ID + " 短信验证后批量清理当前用户全部冻结"
	charges, err := repository.CleanupUserFrozenBillingCharges(userID, now(), releasedReason)
	if err != nil {
		return UserFrozenCleanupPreview{}, billingServiceError(err)
	}
	preview := UserFrozenCleanupPreview{Total: len(charges), Credits: 0, Charges: make([]UserFrozenCleanupItem, 0, len(charges))}
	for _, charge := range charges {
		preview.Charges = append(preview.Charges, UserFrozenCleanupItem{ID: charge.ID, Status: charge.Status, Credits: charge.ReservedCredits, Reason: "已解除冻结"})
	}
	return preview, nil
}

func ManualUnfreezeBilling(ctx context.Context, id, reason string) (model.BillingCharge, error) {
	if _, err := billingActor(ctx, true); err != nil {
		return model.BillingCharge{}, err
	}
	charge, err := repository.ManualUnfreezeBillingCharge(strings.TrimSpace(id), now(), reason)
	if err != nil {
		return charge, billingServiceError(err)
	}
	return charge, nil
}

func billingActor(ctx context.Context, requireAdmin bool) (model.User, error) {
	auth, ok := UserFromContext(ctx)
	if !ok || strings.TrimSpace(auth.ID) == "" {
		return model.User{}, safeMessageError{message: "请先登录"}
	}
	actor, exists, err := repository.GetUserByID(auth.ID)
	if err != nil {
		return model.User{}, err
	}
	if !exists || actor.Status == model.UserStatusBan {
		return model.User{}, safeMessageError{message: "登录账号无效或已被禁用"}
	}
	if requireAdmin && actor.Role != model.UserRoleAdmin {
		return model.User{}, safeMessageError{message: "仅管理员可以查看或处理全部账单"}
	}
	return actor, nil
}

func validBillingStatusFilter(status string) bool {
	switch model.BillingStatus(status) {
	case "", "frozen", model.BillingReserved, model.BillingAwaitingUsage, model.BillingAwaitingPayment,
		model.BillingSettled, model.BillingRefunded:
		return true
	default:
		return false
	}
}

func billingServiceError(err error) error {
	switch {
	case errors.Is(err, repository.ErrBillingAlreadySettled):
		return safeMessageError{message: "账单已结算，不能按冻结退款"}
	case errors.Is(err, repository.ErrBillingVideoRefundUnsafe):
		return safeMessageError{message: "视频仍在处理、已成功或结果未确认，不能解除冻结；仅关联视频均明确失败且无结果时可解除"}
	case errors.Is(err, repository.ErrBillingUserNotFound):
		return safeMessageError{message: "用户不存在"}
	case errors.Is(err, repository.ErrBillingNotFound):
		return safeMessageError{message: "账单不存在"}
	case errors.Is(err, repository.ErrBillingInsufficientCredits):
		return safeMessageError{message: "可用算力点不足，无法预授权，请先补足余额"}
	case errors.Is(err, repository.ErrBillingTooYoung):
		return safeMessageError{message: "账单创建未满一小时，暂不能手动解除冻结"}
	case errors.Is(err, repository.ErrBillingAwaitingPayment):
		return safeMessageError{message: "存在待补款账单，预授权仍保留，请补足余额后联系管理员结算"}
	case errors.Is(err, repository.ErrBillingBalanceBelowFrozen):
		return safeMessageError{message: "余额不能低于已冻结的算力点"}
	case errors.Is(err, repository.ErrBillingInvariant):
		return safeMessageError{message: "账单余额状态异常，请联系管理员核对"}
	default:
		return err
	}
}
