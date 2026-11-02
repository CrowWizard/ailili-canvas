package handler

import (
	"encoding/json"
	"net/http"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

func UserPromotion(w http.ResponseWriter, r *http.Request) {
	user, _ := service.UserFromContext(r.Context())
	result, err := service.GetPromotion(user.ID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func PublicContact(w http.ResponseWriter, r *http.Request) {
	result, err := service.PublicContactSettings()
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserPromotionCheckIn(w http.ResponseWriter, r *http.Request) {
	user, _ := service.UserFromContext(r.Context())
	result, err := service.PromotionCheckIn(user.ID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserPromotionInvitations(w http.ResponseWriter, r *http.Request) {
	user, _ := service.UserFromContext(r.Context())
	result, err := service.PromotionInvitations(user.ID, parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserPromotionDrawInvitation(w http.ResponseWriter, r *http.Request) {
	var request struct {
		InviteeID string `json:"inviteeId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "抽奖参数无效")
		return
	}
	user, _ := service.UserFromContext(r.Context())
	result, err := service.PromotionDrawInvitation(user.ID, request.InviteeID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserPromotionSendPhone(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Phone string `json:"phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "手机号参数无效")
		return
	}
	user, _ := service.UserFromContext(r.Context())
	if err := service.SendPhoneVerification(r.Context(), user.ID, request.Phone); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

func UserPromotionVerifyPhone(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Phone string `json:"phone"`
		Code  string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "验证参数无效")
		return
	}
	user, _ := service.UserFromContext(r.Context())
	if err := service.VerifyPhone(user.ID, request.Phone, request.Code); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}

func UserPromotionApplyAgent(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Application string `json:"application"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "申请参数无效")
		return
	}
	user, _ := service.UserFromContext(r.Context())
	result, err := service.PromotionApplyAgent(user.ID, request.Application)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserPromotionCustomers(w http.ResponseWriter, r *http.Request) {
	user, _ := service.UserFromContext(r.Context())
	result, err := service.PromotionCustomers(user.ID, parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserPromotionCommissions(w http.ResponseWriter, r *http.Request) {
	user, _ := service.UserFromContext(r.Context())
	result, err := service.PromotionCommissions(user.ID, parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserPromotionTransfer(w http.ResponseWriter, r *http.Request) {
	var request struct {
		CustomerID string `json:"customerId"`
		RequestID  string `json:"requestId"`
		Credits    int    `json:"credits"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "转币参数无效")
		return
	}
	user, _ := service.UserFromContext(r.Context())
	result, err := service.PromotionTransfer(user.ID, request.CustomerID, request.RequestID, request.Credits)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func UserPromotionRedeem(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "充值参数无效")
		return
	}
	user, _ := service.UserFromContext(r.Context())
	result, err := service.PromotionRedeem(user.ID, request.Code)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminPromotionSettings(w http.ResponseWriter, r *http.Request) {
	result, err := service.AdminPromotionSettings()
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminSavePromotionSettings(w http.ResponseWriter, r *http.Request) {
	var request model.PromotionSettings
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "推广配置参数无效")
		return
	}
	result, err := service.SavePromotionSettings(request)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminPromotionAgents(w http.ResponseWriter, r *http.Request) {
	result, err := service.PromotionAgents(parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminReviewPromotionAgent(w http.ResponseWriter, r *http.Request) {
	var request struct {
		UserID        string `json:"userId"`
		Status        string `json:"status"`
		Remark        string `json:"remark"`
		CommissionBPS int    `json:"commissionBps"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "审核参数无效")
		return
	}
	result, err := service.PromotionReviewAgent(request.UserID, request.Status, request.Remark, request.CommissionBPS)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminPromotionCardsList(w http.ResponseWriter, r *http.Request) {
	result, err := service.AdminPromotionCards(parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}

func AdminPromotionCards(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Count   int    `json:"count"`
		Credits int    `json:"credits"`
		Batch   string `json:"batch"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		Fail(w, "发卡参数无效")
		return
	}
	result, err := service.PromotionCreateCards(request.Count, request.Credits, request.Batch)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}
