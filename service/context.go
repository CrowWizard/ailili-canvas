package service

import (
	"context"

	"github.com/CrowWizard/canvas/model"
)

type userContextKey struct{}
type mediaSessionContextKey struct{}

// WithUserSession binds browser media tickets to the authenticated login token.
func WithUserSession(ctx context.Context, user model.AuthUser, token string) context.Context {
	return context.WithValue(WithUser(ctx, user), mediaSessionContextKey{}, sha256Hex([]byte(token)))
}

func WithUser(ctx context.Context, user model.AuthUser) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

func UserFromContext(ctx context.Context) (model.AuthUser, bool) {
	user, ok := ctx.Value(userContextKey{}).(model.AuthUser)
	return user, ok
}
