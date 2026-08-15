package user

import (
	"context"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Me(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	u, err := h.svc.GetProfile(ctx, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, u)
}

func (h *Handler) PublicProfile(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "用户 ID 无效", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	u, err := h.svc.GetPublicProfile(ctx, id)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, u)
}

type updateProfileBody struct {
	Bio string `json:"bio" validate:"max=500"`
}

func (h *Handler) UpdateProfile(c fiber.Ctx) error {
	var body updateProfileBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.UpdateProfile(ctx, middleware.UserID(c), strings.TrimSpace(body.Bio)); err != nil {
		return response.WriteError(c, err)
	}
	u, err := h.svc.GetProfile(ctx, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, u)
}

func (h *Handler) UploadAvatar(c fiber.Ctx) error {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		return response.WriteError(c, response.NewError("avatar_missing", "缺少头像文件", 400))
	}
	file, err := fileHeader.Open()
	if err != nil {
		return response.WriteError(c, err)
	}
	defer file.Close()
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	url, err := h.svc.SaveAvatar(ctx, middleware.UserID(c), file, fileHeader)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"avatar_url": url})
}
