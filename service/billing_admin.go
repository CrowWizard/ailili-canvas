package service

import (
	"context"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
)

type adminVideoResult struct {
	ID string `json:"id"`
	Status string `json:"status"`
	ProviderStatus string `json:"providerStatus"`
	Result string `json:"result"`
	Progress int `json:"progress"`
	HasVideo bool `json:"hasVideo"`
	UpdatedAt string `json:"updatedAt"`
}

type adminBillingCharge struct {
	repository.BillingAdminDetails
	VideoTasks []adminVideoResult `json:"videoTasks"`
	RefundAllowed bool `json:"refundAllowed"`
	RefundBlockedReason string `json:"refundBlockedReason,omitempty"`
}

type adminCreditLog struct {
	model.CreditLog
	Billing *adminCreditBilling `json:"billing,omitempty"`
}

type adminCreditBilling struct {
	ID string `json:"id"`
	Type model.AIModelType `json:"type"`
	Status model.BillingStatus `json:"status"`
	VideoTasks []adminVideoResult `json:"videoTasks"`
}

func ListAdminBillingCharges(ctx context.Context, q model.Query, status string) (any, error) {
	list, err := ListBillingCharges(ctx, q, status, true)
	if err != nil { return nil, err }
	ids := make([]string, 0, len(list.Items))
	for _, bill := range list.Items { ids = append(ids, bill.ID) }
	details, err := adminBillingDetails(ids)
	if err != nil { return nil, err }
	items := make([]adminBillingCharge, 0, len(ids))
	for _, id := range ids { items = append(items, details[id]) }
	return struct { Items []adminBillingCharge `json:"items"`; Total int `json:"total"` }{items, list.Total}, nil
}

func ListAdminCreditLogs(ctx context.Context, q model.Query) (any, error) {
	if _, err := billingActor(ctx, true); err != nil { return nil, err }
	list, err := ListCreditLogs(q)
	if err != nil { return nil, err }
	ids := make([]string, 0, len(list.Items))
	for _, log := range list.Items {
		if log.RelatedID != "" && (log.Type == model.CreditLogTypeAIFreeze || log.Type == model.CreditLogTypeAIUnfreeze || log.Type == model.CreditLogTypeAIRefund || log.Type == model.CreditLogTypeAIConsume) {
			ids = append(ids, log.RelatedID)
		}
	}
	details, err := adminBillingDetails(ids)
	if err != nil { return nil, err }
	items := make([]adminCreditLog, 0, len(list.Items))
	for _, log := range list.Items {
		item := adminCreditLog{CreditLog: log}
		if bill, ok := details[log.RelatedID]; ok && bill.UserID == log.UserID { item.Billing = &adminCreditBilling{ID: bill.ID, Type: bill.Type, Status: bill.Status, VideoTasks: bill.VideoTasks} }
		items = append(items, item)
	}
	return struct { Items []adminCreditLog `json:"items"`; Total int `json:"total"` }{items, list.Total}, nil
}

func adminBillingDetails(ids []string) (map[string]adminBillingCharge, error) {
	bills, tasks, err := repository.BillingDetailsByIDs(ids)
	if err != nil { return nil, err }
	byBill := make(map[string][]model.VideoTask)
	for _, task := range tasks { byBill[task.BillingID] = append(byBill[task.BillingID], task) }
	result := make(map[string]adminBillingCharge, len(bills))
	for _, bill := range bills {
		item := adminBillingCharge{BillingAdminDetails: bill, VideoTasks: make([]adminVideoResult, 0)}
		for _, task := range byBill[bill.ID] {
			if task.UserID != bill.UserID { continue }
			item.VideoTasks = append(item.VideoTasks, adminVideoResult{ID: task.ID, Status: task.Status, ProviderStatus: task.ProviderStatus, Result: adminVideoOutcome(task), Progress: task.Progress, HasVideo: strings.TrimSpace(task.VideoURL) != "" || strings.TrimSpace(task.StorageKey) != "", UpdatedAt: task.UpdatedAt})
		}
		switch {
		case bill.Status == model.BillingSettled: item.RefundBlockedReason = "账单已结算，不能按冻结退款"
		case bill.Status == model.BillingRefunded: item.RefundBlockedReason = "已解除冻结"
		case bill.Type == model.AIModelTypeVideo && !repository.AdminVideoRefundAllowed(bill.BillingCharge, byBill[bill.ID]): item.RefundBlockedReason = "仅关联视频均明确失败且无视频结果时可解除；处理中、成功或结果未知请先核对，不可直接解冻"
		default: item.RefundAllowed = true
		}
		result[bill.ID] = item
	}
	return result, nil
}

func adminVideoOutcome(task model.VideoTask) string {
	// Provider success remains success even while storage or billing is pending.
	outcome := strings.TrimSpace(firstVideoTaskValue(task.ProviderStatus, task.Status))
	if IsCompletedVideoTaskStatus(outcome) { return "success" }
	if IsFailedVideoTaskStatus(outcome) { return "failed" }
	if strings.TrimSpace(task.VideoURL) != "" || strings.TrimSpace(task.StorageKey) != "" { return "success" }
	if outcome == "" { return "unknown" }
	if NormalizeVideoTaskStatus(outcome) == "queued" && task.UpstreamTaskID == "" && task.UpstreamVideoID == "" { return "not_accepted" }
	switch NormalizeVideoTaskStatus(outcome) {
	case "queued", "processing": return "processing"
	default: return "unknown"
	}
}
