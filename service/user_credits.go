package service

import (
	"context"

	"github.com/CrowWizard/canvas/model"
)

type UserCredits struct {
	Credits          int `json:"credits"`
	FrozenCredits    int `json:"frozenCredits"`
	AvailableCredits int `json:"availableCredits"`
}

func CurrentUserCredits(ctx context.Context) (UserCredits, error) {
	user, ok := UserFromContext(ctx)
	if !ok || user.ID == "" || (user.Role != model.UserRoleUser && user.Role != model.UserRoleAdmin) {
		return UserCredits{}, ErrMediaAuthentication
	}
	// 鉴权中间件已读取当前数据库用户，不再重复查询或修改认证 cookie。
	return UserCredits{Credits: user.Credits, FrozenCredits: user.FrozenCredits,
		AvailableCredits: user.Credits - user.FrozenCredits}, nil
}
