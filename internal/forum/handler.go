package forum

import (
	"context"
	"encoding/json"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
	"bbs/internal/resource"
	"bbs/internal/validation"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) ListBoards(c fiber.Ctx) error {
	boards, err := h.svc.ListBoards()
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, boards)
}

func (h *Handler) BoardBySlug(c fiber.Ctx) error {
	board, err := h.svc.BoardBySlug(c.Params("slug"))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, board)
}

type createThreadBody struct {
	BoardSlug     string   `json:"board_slug" validate:"required"`
	Title         string   `json:"title" validate:"required"`
	Content       string   `json:"content" validate:"required"`
	AttachmentIDs []int64  `json:"attachment_ids"`
	Resource      *resource.ResourceInput `json:"resource"`
}

type ResourceField struct {
	Value *resource.ResourceInput
	Set   bool
}

func (f *ResourceField) UnmarshalJSON(b []byte) error {
	f.Set = true
	if string(b) == "null" {
		f.Value = nil
		return nil
	}
	var in resource.ResourceInput
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	f.Value = &in
	return nil
}

type updateThreadBody struct {
	BoardSlug     string        `json:"board_slug" validate:"required"`
	Title         string        `json:"title" validate:"required"`
	Content       string        `json:"content" validate:"required"`
	AttachmentIDs []int64       `json:"attachment_ids"`
	Resource      ResourceField `json:"resource"`
}

func (h *Handler) CreateThread(c fiber.Ctx) error {
	var body createThreadBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	thread, err := h.svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: body.BoardSlug, AuthorID: middleware.UserID(c),
		Title: body.Title, Content: body.Content, AttachmentIDs: body.AttachmentIDs,
		Resource: body.Resource,
	})
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, thread)
}

func (h *Handler) ListThreads(c fiber.Ctx) error {
	page, pageSize := parsePagination(c)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.ListThreads(ctx, ThreadQuery{
		BoardSlug: c.Query("board"), Sort: c.Query("sort", "latest"),
		Page: page, PageSize: pageSize, UserID: middleware.UserID(c),
	})
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, PageResult[ThreadDTO]{Items: items, Total: total, Page: page, PageSize: pageSize})
}

func (h *Handler) ThreadDetail(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "帖子 ID 无效", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	thread, err := h.svc.ThreadDetail(ctx, id, middleware.UserID(c))
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, thread)
}

func (h *Handler) UpdateThread(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "帖子 ID 无效", 400))
	}
	var body updateThreadBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	thread, err := h.svc.UpdateThreadWithResource(ctx, id, middleware.UserID(c), body.Title, body.Content, body.AttachmentIDs, body.Resource.Value, body.Resource.Set)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, thread)
}

func (h *Handler) DeleteThread(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "帖子 ID 无效", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.DeleteThread(ctx, id, middleware.UserID(c)); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已删除"})
}

type createPostBody struct {
	Content       string  `json:"content" validate:"required"`
	ParentID      int64   `json:"parent_id"`
	AttachmentIDs []int64 `json:"attachment_ids"`
}

func (h *Handler) CreatePost(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "帖子 ID 无效", 400))
	}
	var body createPostBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	post, err := h.svc.CreatePost(ctx, id, middleware.UserID(c), body.ParentID, body.Content, body.AttachmentIDs)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, post)
}

func (h *Handler) ListPosts(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "帖子 ID 无效", 400))
	}
	page, pageSize := parsePagination(c)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.ListPosts(ctx, id, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, PageResult[PostDTO]{Items: items, Total: total, Page: page, PageSize: pageSize})
}

func (h *Handler) DeletePost(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "回复 ID 无效", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.DeletePost(ctx, id, middleware.UserID(c)); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已删除"})
}

type updatePostBody struct {
	Content       string  `json:"content" validate:"required"`
	AttachmentIDs []int64 `json:"attachment_ids"`
}

