package auth

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/response"
	"bbs/internal/validation"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

type registerBody struct {
	Username    string `json:"username" validate:"required"`
	Email       string `json:"email" validate:"required,email"`
	Password    string `json:"password" validate:"required,min=8,max=72"`
	CaptchaID   string `json:"captcha_id"`
	CaptchaCode string `json:"captcha_code"`
}

func (h *Handler) Register(c fiber.Ctx) error {
	var body registerBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	user, err := h.svc.Register(ctx, RegisterParams{
		Username:    body.Username,
		Email:       body.Email,
		Password:    body.Password,
		CaptchaID:   body.CaptchaID,
		CaptchaCode: body.CaptchaCode,
	})
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, ToUserDTO(user))
}

type verifyEmailBody struct {
	Token string `json:"token" validate:"required"`
}

func (h *Handler) VerifyEmail(c fiber.Ctx) error {
	var body verifyEmailBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.VerifyEmail(ctx, body.Token); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "邮箱已验证"})
}
