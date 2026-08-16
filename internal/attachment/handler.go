package attachment

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/resource"
	"bbs/internal/response"
)

type Handler struct {
	svc         *Service
	resourceSvc *resource.Service
}

func NewHandler(svc *Service, resourceSvc *resource.Service) *Handler {
	return &Handler{svc: svc, resourceSvc: resourceSvc}
}

func (h *Handler) Upload(c fiber.Ctx) error {
	form, err := c.MultipartForm()
	if err != nil {
		return response.WriteError(c, response.NewError("attachment_missing", "缺少附件文件", 400))
	}
	headers := form.File["files"]
	if len(headers) == 0 {
		return response.WriteError(c, response.NewError("attachment_missing", "缺少附件文件", 400))
	}
	files := make([]FileInput, 0, len(headers))
	for _, fh := range headers {
		f, err := fh.Open()
		if err != nil {
			return response.WriteError(c, err)
		}
		defer f.Close()
		files = append(files, FileInput{Header: fh, File: f})
	}
	ctx, cancel := context.WithTimeout(c.Context(), 60*time.Second)
	defer cancel()
	dtos, err := h.svc.Upload(ctx, middleware.UserID(c), files)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.Created(c, dtos)
}

func (h *Handler) ListMine(c fiber.Ctx) error {
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	items, total, err := h.svc.ListMine(c.Context(), middleware.UserID(c), c.Query("status"), page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) AdminList(c fiber.Ctx) error {
	page := fiber.Query[int](c, "page", 1)
	pageSize := fiber.Query[int](c, "page_size", 20)
	uploaderID := fiber.Query[int64](c, "uploader_id", 0)
	items, total, err := h.svc.ListAll(c.Context(), c.Query("status"), uploaderID, page, pageSize)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]any{"items": items, "total": total, "page": page, "page_size": pageSize})
}

func (h *Handler) Delete(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "附件 ID 无效", 400))
	}
	if err := h.svc.Delete(c.Context(), id, middleware.UserID(c), middleware.Role(c)); err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"message": "已删除"})
}

func (h *Handler) File(c fiber.Ctx) error {
	id := fiber.Params[int64](c, "id")
	if id <= 0 {
		return response.WriteError(c, response.NewError("invalid_id", "附件 ID 无效", 400))
	}
	userID := middleware.UserID(c)
	if h.resourceSvc != nil {
		allowed, err := h.resourceSvc.CheckFileAccess(c.Context(), id, userID)
		if err != nil {
			return response.WriteError(c, err)
		}
		if !allowed {
			return response.WriteError(c, response.NewError("attachment_not_found", "附件不存在或不可访问", 404))
		}
	}
	a, rc, err := h.svc.OpenFile(c.Context(), id)
	if err != nil {
		return response.WriteError(c, err)
	}
	c.Set("Content-Type", a.ContentType)
	c.Set("Content-Length", strconv.FormatInt(a.Size, 10))
	if strings.HasPrefix(a.ContentType, "image/") {
		c.Set("Content-Disposition", "inline")
		c.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		c.Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(a.OriginalName))
	}
	return c.SendStream(rc, int(a.Size))
}

func (h *Handler) UploadAvatar(c fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return response.WriteError(c, response.NewError("avatar_missing", "缺少头像文件", 400))
	}
	file, err := fh.Open()
	if err != nil {
		return response.WriteError(c, err)
	}
	defer file.Close()
	box, err := parseCropBox(c)
	if err != nil {
		return response.WriteError(c, err)
	}
	ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
	defer cancel()
	url, err := h.svc.SaveAvatar(ctx, middleware.UserID(c), file, fh, box)
	if err != nil {
		return response.WriteError(c, err)
	}
	return response.OK(c, map[string]string{"avatar_url": url})
}

func parseCropBox(c fiber.Ctx) (*CropBox, error) {
	vals := []string{c.FormValue("crop_x"), c.FormValue("crop_y"), c.FormValue("crop_width"), c.FormValue("crop_height")}
	allEmpty := true
	for _, v := range vals {
		if v != "" {
			allEmpty = false
			break
		}
	}
	if allEmpty {
		return nil, nil
	}
	for _, v := range vals {
		if v == "" {
			return nil, response.NewError("crop_invalid", "裁剪参数需同时提供 x/y/width/height", 400)
		}
	}
	nums := make([]int, 4)
	for i, v := range vals {
		n, err := strconv.Atoi(v)
		if err != nil {
			return nil, response.NewError("crop_invalid", "裁剪参数必须为整数", 400)
		}
		nums[i] = n
	}
	return &CropBox{X: nums[0], Y: nums[1], W: nums[2], H: nums[3]}, nil
}
