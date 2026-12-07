package auth

import (
	"github.com/labstack/echo/v4"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/apperror"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/response"
	"gitlab.com/parknparcel/phoenix/src/app/usecase/auth"
	"gitlab.com/parknparcel/phoenix/src/app/usecase/auth/dto"
)

// Handler decodes and validates HTTP requests, calls the usecase and writes the response.
// It holds no business logic.
type Handler interface {
	Login(c echo.Context) error
}

type handler struct {
	uc auth.Usecase
}

func NewHandler(uc auth.Usecase) Handler {
	return &handler{uc: uc}
}

// Login handles POST /api/v1/auth/login.
func (h *handler) Login(c echo.Context) error {
	var req dto.LoginRequest
	if err := c.Bind(&req); err != nil {
		return response.Error(c, apperror.BadRequest("invalid request body"))
	}
	if err := c.Validate(&req); err != nil {
		return response.Error(c, err)
	}

	resp, err := h.uc.Login(c.Request().Context(), req)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, resp)
}
