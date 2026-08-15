package message

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

type sendBody struct {
	RecipientID int64  `json:"recipient_id" validate:"required,gt=0"`
	Content     string `json:"content" validate:"required"`
}

func (h *Handler) Send(c fiber.Ctx) error {
	var body sendBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	m, err := h.svc.Send(ctx, middleware.UserID(c), body.RecipientID, body.Content)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, m)
}

func (h *Handler) Conversation(c fiber.Ctx) error {
	other := fiber.Params[int64](c, "id")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	if pageSize > 50 {
		pageSize = 50
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.Conversation(ctx, middleware.UserID(c), other, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) UnreadCount(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	n, err := h.svc.UnreadCount(ctx, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]int64{"unread": n})
}

func (h *Handler) MarkRead(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.MarkRead(ctx, id, middleware.UserID(c)); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已读"})
}

func (h *Handler) Conversations(c fiber.Ctx) error {
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	convs, err := h.svc.Conversations(ctx, middleware.UserID(c), page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, convs)
}

func (h *Handler) DeleteConversation(c fiber.Ctx) error {
	other := fiber.Params[int64](c, "id")
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.DeleteConversation(ctx, middleware.UserID(c), other); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "会话已删除"})
}
