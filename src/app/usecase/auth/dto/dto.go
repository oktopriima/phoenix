package dto

import "time"

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

type LoginResponse interface {
	GetObject() *loginResponse
}

type loginResponse struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	TokenType    string    `json:"token_type"`
	ExpiredAt    time.Time `json:"expired_at"`
}

func NewLoginResponse(
	accessToken string,
	refreshToken string,
	expiredAt time.Time,
) LoginResponse {
	return &loginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiredAt:    expiredAt,
	}
}

func (l *loginResponse) GetObject() *loginResponse {
	return l
}
