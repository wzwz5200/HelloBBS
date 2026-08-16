package attachment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"bbs/internal/config"
	"bbs/internal/model"
	"bbs/internal/response"
	"bbs/internal/storage"
)

type FileInput struct {
	Header *multipart.FileHeader
	File   multipart.File
}

type Service struct {
	db            *gorm.DB
	repo          *Repo
	st            storage.Storage
	maxSize       int64
	maxFiles      int
	maxPerContent int
}

func NewService(db *gorm.DB, st storage.Storage, cfg *config.Config) *Service {
	return &Service{
		db: db, repo: NewRepo(db), st: st,
		maxSize:       cfg.AttachmentMaxSizeMB * 1024 * 1024,
		maxFiles:      cfg.AttachmentMaxFiles,
		maxPerContent: cfg.AttachmentMaxPerContent,
	}
}

var allowedExt = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true,
	".pdf": true, ".txt": true, ".md": true, ".zip": true,
	".doc": true, ".docx": true, ".xls": true, ".xlsx": true,
	".ppt": true, ".pptx": true,
}

var imageExt = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true}

func (s *Service) Upload(ctx context.Context, userID int64, files []FileInput) ([]AttachmentDTO, error) {
	if len(files) == 0 {
		return nil, response.NewError("attachment_missing", "缺少附件文件", 400)
	}
	if len(files) > s.maxFiles {
		return nil, response.NewError("attachment_limit_exceeded", fmt.Sprintf("单次最多上传 %d 个文件", s.maxFiles), 400)
	}
	var total int64
	for _, f := range files {
		total += f.Header.Size
	}
	if total > 50*1024*1024 {
		return nil, response.NewError("attachment_too_large", "单次上传总大小不能超过 50MB", 400)
	}
	saved := make([]*model.Attachment, 0, len(files))
	cleanup := func() {
		for _, a := range saved {
			if err := s.st.Delete(context.Background(), a.StorageKey); err != nil {
				slog.Warn("清理上传失败", "key", a.StorageKey, "error", err)
			}
		}
	}
	for _, f := range files {
		if f.Header.Size > s.maxSize {
			cleanup()
			return nil, response.NewError("attachment_too_large", fmt.Sprintf("单个文件不能超过 %dMB", s.maxSize/(1024*1024)), 400)
		}
		name := filepath.Base(f.Header.Filename)
		ext := strings.ToLower(filepath.Ext(name))
		if !allowedExt[ext] {
			cleanup()
			return nil, response.NewError("attachment_type_invalid", "不支持的文件类型", 400)
		}
		head := make([]byte, 512)
		n, _ := f.File.Read(head)
		ctype := http.DetectContentType(head[:n])
		if _, err := f.File.Seek(0, io.SeekStart); err != nil {
			cleanup()
			return nil, err
		}
		var width, height *int
		kind := "file"
		if strings.HasPrefix(ctype, "image/") || imageExt[ext] {
			kind = "image"
			cfg, _, err := image.DecodeConfig(f.File)
			if err != nil {
				cleanup()
				return nil, response.NewError("attachment_type_invalid", "图片文件损坏或格式不支持", 400)
			}
			w, h := cfg.Width, cfg.Height
			width, height = &w, &h
			if _, err := f.File.Seek(0, io.SeekStart); err != nil {
				cleanup()
				return nil, err
			}
		}
		key := fmt.Sprintf("attachments/%s/%s%s", time.Now().Format("200601"), uuid.NewString(), ext)
		h := sha256.New()
		if err := s.st.Save(ctx, key, io.TeeReader(f.File, h), f.Header.Size, ctype); err != nil {
			cleanup()
			return nil, response.NewError("storage_error", "文件保存失败", 500)
		}
		a := &model.Attachment{
			UploaderID: userID, OriginalName: name, StorageKey: key,
			ContentType: ctype, Size: f.Header.Size, SHA256: hex.EncodeToString(h.Sum(nil)),
			Width: width, Height: height, Kind: kind, Status: "pending",
		}
		if err := s.repo.Create(a); err != nil {
			cleanup()
			return nil, err
		}
		saved = append(saved, a)
	}
	out := make([]AttachmentDTO, 0, len(saved))
	for _, a := range saved {
		out = append(out, ToAttachmentDTO(a))
	}
	return out, nil
}

