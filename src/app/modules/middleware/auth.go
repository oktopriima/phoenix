package middleware

import (
	"context"

	"github.com/labstack/echo/v4"
	"github.com/oktopriima/phoenix/pkg/encryption"
	"github.com/oktopriima/phoenix/src/app/helper"
	"github.com/oktopriima/phoenix/src/app/modules/base/apperror"
	"github.com/oktopriima/phoenix/src/app/modules/base/response"
	"github.com/oktopriima/thor/jwt"
)

type contextKey string

const (
	userIDKey contextKey = "auth.user_id"
	tokenKey  contextKey = "auth.token"
)

// Auth accepts requests with a valid "Authorization: Bearer <jwt>" header and answers 401 otherwise.
// The token's user ID is then available through UserID(ctx), in handlers and in everything they call.
func Auth(token jwt.AccessToken, enc *encryption.Encryptor) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			raw, err := helper.HeaderExtractor("Authorization", c.Request())
			if err != nil {
				return response.Error(c, apperror.Unauthorized(err.Error()))
			}

			// Validate checks signature, algorithm, expiry, issuer and audience, and that the subject is set.
			claims, err := token.Validate(raw)
			if err != nil {
				return response.Error(c, apperror.Unauthorized("token invalid or expired"))
			}

			if err := validateUid(claims, enc); err != nil {
				return response.Error(c, apperror.Unauthorized(err.Error()))
			}

			ctx := context.WithValue(c.Request().Context(), userIDKey, claims.Subject)
			ctx = context.WithValue(ctx, tokenKey, raw)

			c.SetRequest(c.Request().WithContext(ctx))

			return next(c)
		}
	}
}

// validateUid checks that the token's encrypted uid claim matches its subject.
func validateUid(claims *jwt.Claims, enc *encryption.Encryptor) error {
	var obj map[string]string
	if err := claims.DecodeObj(&obj); err != nil {
		return err
	}

	id, err := enc.Decrypt(obj["uid"])
	if err != nil {
		return err
	}

	if claims.Subject != id {
		return apperror.Unauthorized("invalid uid")
	}

	return nil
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
