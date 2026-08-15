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

func currentUserID(c fiber.Ctx) int64 {
	if v, ok := c.Locals("user_id").(int64); ok {
		return v
	}
	return 0
}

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

type loginBody struct {
	UsernameOrEmail string `json:"username_or_email" validate:"required"`
	Password        string `json:"password" validate:"required"`
	CaptchaID       string `json:"captcha_id"`
	CaptchaCode     string `json:"captcha_code"`
}

func (h *Handler) Login(c fiber.Ctx) error {
	var body loginBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	access, refresh, err := h.svc.Login(ctx, LoginParams{
		UsernameOrEmail: body.UsernameOrEmail,
		Password:        body.Password,
		CaptchaID:       body.CaptchaID,
		CaptchaCode:     body.CaptchaCode,
		UserAgent:       c.Get("User-Agent"),
		IP:              c.IP(),
	})
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{
		"access_token": access, "refresh_token": refresh, "token_type": "Bearer",
	})
}

type refreshBody struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

func (h *Handler) Refresh(c fiber.Ctx) error {
	var body refreshBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	access, refresh, err := h.svc.Refresh(ctx, body.RefreshToken)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{
		"access_token": access, "refresh_token": refresh, "token_type": "Bearer",
	})
}

func (h *Handler) Logout(c fiber.Ctx) error {
	var body refreshBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.Logout(ctx, body.RefreshToken); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已退出"})
}

type forgotPasswordBody struct {
	Email string `json:"email" validate:"required,email"`
}

func (h *Handler) ForgotPassword(c fiber.Ctx) error {
	var body forgotPasswordBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.ForgotPassword(ctx, body.Email); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "如果该邮箱存在,已发送重置邮件"})
}

type resetPasswordBody struct {
	Token       string `json:"token" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8,max=72"`
}

func (h *Handler) ResetPassword(c fiber.Ctx) error {
	var body resetPasswordBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.ResetPassword(ctx, body.Token, body.NewPassword); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "密码已重置"})
}

type changePasswordBody struct {
	OldPassword string `json:"old_password" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8,max=72"`
}

func (h *Handler) ChangePassword(c fiber.Ctx) error {
	var body changePasswordBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.ChangePassword(ctx, currentUserID(c), body.OldPassword, body.NewPassword); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "密码已修改"})
}

type resendVerificationBody struct {
	Email string `json:"email" validate:"required,email"`
}

func (h *Handler) ResendVerification(c fiber.Ctx) error {
	var body resendVerificationBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.ResendVerification(ctx, body.Email); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "如果该邮箱存在且未验证,已发送验证邮件"})
}
