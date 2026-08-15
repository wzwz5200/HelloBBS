package notification

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func currentUserID(c fiber.Ctx) int64 {
	if v, ok := c.Locals("user_id").(int64); ok {
		return v
	}
	return 0
}

func (h *Handler) List(c fiber.Ctx) error {
	page, pageSize := parsePagination(c)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.List(ctx, currentUserID(c), page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{
		"items": items, "total": total, "page": page, "page_size": pageSize,
	})
}

func (h *Handler) UnreadCount(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	n, err := h.svc.UnreadCount(ctx, currentUserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]int64{"unread": n})
}

func (h *Handler) MarkAllRead(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.MarkAllRead(ctx, currentUserID(c)); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已全部标记为已读"})
}

func (h *Handler) MarkRead(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "通知 ID 无效", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.MarkRead(ctx, id, currentUserID(c)); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已标记为已读"})
}

func (h *Handler) Delete(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "通知 ID 无效", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.Delete(ctx, id, currentUserID(c)); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已删除"})
}

func parsePagination(c fiber.Ctx) (int, int) {
	page := fiber.Query[int](c, "page", 1)
	if page < 1 {
		page = 1
	}
	pageSize := fiber.Query[int](c, "page_size", 20)
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}
	return page, pageSize
}
