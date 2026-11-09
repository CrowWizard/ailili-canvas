package service

import (
	"context"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

type adminAIResult struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Endpoint       string `json:"endpoint,omitempty"`
	Model          string `json:"model,omitempty"`
	Status         int    `json:"status,omitempty"`
	Result         string `json:"result"`
	Response       string `json:"response,omitempty"`
	Error          string `json:"error,omitempty"`
	ProviderStatus string `json:"providerStatus,omitempty"`
	Progress       int    `json:"progress,omitempty"`
	HasVideo       bool   `json:"hasVideo,omitempty"`
	UpdatedAt      string `json:"updatedAt"`
}

type adminBillingCharge struct {
	repository.BillingAdminDetails
	AIResults           []adminAIResult `json:"aiResults"`
	RefundAllowed       bool            `json:"refundAllowed"`
	RefundBlockedReason string          `json:"refundBlockedReason,omitempty"`
}

type adminCreditLog struct {
	model.CreditLog
	Billing *adminCreditBilling `json:"billing,omitempty"`
}

type adminCreditBilling struct {
	ID        string              `json:"id"`
	Type      model.AIModelType   `json:"type"`
	Status    model.BillingStatus `json:"status"`
	AIResults []adminAIResult     `json:"aiResults"`
}

func ListAdminBillingCharges(ctx context.Context, q model.Query, status string) (any, error) {
	list, err := ListBillingCharges(ctx, q, status, true)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(list.Items))
	for _, bill := range list.Items {
		ids = append(ids, bill.ID)
	}
	details, err := adminBillingDetails(ids)
	if err != nil {
		return nil, err
	}
	items := make([]adminBillingCharge, 0, len(ids))
	for _, id := range ids {
		items = append(items, details[id])
	}
	return struct {
		Items []adminBillingCharge `json:"items"`
		Total int                  `json:"total"`
	}{items, list.Total}, nil
}

func ListAdminCreditLogs(ctx context.Context, q model.Query) (any, error) {
	if _, err := billingActor(ctx, true); err != nil {
		return nil, err
	}
	list, err := ListCreditLogs(q)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(list.Items))
	for _, log := range list.Items {
		if log.RelatedID != "" && (log.Type == model.CreditLogTypeAIFreeze || log.Type == model.CreditLogTypeAIUnfreeze || log.Type == model.CreditLogTypeAIRefund || log.Type == model.CreditLogTypeAIConsume || log.Type == model.CreditLogTypeAISettle) {
			ids = append(ids, log.RelatedID)
		}
	}
	details, err := adminBillingDetails(ids)
	if err != nil {
		return nil, err
	}
	items := make([]adminCreditLog, 0, len(list.Items))
	for _, log := range list.Items {
		item := adminCreditLog{CreditLog: log}
		if bill, ok := details[log.RelatedID]; ok && bill.UserID == log.UserID {
			item.Billing = &adminCreditBilling{ID: bill.ID, Type: bill.Type, Status: bill.Status, AIResults: bill.AIResults}
		}
		items = append(items, item)
	}
	return struct {
		Items []adminCreditLog `json:"items"`
		Total int              `json:"total"`
	}{items, list.Total}, nil
}

func adminBillingDetails(ids []string) (map[string]adminBillingCharge, error) {
	bills, tasks, err := repository.BillingDetailsByIDs(ids)
	if err != nil {
		return nil, err
	}
	logs, err := repository.ListAICallLogsByBillingIDs(ids)
	if err != nil {
		return nil, err
	}
	byBillTasks := make(map[string][]model.VideoTask)
	for _, task := range tasks {
		byBillTasks[task.BillingID] = append(byBillTasks[task.BillingID], task)
	}
	byBillLogs := make(map[string][]model.AICallLog)
	for _, log := range logs {
		byBillLogs[log.BillingID] = append(byBillLogs[log.BillingID], log)
	}
	result := make(map[string]adminBillingCharge, len(bills))
	for _, bill := range bills {
		item := adminBillingCharge{BillingAdminDetails: bill, AIResults: make([]adminAIResult, 0)}
		for _, log := range byBillLogs[bill.ID] {
			if log.UserID != bill.UserID {
				continue
			}
			item.AIResults = append(item.AIResults, adminAIResult{ID: log.ID, Kind: "request", Endpoint: log.Endpoint, Model: log.Model, Status: log.Status, Result: adminAICallOutcome(log), Response: log.ResponseBody, Error: log.Error, UpdatedAt: log.CreatedAt})
		}
		for _, task := range byBillTasks[bill.ID] {
			if task.UserID != bill.UserID {
				continue
			}
			item.AIResults = append(item.AIResults, adminAIResult{ID: task.ID, Kind: "video", Model: task.Model, Result: adminVideoOutcome(task), ProviderStatus: task.ProviderStatus, Progress: task.Progress, HasVideo: strings.TrimSpace(task.VideoURL) != "" || strings.TrimSpace(task.StorageKey) != "", UpdatedAt: task.UpdatedAt})
		}
		switch {
		case bill.Status == model.BillingSettled:
			item.RefundBlockedReason = "账单已结算，不能按冻结退款"
		case bill.Status == model.BillingRefunded:
			item.RefundBlockedReason = "已解除冻结"
		case bill.Type == model.AIModelTypeVideo && !repository.AdminVideoRefundAllowed(bill.BillingCharge, byBillTasks[bill.ID]):
			item.RefundBlockedReason = "仅关联视频均明确失败且无视频结果时可解除；处理中、成功或结果未知请先核对，不可直接解冻"
		default:
			item.RefundAllowed = true
		}
		result[bill.ID] = item
	}
	return result, nil
}

func adminAICallOutcome(log model.AICallLog) string {
	if log.Status >= 200 && log.Status < 400 {
		return "success"
	}
	if log.Status >= 400 {
		return "failed"
	}
	return "unknown"
}

func adminVideoOutcome(task model.VideoTask) string {
	// Provider success remains success even while storage or billing is pending.
	outcome := strings.TrimSpace(firstVideoTaskValue(task.ProviderStatus, task.Status))
	if IsCompletedVideoTaskStatus(outcome) {
		return "success"
	}
	if IsFailedVideoTaskStatus(outcome) {
		return "failed"
	}
	if strings.TrimSpace(task.VideoURL) != "" || strings.TrimSpace(task.StorageKey) != "" {
		return "success"
	}
	if outcome == "" {
		return "unknown"
	}
	if NormalizeVideoTaskStatus(outcome) == "queued" && task.UpstreamTaskID == "" && task.UpstreamVideoID == "" {
		return "not_accepted"
	}
	switch NormalizeVideoTaskStatus(outcome) {
	case "queued", "processing":
		return "processing"
	default:
		return "unknown"
	}
}
