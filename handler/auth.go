package handler

import (
	"encoding/json"
	"net/http"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
)

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type registerRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	InviteCode string `json:"inviteCode"`
}

type saveUserRequest struct {
	ID              string           `json:"id"`
	Username        string           `json:"username"`
	Password        string           `json:"password"`
	Email           string           `json:"email"`
	DisplayName     string           `json:"displayName"`
	Role            model.UserRole   `json:"role"`
	Status          model.UserStatus `json:"status"`
	VIPDurationDays int              `json:"vipDurationDays"`
	ClearVIP        bool             `json:"clearVip"`
}

type adjustUserCreditsRequest struct {
	Credits int `json:"credits"`
}

func Register(w http.ResponseWriter, r *http.Request) {
	var request registerRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	session, err := service.Register(request.Username, request.Password, request.InviteCode)
	if err != nil {
		FailError(w, err)
		return
	}
	if err := service.SetAuthCookie(w, r, session.Token); err != nil {
		FailError(w, err)
		return
	}
	OK(w, session)
}

func Login(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	session, err := service.Login(request.Username, request.Password)
	if err != nil {
		FailError(w, err)
		return
	}
	if err := service.SetAuthCookie(w, r, session.Token); err != nil {
		FailError(w, err)
		return
	}
	OK(w, session)
}

func AdminLogin(w http.ResponseWriter, r *http.Request) {
	var request loginRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	session, err := service.Login(request.Username, request.Password)
	if err != nil {
		FailError(w, err)
		return
	}
	if session.User.Role != model.UserRoleAdmin {
		FailWithStatus(w, http.StatusForbidden, "需要管理员权限")
		return
	}
	if err := service.SetAuthCookie(w, r, session.Token); err != nil {
		FailError(w, err)
		return
	}
	OK(w, session)
}

func CurrentUser(w http.ResponseWriter, r *http.Request) {
	if user, ok := service.UserFromContext(r.Context()); ok && user.ID != "" && (user.Role == model.UserRoleUser || user.Role == model.UserRoleAdmin) {
		if err := service.SetAuthCookie(w, r, service.RequestAuthToken(r)); err != nil {
			service.ClearAuthCookies(w, r)
			FailWithStatus(w, http.StatusUnauthorized, "登录状态无效，请重新登录")
			return
		}
		OK(w, user)
		return
	}
	service.ClearAuthCookies(w, r)
	FailWithStatus(w, http.StatusUnauthorized, "请先登录")
}

func AuthOptions(w http.ResponseWriter, r *http.Request) {
	options, err := service.AuthOptions()
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, options)
}

func Logout(w http.ResponseWriter, r *http.Request) {
	service.ClearAuthCookies(w, r)
	OK(w, true)
}

func AdminUsers(w http.ResponseWriter, r *http.Request) {
	users, err := service.ListUsers(parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, users)
}

func AdminSaveUser(w http.ResponseWriter, r *http.Request) {
	var request saveUserRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		FailWithStatus(w, http.StatusBadRequest, "请求参数无效")
		return
	}
	user, err := service.SaveUser(model.User{
		ID:          request.ID,
		Username:    request.Username,
		Email:       request.Email,
		DisplayName: request.DisplayName,
		Role:        request.Role,
		Status:      request.Status,
	}, request.Password)
	if err == nil && request.ClearVIP {
		user, err = service.SetUserVIPExpiry(user.ID, "")
	} else if err == nil && request.VIPDurationDays > 0 {
		user, err = service.ExtendUserVIP(user.ID, request.VIPDurationDays)
	}
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, user)
}

func AdminAdjustUserCredits(w http.ResponseWriter, r *http.Request, id string) {
	var request adjustUserCreditsRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	user, err := service.AdjustUserCredits(id, request.Credits)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, user)
}

func AdminCreditLogs(w http.ResponseWriter, r *http.Request) {
	logs, err := service.ListAdminCreditLogs(r.Context(), parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, logs)
}
func UserCreditLogs(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok || user.ID == "" {
		FailWithStatus(w, http.StatusUnauthorized, "请先登录")
		return
	}
	logs, err := service.ListUserCreditLogs(user.ID, parseQuery(r))
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, logs)
}

func AdminDeleteUser(w http.ResponseWriter, r *http.Request, id string) {
	if err := service.DeleteUser(id); err != nil {
		FailError(w, err)
		return
	}
	OK(w, true)
}
