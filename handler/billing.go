package handler

import (
	"encoding/json"
	"net/http"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func AdminBillingCharges(w http.ResponseWriter, r *http.Request) {
	result, err := service.ListAdminBillingCharges(r.Context(), parseQuery(r), r.URL.Query().Get("status"))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserBillingCharges(w http.ResponseWriter, r *http.Request) {
	result, err := service.ListBillingCharges(r.Context(), parseQuery(r), r.URL.Query().Get("status"), false)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserCredits(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	result, err := service.CurrentUserCredits(r.Context())
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminManualUnfreezeBillingCharge(w http.ResponseWriter, r *http.Request, id string) {
	var request struct {
		Reason string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "解除冻结参数无效")
		return
	}
	charge, err := service.ManualUnfreezeBilling(r.Context(), id, request.Reason)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, charge)
}

func AdminResolveBillingCharge(w http.ResponseWriter, r *http.Request, id string) {
	var request struct {
		Action string              `json:"action"`
		Usage  *model.BillingUsage `json:"usage"`
		Reason string              `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "账单处理参数无效")
		return
	}
	if request.Action != "settle" && request.Action != "refund" {
		Fail(w, "处理操作只能为 settle 或 refund")
		return
	}
	result, err := service.ResolveBillingCharge(r.Context(), id, request.Usage, request.Action == "refund", request.Reason)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminSendPhoneVerification(w http.ResponseWriter, r *http.Request) {
	admin, _ := service.UserFromContext(r.Context())
	if err := service.SendAdminPhoneVerification(r.Context(), admin.ID); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

func AdminVerifyPhone(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "验证码参数无效")
		return
	}
	admin, _ := service.UserFromContext(r.Context())
	if err := service.VerifyAdminPhoneCode(r.Context(), admin.ID, request.Code); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

func AdminUserFrozenPreview(w http.ResponseWriter, r *http.Request, userID string) {
	result, err := service.PreviewUserFrozenCleanup(r.Context(), userID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminUserFrozenCleanup(w http.ResponseWriter, r *http.Request, userID string) {
	var request struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "验证码参数无效")
		return
	}
	result, err := service.CleanupUserFrozenCredits(r.Context(), userID, request.Code)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}
