// Package response writes every JSON response in the same shape:
//
//	{"code": 200, "message": "OK", "data": ...}
//	{"code": 422, "message": "validation failed", "errors": {"email": "required"}}
package response

import (
	"errors"
	"log"
	"net/http"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/apperror"
)

type SingleApiResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

type MultipleApiResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	Page    int    `json:"page"`
	Size    int    `json:"size"`
	Total   int64  `json:"total"`
}

type ErrorApiResponse struct {
	Code    int               `json:"code"`
	Message string            `json:"message"`
	Errors  map[string]string `json:"errors,omitempty"`
}

// Success answers 200 with data.
func Success(c echo.Context, data any) error {
	return c.JSON(http.StatusOK, SingleApiResponse{Code: http.StatusOK, Message: "OK", Data: data})
}

// Created answers 201 with the created resource.
func Created(c echo.Context, data any) error {
	return c.JSON(http.StatusCreated, SingleApiResponse{Code: http.StatusCreated, Message: "Created", Data: data})
}

// Paginated answers 200 with one page of a list and the total number of rows.
func Paginated(c echo.Context, data any, page, size int, total int64) error {
	return c.JSON(http.StatusOK, MultipleApiResponse{
		Code: http.StatusOK, Message: "OK", Data: data, Page: page, Size: size, Total: total,
	})
}

// Error answers with the status that fits err:
//   - *apperror.Error: its code and message
//   - validator.ValidationErrors: 422 with the failing field and rule
//   - *echo.HTTPError (bad JSON, unknown route, ...): its code and message
//   - anything else: 500 with a generic message; the real error is only logged
func Error(c echo.Context, err error) error {
	code, body := errorBody(err)
	if code >= http.StatusInternalServerError {
		log.Printf("request %s %s failed (id=%s): %v",
			c.Request().Method, c.Request().URL.Path, requestID(c), err)
	}
	return c.JSON(code, body)
}

func errorBody(err error) (int, ErrorApiResponse) {
	if appErr, ok := apperror.As(err); ok {
		return appErr.Code, ErrorApiResponse{Code: appErr.Code, Message: appErr.Message}
	}

	var validationErrs validator.ValidationErrors
	if errors.As(err, &validationErrs) {
		fields := make(map[string]string, len(validationErrs))
		for _, fe := range validationErrs {
			fields[fieldName(fe)] = fe.Tag()
		}
		code := http.StatusUnprocessableEntity
		return code, ErrorApiResponse{Code: code, Message: "validation failed", Errors: fields}
	}

	var httpErr *echo.HTTPError
	if errors.As(err, &httpErr) {
		msg, ok := httpErr.Message.(string)
		if !ok {
			msg = http.StatusText(httpErr.Code)
		}
		return httpErr.Code, ErrorApiResponse{Code: httpErr.Code, Message: msg}
	}

	code := http.StatusInternalServerError
	return code, ErrorApiResponse{Code: code, Message: "internal server error"}
}

// fieldName is the field's JSON name, because server.NewValidator registers the json tag as the field name.
func fieldName(fe validator.FieldError) string {
	return fe.Field()
}

func requestID(c echo.Context) string {
	return c.Response().Header().Get(echo.HeaderXRequestID)
}
