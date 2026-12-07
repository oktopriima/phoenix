package user

import (
	"strconv"

	"github.com/labstack/echo/v4"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/apperror"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/response"
	"gitlab.com/parknparcel/phoenix/src/app/modules/middleware"
	"gitlab.com/parknparcel/phoenix/src/app/usecase/user"
)

type Handler interface {
	Me(c echo.Context) error
}

type handler struct {
	uc user.Usecase
}

func NewHandler(uc user.Usecase) Handler {
	return &handler{uc: uc}
}

// Me handles GET /api/v1/users/me. It must run behind middleware.Auth.
func (h *handler) Me(c echo.Context) error {
	ctx := c.Request().Context()

	raw, ok := middleware.UserID(ctx)
	if !ok {
		return response.Error(c, apperror.Unauthorized("not authenticated"))
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return response.Error(c, apperror.Unauthorized("token invalid"))
	}

	resp, err := h.uc.FindByID(ctx, id)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, resp)
}
