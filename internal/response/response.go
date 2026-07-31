package response

import (
	"errors"

	"github.com/gofiber/fiber/v3"
)

type Envelope struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Data      any    `json:"data"`
	RequestID string `json:"request_id"`
}

type Error struct {
	Code    string
	Message string
	Status  int
}

func NewError(code, message string, status int) *Error {
	return &Error{Code: code, Message: message, Status: status}
}

func (e *Error) Error() string { return e.Message }

func OK(c fiber.Ctx, data any) error {
	return write(c, fiber.StatusOK, "ok", "ok", data)
}

func Created(c fiber.Ctx, data any) error {
	return write(c, fiber.StatusCreated, "ok", "ok", data)
}

func WriteError(c fiber.Ctx, err error) error {
	var appErr *Error
	if errors.As(err, &appErr) {
		return write(c, appErr.Status, appErr.Code, appErr.Message, nil)
	}
	return write(c, fiber.StatusInternalServerError, "internal_error", "服务器内部错误", nil)
}

func write(c fiber.Ctx, status int, code, message string, data any) error {
	return c.Status(status).Res().JSON(Envelope{
		Code:      code,
		Message:   message,
		Data:      data,
		RequestID: c.RequestID(),
	})
}
