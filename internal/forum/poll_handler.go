package forum

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/poll"
	"bbs/internal/response"
)

type PollHandler struct {
	svc  *poll.Service
	fsvc *Service
}

func NewPollHandler(svc *poll.Service, fsvc *Service) *PollHandler {
	return &PollHandler{svc: svc, fsvc: fsvc}
}

type createPollBody struct {
	BoardSlug string   `json:"board_slug" validate:"required"`
	Title     string   `json:"title" validate:"required"`
	Content   string   `json:"content" validate:"required"`
	Options   []string `json:"options" validate:"required,min=2,max=10"`
}

func (h *PollHandler) Create(c fiber.Ctx) error {
	var body createPollBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 15*time.Second)
	defer cancel()
	thread, err := h.fsvc.CreatePollThread(ctx, CreatePollParams{
		BoardSlug: body.BoardSlug, AuthorID: middleware.UserID(c),
		Title: body.Title, Content: body.Content, Options: body.Options,
	})
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, thread)
}

func (h *PollHandler) Detail(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	dto, err := h.svc.Results(c.Context(), id, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}

type voteBody struct {
	OptionID int64 `json:"option_id"`
}

func (h *PollHandler) Vote(c fiber.Ctx) error {
	var body voteBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	dto, err := h.svc.Vote(c.Context(), fiber.Params[int64](c, "id"), middleware.UserID(c), body.OptionID)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, dto)
}

func (h *PollHandler) Close(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	userID := middleware.UserID(c)
	role := middleware.Role(c)
	result, err := h.svc.Results(c.Context(), id, userID)
	if err != nil {
		return response.WriteError(c, err)
	}
	thread, err := h.fsvc.repo.FindThreadByID(result.ThreadID)
	if err != nil {
		return response.WriteError(c, response.NewError("thread_not_found", "帖子不存在", 404))
	}
	if thread.AuthorID != userID && role != "admin" {
		return response.WriteError(c, response.NewError("forbidden", "没有权限", 403))
	}
	if err := h.svc.Close(c.Context(), id, userID, role); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已关闭"})
}

func (h *PollHandler) Reopen(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	userID := middleware.UserID(c)
	role := middleware.Role(c)
	result, err := h.svc.Results(c.Context(), id, userID)
	if err != nil {
		return response.WriteError(c, err)
	}
	thread, err := h.fsvc.repo.FindThreadByID(result.ThreadID)
	if err != nil {
		return response.WriteError(c, response.NewError("thread_not_found", "帖子不存在", 404))
	}
	if thread.AuthorID != userID && role != "admin" {
		return response.WriteError(c, response.NewError("forbidden", "没有权限", 403))
	}
	if err := h.svc.Reopen(c.Context(), id, userID, role); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已重新开启"})
}

func (h *PollHandler) Delete(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	userID := middleware.UserID(c)
	role := middleware.Role(c)
	result, err := h.svc.Results(c.Context(), id, userID)
	if err != nil {
		return response.WriteError(c, err)
	}
	thread, err := h.fsvc.repo.FindThreadByID(result.ThreadID)
	if err != nil {
		return response.WriteError(c, response.NewError("thread_not_found", "帖子不存在", 404))
	}
	if thread.AuthorID != userID && role != "admin" {
		return response.WriteError(c, response.NewError("forbidden", "没有权限", 403))
	}
	if err := h.fsvc.DeletePollThread(c.Context(), result.ThreadID, userID, role); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已删除"})
}