func (s *Service) ListMine(ctx context.Context, userID int64, status string, page, pageSize int) ([]AttachmentDTO, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 50 {
		pageSize = 20
	}
	items, total, err := s.repo.ListMine(userID, status, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	out := make([]AttachmentDTO, 0, len(items))
	for i := range items {
		out = append(out, ToAttachmentDTO(&items[i]))
	}
	return out, total, nil
}

func (s *Service) Delete(ctx context.Context, id, userID int64, role string) error {
	a, err := s.repo.FindByID(id)
	if err == ErrNotFound {
		return response.NewError("attachment_not_found", "附件不存在", 404)
	}
	if err != nil {
		return err
	}
	if a.UploaderID != userID && role != "admin" {
		return response.NewError("attachment_forbidden", "无权删除该附件", 403)
	}
	if err := s.repo.SoftDelete(id); err != nil {
		return err
	}
	if err := s.st.Delete(ctx, a.StorageKey); err != nil {
		slog.Warn("删除附件对象失败", "id", id, "key", a.StorageKey, "error", err)
	}
	return nil
}

func (s *Service) OpenFile(ctx context.Context, id int64) (*model.Attachment, io.ReadCloser, error) {
	a, err := s.repo.FindActiveByID(id)
	if err == ErrNotFound {
		return nil, nil, response.NewError("attachment_not_found", "附件不存在或不可访问", 404)
	}
	if err != nil {
		return nil, nil, err
	}
	rc, err := s.st.Open(ctx, a.StorageKey)
	if err != nil {
		return nil, nil, response.NewError("storage_error", "文件读取失败", 500)
	}
	return a, rc, nil
}

func (s *Service) Bind(ctx context.Context, ids []int64, userID int64, targetType string, targetID int64) error {
	if len(ids) > s.maxPerContent {
		return response.NewError("attachment_limit_exceeded", fmt.Sprintf("单篇内容最多绑定 %d 个附件", s.maxPerContent), 400)
	}
	if len(ids) == 0 {
		return nil
	}
	owned, err := s.repo.FindPendingByIDsTx(s.db, ids, userID)
	if err != nil {
		return err
	}
	if len(owned) != len(ids) {
		return response.NewError("attachment_not_bindable", "附件不存在、不属于当前用户或已被绑定", 400)
	}
	return s.repo.BindTx(s.db, ids, targetType, targetID)
}

func (s *Service) BindTx(tx *gorm.DB, ids []int64, userID int64, targetType string, targetID int64) error {
	if len(ids) > s.maxPerContent {
		return response.NewError("attachment_limit_exceeded", fmt.Sprintf("单篇内容最多绑定 %d 个附件", s.maxPerContent), 400)
	}
	if len(ids) == 0 {
		return nil
	}
	owned, err := s.repo.FindPendingByIDsTx(tx, ids, userID)
	if err != nil {
		return err
	}
	if len(owned) != len(ids) {
		return response.NewError("attachment_not_bindable", "附件不存在、不属于当前用户或已被绑定", 400)
	}
	return s.repo.BindTx(tx, ids, targetType, targetID)
}

func (s *Service) UnbindTarget(ctx context.Context, targetType string, targetID int64) error {
	return s.repo.UnbindTargetTx(s.db, targetType, targetID)
}

func (s *Service) UnbindTargetTx(tx *gorm.DB, targetType string, targetID int64) error {
	return s.repo.UnbindTargetTx(tx, targetType, targetID)
}

func (s *Service) ListByTargets(ctx context.Context, targetType string, targetIDs []int64) (map[int64][]AttachmentDTO, error) {
	if len(targetIDs) == 0 {
		return map[int64][]AttachmentDTO{}, nil
	}
	items, err := s.repo.ListByTargets(targetType, targetIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64][]AttachmentDTO)
	for i := range items {
		a := &items[i]
		out[a.TargetID] = append(out[a.TargetID], ToAttachmentDTO(a))
	}
	return out, nil
}