func (h *Handler) UpdatePost(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "回复 ID 无效", 400))
	}
	var body updatePostBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	if err := validation.Struct(&body); err != nil {
		return response.WriteError(c, response.NewError("validation_error", err.Error(), 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	post, err := h.svc.UpdatePost(ctx, id, middleware.UserID(c), body.Content, body.AttachmentIDs)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, post)
}

func (h *Handler) ToggleThreadLike(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "帖子 ID 无效", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	liked, count, err := h.svc.ToggleLike(ctx, middleware.UserID(c), "thread", id)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"liked": liked, "like_count": count})
}

func (h *Handler) TogglePostLike(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "回复 ID 无效", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	liked, count, err := h.svc.ToggleLike(ctx, middleware.UserID(c), "post", id)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"liked": liked, "like_count": count})
}

func (h *Handler) ToggleFavorite(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "帖子 ID 无效", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	favorited, err := h.svc.ToggleFavorite(ctx, middleware.UserID(c), id)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"favorited": favorited})
}

func (h *Handler) MyFavorites(c fiber.Ctx) error {
	page, pageSize := parsePagination(c)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.MyFavorites(ctx, middleware.UserID(c), page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, PageResult[ThreadDTO]{Items: items, Total: total, Page: page, PageSize: pageSize})
}

func (h *Handler) UserThreads(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "用户 ID 无效", 400))
	}
	page, pageSize := parsePagination(c)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.ListThreadsByAuthor(ctx, id, middleware.UserID(c), page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, PageResult[ThreadDTO]{Items: items, Total: total, Page: page, PageSize: pageSize})
}

func (h *Handler) UserPosts(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "用户 ID 无效", 400))
	}
	page, pageSize := parsePagination(c)
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	items, total, err := h.svc.ListPostsByAuthor(ctx, id, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, PageResult[PostDTO]{Items: items, Total: total, Page: page, PageSize: pageSize})
}

type boardBody struct {
	Name        string `json:"name" validate:"required"`
	Slug        string `json:"slug" validate:"required"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	SortOrder   int    `json:"sort_order"`
	IsVisible   *bool  `json:"is_visible"`
}

func (h *Handler) CreateBoard(c fiber.Ctx) error {
	var body boardBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	visible := body.IsVisible == nil || *body.IsVisible
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	board, err := h.svc.CreateBoard(ctx, CreateBoardParams{
		Name: body.Name, Slug: body.Slug, Description: body.Description,
		Icon: body.Icon, SortOrder: body.SortOrder, IsVisible: visible,
	})
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, board)
}

func (h *Handler) DeleteBoard(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "版块 ID 无效", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.DeleteBoard(ctx, id); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已删除"})
}

type updateBoardBody struct {
	Name        *string `json:"name"`
	Slug        *string `json:"slug"`
	Description *string `json:"description"`
	Icon        *string `json:"icon"`
	SortOrder   *int    `json:"sort_order"`
	IsVisible   *bool   `json:"is_visible"`
}

func (h *Handler) UpdateBoard(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "版块 ID 无效", 400))
	}
	var body updateBoardBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	board, err := h.svc.UpdateBoard(ctx, id, UpdateBoardParams{
		Name: body.Name, Slug: body.Slug, Description: body.Description,
		Icon: body.Icon, SortOrder: body.SortOrder, IsVisible: body.IsVisible,
	})
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, board)
}

type flagBody struct {
	Value bool `json:"value"`
}

func (h *Handler) SetThreadSticky(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "帖子 ID 无效", 400))
	}
	var body flagBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.SetThreadSticky(ctx, id, body.Value); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]bool{"is_sticky": body.Value})
}

func (h *Handler) SetThreadEssence(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "帖子 ID 无效", 400))
	}
	var body flagBody
	if err := c.Bind().Body(&body); err != nil {
		return response.WriteError(c, response.NewError("invalid_body", "请求体格式错误", 400))
	}
	ctx, cancel := context.WithTimeout(c.Context(), 10*time.Second)
	defer cancel()
	if err := h.svc.SetThreadEssence(ctx, id, body.Value); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]bool{"is_essence": body.Value})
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
