package search

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Search(c fiber.Ctx) error {
	keyword := c.Query("q")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.Search(ctx, keyword, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, Result{Items: items, Total: total, Page: page, PageSize: pageSize})
}
