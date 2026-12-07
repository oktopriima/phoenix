package middleware

import (
	"context"

	"github.com/labstack/echo/v4"
	"github.com/oktopriima/thor/jwt"
	"gitlab.com/parknparcel/phoenix/src/app/helper"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/apperror"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/response"
)

type contextKey string

const (
	userIDKey contextKey = "auth.user_id"
	tokenKey  contextKey = "auth.token"
)

// Auth accepts requests with a valid "Authorization: Bearer <jwt>" header and answers 401 otherwise.
// The token's user ID is then available through UserID(ctx), in handlers and in everything they call.
func Auth(token jwt.AccessToken) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			raw, err := helper.HeaderExtractor("Authorization", c.Request())
			if err != nil {
				return response.Error(c, apperror.Unauthorized(err.Error()))
			}

			if !token.Validate(raw) {
				return response.Error(c, apperror.Unauthorized("token invalid or expired"))
			}

			claims, err := jwt.Extract(raw, token.GetSignatureKey())
			if err != nil || claims.Id == "" {
				return response.Error(c, apperror.Unauthorized("token invalid"))
			}

			ctx := context.WithValue(c.Request().Context(), userIDKey, claims.Id)
			ctx = context.WithValue(ctx, tokenKey, raw)
			c.SetRequest(c.Request().WithContext(ctx))

			return next(c)
		}
	}
}

// UserID returns the authenticated user's ID that Auth stored in ctx.
func UserID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(userIDKey).(string)
	return id, ok && id != ""
}

// Token returns the raw bearer token that Auth accepted.
func Token(ctx context.Context) (string, bool) {
	t, ok := ctx.Value(tokenKey).(string)
	return t, ok && t != ""
}
