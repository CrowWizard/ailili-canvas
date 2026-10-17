package handler

import (
	"encoding/json"
	"net/http"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func AdminBillingCharges(w http.ResponseWriter, r *http.Request) {
	result, err := service.ListBillingCharges(r.Context(), parseQuery(r), r.URL.Query().Get("status"), true)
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
