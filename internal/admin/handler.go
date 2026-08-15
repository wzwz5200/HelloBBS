package admin

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

type reportBody struct {
	TargetType string `json:"target_type" validate:"required"`
	TargetID   int64  `json:"target_id" validate:"required,gt=0"`
	Reason     string `json:"reason" validate:"required"`
}

func (h *Handler) CreateReport(c fiber.Ctx) error {
	var body reportBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	rep, err := h.svc.CreateReport(ctx, middleware.UserID(c), body.TargetType, body.TargetID, body.Reason)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, rep)
}

func (h *Handler) ListReports(c fiber.Ctx) error {
	status := c.Query("status")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	if pageSize > 50 {
		pageSize = 50
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.ListReports(ctx, status, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

type processBody struct {
	Action string `json:"action" validate:"required"`
	Note   string `json:"note"`
}

func (h *Handler) ProcessReport(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	var body processBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.ProcessReport(ctx, id, middleware.UserID(c), body.Action, body.Note); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已处理"})
}

func (h *Handler) DeleteThread(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.DeleteThread(ctx, id, middleware.UserID(c), "版主删除"); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已删除"})
}

func (h *Handler) DeletePost(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.DeletePost(ctx, id, middleware.UserID(c), "版主删除"); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已删除"})
}

type moveBody struct {
	BoardSlug string `json:"board_slug" validate:"required"`
}

func (h *Handler) MoveThread(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	var body moveBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.MoveThreadBySlug(ctx, id, body.BoardSlug, middleware.UserID(c), "移版块"); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已移版块"})
}

type banBody struct {
	Reason string `json:"reason"`
}

func (h *Handler) BanUser(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	var body banBody
	_ = c.Bind().Body(&body)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.BanUser(ctx, id, middleware.UserID(c), body.Reason); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已封禁"})
}

func (h *Handler) UnbanUser(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.UnbanUser(ctx, id, middleware.UserID(c), "解封"); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已解封"})
}

func (h *Handler) ListSensitiveWords(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	words, err := h.svc.ListSensitiveWords(ctx)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, words)
}

type wordBody struct {
	Word string `json:"word" validate:"required"`
}

func (h *Handler) AddSensitiveWord(c fiber.Ctx) error {
	var body wordBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.AddSensitiveWord(ctx, body.Word); err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, map[string]string{"word": body.Word})
}

func (h *Handler) DeleteSensitiveWord(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.DeleteSensitiveWord(ctx, id); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已删除"})
}

func (h *Handler) ListUsers(c fiber.Ctx) error {
	status := c.Query("status")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.ListUsers(ctx, status, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) ListThreads(c fiber.Ctx) error {
	status := c.Query("status")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.ListThreads(ctx, status, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) ListPosts(c fiber.Ctx) error {
	status := c.Query("status")
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.ListPosts(ctx, status, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) ListBoards(c fiber.Ctx) error {
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.ListBoards(ctx, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) Stats(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	stats, err := h.svc.Stats(ctx)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, stats)
}
