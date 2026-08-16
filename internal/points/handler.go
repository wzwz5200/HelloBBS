package points

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Checkin(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	dto, err := h.svc.Checkin(ctx, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}

func (h *Handler) CheckinStatus(c fiber.Ctx) error {
	dto, err := h.svc.CheckinStatus(c.Context(), middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}

func (h *Handler) CheckinHistory(c fiber.Ctx) error {
	dates, err := h.svc.CheckinHistory(c.Context(), middleware.UserID(c), c.Query("month"))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dates)
}

func (h *Handler) Me(c fiber.Ctx) error {
	dto, err := h.svc.Profile(c.Context(), middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}

func (h *Handler) Transactions(c fiber.Ctx) error {
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	items, total, err := h.svc.Transactions(c.Context(), middleware.UserID(c), page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) LeaderboardPoints(c fiber.Ctx) error {
	items, err := h.svc.LeaderboardPoints(c.Context(), c.Query("type", "total"), fiber.Query[int](c, "limit", 20))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, items)
}

func (h *Handler) LeaderboardCheckin(c fiber.Ctx) error {
	items, err := h.svc.LeaderboardCheckin(c.Context(), fiber.Query[int](c, "limit", 20))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, items)
}

func (h *Handler) AdminRules(c fiber.Ctx) error {
	items, err := h.svc.Rules(c.Context())
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, items)
}

type updateRuleBody struct {
	Points  int  `json:"points"`
	Enabled bool `json:"enabled"`
}

func (h *Handler) AdminUpdateRule(c fiber.Ctx) error {
	var body updateRuleBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := h.svc.UpdateRule(c.Context(), c.Params("action"), body.Points, body.Enabled); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已更新"})
}

func (h *Handler) AdminLevels(c fiber.Ctx) error {
	items, err := h.svc.Levels(c.Context())
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, items)
}

type updateLevelBody struct {
	MinPoints int    `json:"min_points"`
	Title     string `json:"title"`
}

func (h *Handler) AdminUpdateLevel(c fiber.Ctx) error {
	var body updateLevelBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	level := fiber.Params[int](c, "level")
	if err := h.svc.UpdateLevel(c.Context(), level, body.MinPoints, body.Title); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已更新"})
}

type adjustBody struct {
	Change int    `json:"change"`
	Remark string `json:"remark"`
}

func (h *Handler) AdminAdjust(c fiber.Ctx) error {
	var body adjustBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	uid := fiber.Params[int64](c, "id")
	if err := h.svc.Adjust(c.Context(), uid, body.Change, body.Remark); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已调整"})
}
