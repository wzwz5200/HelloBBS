# 二期附件能力实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为 BBS 增加完整附件能力：通用附件上传/绑定/删除/访问、本地与 MinIO(S3 兼容)存储、头像服务端裁剪，并提供独立 OpenAPI v2 文档。

**Architecture:** 新增 `internal/storage` 存储抽象（local/s3 两实现）与 `internal/attachment` 附件领域；附件采用“上传与绑定分离”，发帖/回帖通过 `attachment_ids` 绑定；文件统一经 `/api/v2/attachments/:id/file` 流出并做访问控制；头像也作为附件记录统一管理。二期 OpenAPI 使用独立 `openapi-v2.yaml`。

**Tech Stack:** Go 1.26、Fiber v3、GORM、PostgreSQL、minio-go/v7、golang.org/x/image、Docker Compose(MinIO)

**Spec:** [2026-08-16-bbs-attachments-design.md](../specs/2026-08-16-bbs-attachments-design.md)

## Global Constraints

- 所有响应沿用一期统一 Envelope（`code/message/data/request_id`）。
- 附件单次最多 `ATTACHMENT_MAX_FILES`（默认 9）个；单文件上限 `ATTACHMENT_MAX_SIZE_MB`（默认 20MB）；单次请求总大小上限 50MB；单篇内容最多 `ATTACHMENT_MAX_PER_CONTENT`（默认 20）个。
- 扩展名白名单：`jpg jpeg png gif webp pdf txt md zip doc docx xls xlsx ppt pptx`。
- 状态机：`pending`（未绑定，不可公开访问）→ `active`（已绑定/头像，可公开访问）；删除一律软删除（`deleted_at`）。
- 存储 key：通用附件 `attachments/{yyyyMM}/{uuid}{ext}`；头像 `avatars/{userID}/{uuid}.jpg`。
- 头像裁剪输出 256×256 JPEG；裁剪框必须为正方形且边长 ≥ 16。
- 一期 `/api/docs/openapi.yaml` 只追加 v2 文档链接，不修改其他内容。
- 每个任务结束必须 `git commit`；测试失败时不得提交。

---

### Task 9: 头像裁剪

**Files:**
- Create: `internal/attachment/avatar.go`
- Create: `internal/attachment/avatar_test.go`
- Modify: `internal/attachment/service.go`（`SaveAvatar`）
- Modify: `internal/attachment/handler.go`（`UploadAvatar`、`parseCropBox`）
- Modify: `internal/server/app.go`（v2 头像路由）

**Interfaces:**
- Produces:
  - `type CropBox struct { X, Y, W, H int }`
  - `func CropAndResizeAvatar(r io.Reader, box *CropBox) ([]byte, error)`
  - `func (s *Service) SaveAvatar(ctx context.Context, userID int64, file multipart.File, header *multipart.FileHeader, box *CropBox) (string, error)`
  - `func (h *Handler) UploadAvatar(c fiber.Ctx) error`

- [ ] **Step 1: 写失败测试**

`internal/attachment/avatar_test.go`（非 integration）：

```go
package attachment

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func TestCropAndResizeAvatar(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			src.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 0, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, nil); err != nil {
		t.Fatal(err)
	}
	out, err := CropAndResizeAvatar(&buf, nil)
	if err != nil {
		t.Fatalf("CropAndResizeAvatar() error = %v", err)
	}
	img, _, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
		t.Errorf("输出尺寸 = %dx%d, want 256x256", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestCropBoxValidation(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 100))
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, src, nil)
	if _, err := CropAndResizeAvatar(&buf, &CropBox{X: 0, Y: 0, W: 10, H: 20}); err == nil {
		t.Error("非正方形裁剪框应报错")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/attachment/ -run TestCrop`

Expected: FAIL（`CropAndResizeAvatar` 未定义）。

- [ ] **Step 3: 实现图像处理**

`internal/attachment/avatar.go`：

```go
package attachment

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"io"

	"golang.org/x/image/webp"
)

func init() {
	image.RegisterFormat("webp", "RIFF????WEBP", webp.Decode, webp.DecodeConfig)
}

type CropBox struct{ X, Y, W, H int }

func CropAndResizeAvatar(r io.Reader, box *CropBox) ([]byte, error) {
	img, _, err := image.Decode(r)
	if err != nil {
		return nil, errors.New("头像图片解码失败")
	}
	b := img.Bounds()
	if box == nil {
		side := b.Dx()
		if b.Dy() < side {
			side = b.Dy()
		}
		if side < 16 {
			return nil, errors.New("头像图片尺寸过小")
		}
		box = &CropBox{X: (b.Dx() - side) / 2, Y: (b.Dy() - side) / 2, W: side, H: side}
	}
	if box.W != box.H || box.W < 16 {
		return nil, errors.New("裁剪框必须为正方形且边长不小于 16")
	}
	rect := image.Rect(box.X, box.Y, box.X+box.W, box.Y+box.H)
	if !rect.In(b) {
		return nil, errors.New("裁剪框超出图片范围")
	}
	cropped := image.NewRGBA(rect)
	draw.Draw(cropped, cropped.Bounds(), img, rect.Min, draw.Src)
	dst := image.NewRGBA(image.Rect(0, 0, 256, 256))
	draw.CatmullRom.Scale(dst, dst.Bounds(), cropped, cropped.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 88}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
```

- [ ] **Step 4: Service 增加 SaveAvatar**

在 `internal/attachment/service.go` 追加：

```go
func (s *Service) SaveAvatar(ctx context.Context, userID int64, file multipart.File, header *multipart.FileHeader, box *CropBox) (string, error) {
	const maxAvatarSize = 2 * 1024 * 1024
	if header.Size > maxAvatarSize {
		return "", response.NewError("avatar_too_large", "头像不能超过 2MB", 400)
	}
	head := make([]byte, 512)
	n, _ := file.Read(head)
	ctype := http.DetectContentType(head[:n])
	allowed := map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true}
	if !allowed[ctype] {
		return "", response.NewError("avatar_type_invalid", "仅支持 jpg/png/gif/webp 图片", 400)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	data, err := CropAndResizeAvatar(file, box)
	if err != nil {
		return "", response.NewError("crop_invalid", err.Error(), 400)
	}
	key := fmt.Sprintf("avatars/%d/%s.jpg", userID, uuid.NewString())
	if err := s.st.Save(ctx, key, bytes.NewReader(data), int64(len(data)), "image/jpeg"); err != nil {
		return "", response.NewError("storage_error", "头像保存失败", 500)
	}
	sum := sha256.Sum256(data)
	a := &model.Attachment{
		UploaderID: userID, TargetType: "avatar", TargetID: userID,
		OriginalName: filepath.Base(header.Filename), StorageKey: key,
		ContentType: "image/jpeg", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]),
		Width: intPtr(256), Height: intPtr(256), Kind: "image", Status: "active",
	}
	if err := s.repo.Create(a); err != nil {
		_ = s.st.Delete(context.Background(), key)
		return "", err
	}
	var old model.Attachment
	if err := s.db.Where("target_type = 'avatar' AND target_id = ? AND id <> ? AND deleted_at IS NULL", userID, a.ID).
		First(&old).Error; err == nil {
		_ = s.db.Delete(&model.Attachment{}, old.ID)
		_ = s.st.Delete(context.Background(), old.StorageKey)
	}
	url := "/api/v2/attachments/" + strconv.FormatInt(a.ID, 10) + "/file"
	if err := s.db.Model(&model.User{}).Where("id = ?", userID).
		Update("avatar_url", url).Error; err != nil {
		return "", err
	}
	return url, nil
}

func intPtr(n int) *int { return &n }
```

所需新 import：`bytes`、`strconv`；`crypto/sha256`、`encoding/hex`、`net/http`、`path/filepath`、`bbs/internal/model` 已在 service 中。

- [ ] **Step 5: Handler 增加 UploadAvatar**

`internal/attachment/handler.go` 追加：

```go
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
```

在 `internal/server/app.go` 的 `v2` 组中追加路由：

```go
	v2.Post("/users/me/avatar", middleware.AuthRequired(cfg.JWTSecret), attachmentHandler.UploadAvatar)
```

- [ ] **Step 6: 运行测试确认通过**

Run: `go test ./internal/attachment/ -run TestCrop`

Run: `ATT_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go test -tags=integration ./internal/attachment/ ./internal/server/ -run 'TestHandlerUpload|TestDocs'`

Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add internal/attachment/ internal/server/app.go
git commit -m "feat: 头像服务端裁剪与 v2 头像接口"
```

---

### Task 10: 本地 MinIO 编排

**Files:**
- Create: `deploy/docker/minio-compose.yml`
- Modify: `Makefile`
- Modify: `README.md`

- [ ] **Step 1: 创建 Compose 文件**

`deploy/docker/minio-compose.yml`：

```yaml
services:
  minio:
    image: minio/minio:latest
    command: server /data --console-address ":9001"
    ports:
      - "9000:9000"
      - "9001:9001"
    environment:
      MINIO_ROOT_USER: minioadmin
      MINIO_ROOT_PASSWORD: minioadmin
    volumes:
      - minio-data:/data
volumes:
  minio-data:
```

- [ ] **Step 2: Makefile 增加目标**

`Makefile` 的 `.PHONY` 行追加 `minio-up minio-down`，并追加：

```make
minio-up:
	docker compose -f deploy/docker/minio-compose.yml up -d

minio-down:
	docker compose -f deploy/docker/minio-compose.yml down
```

- [ ] **Step 3: 启动并验证**

Run: `make minio-up`

Run: `curl -sI http://127.0.0.1:9000/minio/health/live | head -1`

Expected: `HTTP/1.1 200 OK`。

- [ ] **Step 4: README 补充**

在 `README.md` 常用命令表加两行：

```markdown
| `make minio-up` / `make minio-down` | 启动/停止本地 MinIO(S3 兼容对象存储) |
```

在“快速开始”下方加一段：

```markdown
本地开发 OSS 功能：执行 `make minio-up` 启动 MinIO（API `localhost:9000`、控制台 `localhost:9001`，账号 `minioadmin`），`.env` 中设置 `STORAGE_DRIVER=s3` 即可使用 S3 兼容存储；无云服务成本。
```

- [ ] **Step 5: 提交**

```bash
git add deploy/docker/minio-compose.yml Makefile README.md
git commit -m "feat: 本地 MinIO 编排与 make 目标"
```

---

### Task 11: 冒烟脚本扩展与全量验证

**Files:**
- Modify: `scripts/api_test.sh`

- [ ] **Step 1: 扩展冒烟脚本**

在 `scripts/api_test.sh` 的“版块与帖子”小节之后追加附件流程：

```bash
log "== 附件能力 =="
printf '%s' 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==' | base64 -d >"$WORK_DIR/attach.png"
STATUS="$(curl -sS -o "$RESP_FILE" -w '%{http_code}' -X POST "$BASE/api/v2/attachments" \
  -H "Authorization: Bearer $A_TOKEN" -F "files=@$WORK_DIR/attach.png")"
BODY="$(cat "$RESP_FILE")"
check "上传附件" 201 "$STATUS"
ATT_ID="$(field '.data[0].id')"
check "附件 pending" pending "$(field '.data[0].status')"
api GET "/api/v2/attachments/$ATT_ID/file"
check "pending 不可访问" 404 "$STATUS"
api POST /api/v1/threads "$A_TOKEN" "$(jq -nc --arg t "${THREAD_TITLE}_附件" --arg c "$THREAD_CONTENT" --argjson ids "[$ATT_ID]" '{board_slug:"general",title:$t,content:$c,attachment_ids:$ids}')"
check "发帖绑定附件" 201 "$STATUS"
check "帖子返回附件" "$ATT_ID" "$(field '.data.attachments[0].id')"
api GET "/api/v2/attachments/$ATT_ID/file"
check "active 公开访问" 200 "$STATUS"
api DELETE "/api/v2/attachments/$ATT_ID" "$A_TOKEN"
check "删除附件" 200 "$STATUS"
api GET "/api/v2/attachments/$ATT_ID/file"
check "删除后不可访问" 404 "$STATUS"
```

在“用户”小节头像上传后追加 v2 头像裁剪校验：

```bash
STATUS="$(curl -sS -o "$RESP_FILE" -w '%{http_code}' -X POST "$BASE/api/v2/users/me/avatar" \
  -H "Authorization: Bearer $A_TOKEN" \
  -F "file=@$WORK_DIR/avatar.png" -F "crop_x=0" -F "crop_y=0" -F "crop_width=1" -F "crop_height=1")"
BODY="$(cat "$RESP_FILE")"
check "头像裁剪参数过小 400" 400 "$STATUS"
```

在脚本“基础设施”小节追加：

```bash
api GET /api/docs/openapi-v2.yaml
check "openapi v2 文档" 200 "$STATUS"
```

- [ ] **Step 2: 全量验证**

Run: `make vet`
Run: `make test-unit`
Run: `make minio-up`
Run: `TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' TEST_REDIS_ADDR=localhost:6379 go test -tags=integration ./...`
Run: `make api-test`

Expected: 全部通过。

- [ ] **Step 3: 提交**

```bash
git add scripts/api_test.sh
git commit -m "test: 附件与头像冒烟测试"
```

---

### Task 12: 收尾与文档

**Files:**
- Modify: `README.md`

- [ ] **Step 1: README 二期说明**

在 `README.md`“第二期规划简述”段落补充：

```markdown
二期已交付：完整附件能力（批量上传/绑定/删除/访问、本地与 MinIO 存储、头像裁剪），OpenAPI v2 文档见 `/api/docs/openapi-v2.yaml`。
```

- [ ] **Step 2: 最终检查**

Run: `git status --short`

Expected: 无未提交的源码改动（`uploads/` 等非源码目录可忽略）。

- [ ] **Step 3: 提交**

```bash
git add README.md
git commit -m "docs: 二期附件能力说明"
```

### Task 8: 论坛集成（附件绑定与 DTO）

**Files:**
- Modify: `internal/forum/dto.go:10-48`
- Modify: `internal/forum/service.go`
- Modify: `internal/forum/repo.go`（新增 `Transaction`、`UpdateThreadContentTx`）
- Modify: `internal/forum/handler.go`（body 字段）
- Create: `internal/forum/attachment_test.go`

**Interfaces:**
- Consumes: `attachment.Service`（`BindTx`、`UnbindTargetTx`、`ListByTargets`、`AttachmentDTO`）。
- Produces:
  - `func NewService(repo *Repo, attachments ...*attachment.Service) *Service`
  - `ThreadDTO.Attachments []attachment.AttachmentDTO`、`PostDTO.Attachments []attachment.AttachmentDTO`
  - `CreateThreadParams.AttachmentIDs []int64`、`CreatePostParams.AttachmentIDs []int64`
  - `func (s *Service) UpdateThread(ctx, id, userID int64, title, content string, attachmentIDs ...[]int64) (*ThreadDTO, error)`
  - `func (s *Service) CreatePost(ctx, threadID, authorID, parentID int64, content string, attachmentIDs ...[]int64) (*PostDTO, error)`
  - `func (s *Service) UpdatePost(ctx, id, userID int64, content string, attachmentIDs ...[]int64) (*PostDTO, error)`

- [ ] **Step 1: 写失败测试**

`internal/forum/attachment_test.go`（integration tag）：

```go
//go:build integration

package forum

import (
	"context"
	"os"
	"testing"

	"gorm.io/gorm"

	"bbs/internal/attachment"
	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/model"
	"bbs/internal/storage"
)

func TestBindAttachmentsToThread(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{AttachmentMaxSizeMB: 20, AttachmentMaxFiles: 9, AttachmentMaxPerContent: 20}
	attachSvc := attachment.NewService(db, storage.NewLocal(t.TempDir()), cfg)
	svc := NewService(NewRepo(db), attachSvc)

	uid := createForumUser(t, db)
	a := &model.Attachment{
		UploaderID: uid, OriginalName: "a.txt", StorageKey: "attachments/202608/test.txt",
		ContentType: "text/plain", Size: 2, Kind: "file", Status: "pending",
	}
	if err := db.Create(a).Error; err != nil {
		t.Fatal(err)
	}
	thread, err := svc.CreateThread(context.Background(), CreateThreadParams{
		BoardSlug: "general", AuthorID: uid, Title: "附件测试", Content: "正文", AttachmentIDs: []int64{a.ID},
	})
	if err != nil {
		t.Fatalf("CreateThread() error = %v", err)
	}
	if len(thread.Attachments) != 1 || thread.Attachments[0].ID != a.ID {
		t.Errorf("Attachments = %+v, want 1 个且 ID=%d", thread.Attachments, a.ID)
	}
	var saved model.Attachment
	if err := db.First(&saved, a.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != "active" || saved.TargetType != "thread" {
		t.Errorf("绑定状态 = %s/%s, want active/thread", saved.Status, saved.TargetType)
	}
}

func createForumUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	u := &model.User{
		Username: "f_" + os.Getenv("ATT_TEST_ID"), Email: "f@example.com",
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u.ID
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `ATT_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go test -tags=integration ./internal/forum/ -run TestBindAttachmentsToThread`

Expected: FAIL（`NewService` 不接受附件服务或 `ThreadDTO` 无 `Attachments`）。

- [ ] **Step 3: DTO 增加附件字段**

`internal/forum/dto.go` 顶部加 import `"bbs/internal/attachment"`，`ThreadDTO` 与 `PostDTO` 末尾各加：

```go
	Attachments []attachment.AttachmentDTO `json:"attachments"`
```

- [ ] **Step 4: Repo 增加事务方法**

`internal/forum/repo.go` 追加：

```go
func (r *Repo) Transaction(fn func(tx *gorm.DB) error) error {
	return r.db.Transaction(fn)
}

func (r *Repo) UpdateThreadContentTx(tx *gorm.DB, id int64, title, content string) error {
	return tx.Model(&model.Thread{}).Where("id = ?", id).
		Updates(map[string]any{"title": title, "content": content}).Error
}
```

- [ ] **Step 5: Service 集成**

`internal/forum/service.go` 修改：

```go
import "bbs/internal/attachment"

type Service struct {
	repo        *Repo
	task        *asynq.Client
	filter      *filter.Machine
	attachments *attachment.Service
}

func NewService(repo *Repo, attachments ...*attachment.Service) *Service {
	s := &Service{repo: repo}
	if len(attachments) > 0 {
		s.attachments = attachments[0]
	}
	return s
}

func firstAttachmentIDs(v ...[]int64) []int64 {
	if len(v) == 0 {
		return nil
	}
	return v[0]
}
```

`CreateThreadParams` 与 `CreatePostParams` 各加字段：

```go
	AttachmentIDs []int64
```

`CreateThread` 中，把 `if err := s.repo.CreateThread(t); err != nil {` 一段替换为：

```go
	ids := p.AttachmentIDs
	var err error
	if s.attachments != nil && len(ids) > 0 {
		err = s.repo.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(t).Error; err != nil {
				return err
			}
			return s.attachments.BindTx(tx, ids, p.AuthorID, "thread", t.ID)
		})
	} else {
		err = s.repo.CreateThread(t)
	}
	if err != nil {
		return nil, err
	}
```

在 `dto := ThreadToDTO(thread, false, false)` 之后加载附件：

```go
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "thread", []int64{t.ID})
		if err != nil {
			return nil, err
		}
		dto.Attachments = byTarget[t.ID]
	}
```

`UpdateThread` 签名改为：

```go
func (s *Service) UpdateThread(ctx context.Context, id, userID int64, title, content string, attachmentIDs ...[]int64) (*ThreadDTO, error) {
```

把内容更新处替换为：

```go
	ids := firstAttachmentIDs(attachmentIDs...)
	var err error
	if s.attachments != nil {
		err = s.repo.Transaction(func(tx *gorm.DB) error {
			if err := s.repo.UpdateThreadContentTx(tx, id, title, content); err != nil {
				return err
			}
			if err := s.attachments.UnbindTargetTx(tx, "thread", id); err != nil {
				return err
			}
			return s.attachments.BindTx(tx, ids, userID, "thread", id)
		})
	} else {
		err = s.repo.UpdateThreadContent(id, title, content)
	}
	if err != nil {
		return nil, err
	}
```

`UpdateThread` 返回前把 `dto := ThreadToDTO(thread, false, false)` 之后替换为：

```go
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "thread", []int64{id})
		if err != nil {
			return nil, err
		}
		dto.Attachments = byTarget[id]
	}
	return &dto, nil
```

`CreatePost` 签名改为：

```go
func (s *Service) CreatePost(ctx context.Context, threadID, authorID, parentID int64, content string, attachmentIDs ...[]int64) (*PostDTO, error) {
```

把 `if err := s.repo.CreatePost(p); err != nil {` 替换为：

```go
	ids := firstAttachmentIDs(attachmentIDs...)
	var err error
	if s.attachments != nil && len(ids) > 0 {
		err = s.repo.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(p).Error; err != nil {
				return err
			}
			return s.attachments.BindTx(tx, ids, authorID, "post", p.ID)
		})
	} else {
		err = s.repo.CreatePost(p)
	}
	if err != nil {
		return nil, err
	}
```

`CreatePost` 中 `dto := toPostDTO(created)` 之后替换为：

```go
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "post", []int64{p.ID})
		if err != nil {
			return nil, err
		}
		dto.Attachments = byTarget[p.ID]
	}
	return &dto, nil
```

`UpdatePost` 签名改为：

```go
func (s *Service) UpdatePost(ctx context.Context, id, userID int64, content string, attachmentIDs ...[]int64) (*PostDTO, error) {
```

把 `if err := s.repo.UpdatePostContent(postID, content); err != nil {` 替换为：

```go
	ids := firstAttachmentIDs(attachmentIDs...)
	var err error
	if s.attachments != nil {
		err = s.repo.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&model.Post{}).Where("id = ?", postID).Update("content", content).Error; err != nil {
				return err
			}
			if err := s.attachments.UnbindTargetTx(tx, "post", postID); err != nil {
				return err
			}
			return s.attachments.BindTx(tx, ids, userID, "post", postID)
		})
	} else {
		err = s.repo.UpdatePostContent(postID, content)
	}
	if err != nil {
		return nil, err
	}
```

`UpdatePost` 中 `dto := toPostDTO(post)` 之后追加：

```go
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "post", []int64{postID})
		if err != nil {
			return nil, err
		}
		dto.Attachments = byTarget[postID]
	}
```

`DeleteThread` 在 `s.repo.SoftDeleteThread(id)` 成功后追加：

```go
	if s.attachments != nil {
		_ = s.attachments.UnbindTarget(ctx, "thread", id)
	}
```

`DeletePost` 把 `return s.repo.SoftDeletePost(postID)` 替换为：

```go
	if err := s.repo.SoftDeletePost(postID); err != nil {
		return err
	}
	if s.attachments != nil {
		_ = s.attachments.UnbindTarget(ctx, "post", postID)
	}
	return nil
```

`ThreadDetail` 在 `dto := ThreadToDTO(thread, liked, favorited)` 后追加：

```go
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "thread", []int64{id})
		if err != nil {
			return nil, err
		}
		dto.Attachments = byTarget[id]
	}
```

`ListPosts` 把 `out := make([]PostDTO, 0, len(posts))` 之后的循环替换为：

```go
	out := make([]PostDTO, 0, len(posts))
	postIDs := make([]int64, 0, len(posts))
	for i := range posts {
		out = append(out, toPostDTO(&posts[i]))
		postIDs = append(postIDs, posts[i].ID)
	}
	if s.attachments != nil {
		byTarget, err := s.attachments.ListByTargets(ctx, "post", postIDs)
		if err != nil {
			return nil, 0, err
		}
		for i := range out {
			out[i].Attachments = byTarget[out[i].ID]
		}
	}
	return out, total, nil
```

- [ ] **Step 6: 更新 handler body**

`internal/forum/handler.go` 中三个 body 结构体各加字段：

```go
	AttachmentIDs []int64 `json:"attachment_ids"`
```

把 `CreateThread` 调用改为：

```go
	s.svc.CreateThread(ctx, CreateThreadParams{
		BoardSlug: body.BoardSlug, AuthorID: middleware.UserID(c),
		Title: body.Title, Content: body.Content, AttachmentIDs: body.AttachmentIDs,
	})
```

其余三个调用改为：

```go
	s.svc.UpdateThread(ctx, id, middleware.UserID(c), body.Title, body.Content, body.AttachmentIDs...)
	s.svc.CreatePost(ctx, id, middleware.UserID(c), body.ParentID, body.Content, body.AttachmentIDs...)
	s.svc.UpdatePost(ctx, id, middleware.UserID(c), body.Content, body.AttachmentIDs...)
```

- [ ] **Step 7: 运行测试**

Run: `ATT_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go test -tags=integration ./internal/forum/`

Run: `TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go test -tags=integration ./internal/admin/ ./internal/search/`

Expected: 全部 PASS（旧测试调用 `UpdatePost/UpdateThread` 不带附件参数仍可编译，因为新增参数为 variadic）。

- [ ] **Step 8: 提交**

```bash
git add internal/forum/ internal/admin/ internal/search/
git commit -m "feat: 帖子/回复附件绑定、解绑与附件列表返回"
```

---

### Task 6: 附件 HTTP Handler 与 v2 路由

**Files:**
- Create: `internal/attachment/handler.go`
- Create: `internal/attachment/handler_test.go`
- Modify: `internal/server/app.go:50-70`

**Interfaces:**
- Consumes: `attachment.Service`、`middleware.UserID`、`middleware.Role`。
- Produces: `func NewHandler(svc *Service) *Handler`，Handler 方法 `Upload/ListMine/Delete/File`。

- [ ] **Step 1: 写失败测试**

`internal/attachment/handler_test.go`（integration tag）：

```go
//go:build integration

package attachment

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
	"gorm.io/gorm"

	"bbs/internal/config"
	"bbs/internal/middleware"
	"bbs/internal/storage"
)

func testApp(t *testing.T, db *gorm.DB) (*fiber.App, *Service) {
	t.Helper()
	cfg := &config.Config{AttachmentMaxSizeMB: 20, AttachmentMaxFiles: 9, AttachmentMaxPerContent: 20}
	svc := NewService(db, storage.NewLocal(t.TempDir()), cfg)
	h := NewHandler(svc)
	app := fiber.New()
	v2 := app.Group("/api/v2")
	v2.Post("/attachments", func(c fiber.Ctx) error {
		c.Locals(middleware.LocalsUserID, int64(1))
		return h.Upload(c)
	})
	return app, svc
}

func mustDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestHandlerUpload(t *testing.T) {
	app, _ := testApp(t, mustDB(t))
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("files", "hello.txt")
	_, _ = fw.Write([]byte("hello"))
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v2/attachments", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("状态 = %d, body = %s", resp.StatusCode, body)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `ATT_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go test -tags=integration ./internal/attachment/ -run TestHandlerUpload`

Expected: FAIL（`NewHandler` 未定义）。

- [ ] **Step 3: 实现 Handler**

`internal/attachment/handler.go`：

```go
package attachment

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"

	"bbs/internal/middleware"
	"bbs/internal/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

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
	a, rc, err := h.svc.OpenFile(c.Context(), id)
	if err != nil {
		return response.WriteError(c, err)
	}
	defer rc.Close()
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
```

- [ ] **Step 4: 接入路由**

在 `internal/server/app.go` 的 `New` 中，`adminHandler := ...` 之后添加：

```go
	st, err := storage.New(cfg)
	if err != nil {
		log.Error("初始化存储失败", "error", err)
		panic(err)
	}
	attachmentSvc := attachment.NewService(deps.DB, st, cfg)
	attachmentHandler := attachment.NewHandler(attachmentSvc)
```

在 `v1` 路由组之后新增：

```go
	v2 := app.Group("/api/v2")
	v2.Post("/attachments", middleware.AuthRequired(cfg.JWTSecret), attachmentHandler.Upload)
	v2.Get("/attachments", middleware.AuthRequired(cfg.JWTSecret), attachmentHandler.ListMine)
	v2.Delete("/attachments/:id", middleware.AuthRequired(cfg.JWTSecret), attachmentHandler.Delete)
	v2.Get("/attachments/:id/file", attachmentHandler.File)
```

同步更新 import：`bbs/internal/attachment`、`bbs/internal/storage`；把 `forumSvc := forum.NewService(forum.NewRepo(deps.DB))` 改为 `forum.NewService(forum.NewRepo(deps.DB), attachmentSvc)`（Task 8 定义该构造签名）。

- [ ] **Step 5: 运行测试确认通过**

Run: `ATT_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go test -tags=integration ./internal/attachment/ -run TestHandlerUpload`

Expected: PASS（若 `storage.New` 未实现，先完成 Task 7 Step 1）。

- [ ] **Step 6: 提交**

```bash
git add internal/attachment/handler.go internal/attachment/handler_test.go internal/server/app.go
git commit -m "feat: 附件 HTTP 接口与 v2 路由"
```

---

### Task 7: 存储工厂与独立 OpenAPI v2 文档

**Files:**
- Modify: `internal/storage/storage.go`（新增 `New`）
- Create: `internal/server/docs/openapi-v2.yaml`
- Modify: `internal/server/docs.go:11-22`
- Modify: `internal/server/docs_test.go`

**Interfaces:**
- Produces: `func New(cfg *config.Config) (Storage, error)`。

- [ ] **Step 1: 实现存储工厂**

在 `internal/storage/storage.go` 追加：

```go
import (
	"bbs/internal/config"
)

func New(cfg *config.Config) (Storage, error) {
	switch cfg.StorageDriver {
	case "s3":
		return NewS3(S3Options{
			Endpoint: cfg.S3Endpoint, AccessKey: cfg.S3AccessKey, SecretKey: cfg.S3SecretKey,
			Bucket: cfg.S3Bucket, Region: cfg.S3Region, UseSSL: cfg.S3UseSSL,
		})
	default:
		return NewLocal(cfg.UploadDir), nil
	}
}
```

Run: `go build ./...`

Expected: 编译通过。

- [ ] **Step 2: 写失败 docs 测试**

修改 `internal/server/docs_test.go`，追加：

```go
func TestDocsV2Endpoint(t *testing.T) {
	app := newTestApp()
	req := httptest.NewRequest(http.MethodGet, "/api/docs/openapi-v2.yaml", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("状态 = %d, want 200", resp.StatusCode)
	}
	buf := make([]byte, 32)
	n, _ := resp.Body.Read(buf)
	if n < 7 || string(buf[:7]) != "openapi" {
		t.Errorf("响应不是 OpenAPI 文档: %q", buf[:n])
	}
}
```

- [ ] **Step 3: 运行测试确认失败**

Run: `go test ./internal/server/ -run TestDocsV2Endpoint`

Expected: FAIL（404）。

- [ ] **Step 4: 创建 OpenAPI v2 文档**

`internal/server/docs/openapi-v2.yaml` 内容：

```yaml
openapi: 3.0.3
info:
  title: BBS API v2（二期：附件能力）
  version: 2.0.0
  description: |
    第二期独立契约，当前包含完整附件能力：通用附件上传/绑定/删除/访问、头像裁剪。
    一期文档见 /api/docs/openapi.yaml。
servers:
  - url: /
tags:
  - name: attachment
    description: 附件能力
  - name: avatar
    description: 头像裁剪
components:
  securitySchemes:
    bearerAuth:
      type: http
      scheme: bearer
      bearerFormat: JWT
  schemas:
    Envelope:
      type: object
      required: [code, message, data, request_id]
      properties:
        code: { type: string, example: ok }
        message: { type: string, example: ok }
        data: {}
        request_id: { type: string, example: req_xxxxxxxx }
    ErrorEnvelope:
      allOf:
        - $ref: "#/components/schemas/Envelope"
        - type: object
          properties:
            code: { type: string, example: validation_error }
            message: { type: string }
            data: { nullable: true, example: null }
    Attachment:
      type: object
      required: [id, uploader_id, target_type, target_id, original_name, content_type, size, sha256, kind, status, url, created_at, updated_at]
      properties:
        id: { type: integer, example: 1 }
        uploader_id: { type: integer, example: 2 }
        target_type: { type: string, enum: ["", thread, post, avatar], example: post }
        target_id: { type: integer, example: 10 }
        original_name: { type: string, example: photo.png }
        content_type: { type: string, example: image/png }
        size: { type: integer, example: 102400 }
        sha256: { type: string, example: abc123 }
        width: { type: integer, nullable: true, example: 800 }
        height: { type: integer, nullable: true, example: 600 }
        kind: { type: string, enum: [image, file], example: image }
        status: { type: string, enum: [pending, active], example: active }
        url: { type: string, example: /api/v2/attachments/1/file }
        created_at: { type: string, format: date-time }
        updated_at: { type: string, format: date-time }
    AttachmentList:
      type: object
      properties:
        items:
          type: array
          items: { $ref: "#/components/schemas/Attachment" }
        total: { type: integer }
        page: { type: integer }
        page_size: { type: integer }
paths:
  /api/docs/openapi-v2.yaml:
    get:
      tags: [attachment]
      summary: 二期 OpenAPI 文档
      responses:
        "200":
          description: OpenAPI YAML
  /api/v2/attachments:
    post:
      tags: [attachment]
      summary: 上传附件（支持多文件）
      security:
        - bearerAuth: []
      requestBody:
        required: true
        content:
          multipart/form-data:
            schema:
              type: object
              required: [files]
              properties:
                files:
                  type: array
                  items: { type: string, format: binary }
      responses:
        "201":
          description: 上传成功
          content:
            application/json:
              schema:
                allOf:
                  - $ref: "#/components/schemas/Envelope"
                  - type: object
                    properties:
                      data:
                        type: array
                        items: { $ref: "#/components/schemas/Attachment" }
        "400": { $ref: "#/components/responses/BadRequest" }
        "401": { $ref: "#/components/responses/Unauthorized" }
    get:
      tags: [attachment]
      summary: 我的附件列表
      security:
        - bearerAuth: []
      parameters:
        - { name: status, in: query, schema: { type: string, enum: [pending, active] } }
        - { name: page, in: query, schema: { type: integer } }
        - { name: page_size, in: query, schema: { type: integer } }
      responses:
        "200":
          description: 列表
          content:
            application/json:
              schema:
                allOf:
                  - $ref: "#/components/schemas/Envelope"
                  - type: object
                    properties:
                      data: { $ref: "#/components/schemas/AttachmentList" }
  /api/v2/attachments/{id}:
    delete:
      tags: [attachment]
      summary: 删除附件（本人或 admin）
      security:
        - bearerAuth: []
      parameters:
        - { name: id, in: path, required: true, schema: { type: integer } }
      responses:
        "200": { $ref: "#/components/responses/OK" }
        "403": { $ref: "#/components/responses/Forbidden" }
        "404": { $ref: "#/components/responses/NotFound" }
  /api/v2/attachments/{id}/file:
    get:
      tags: [attachment]
      summary: 公开读取附件文件
      parameters:
        - { name: id, in: path, required: true, schema: { type: integer } }
      responses:
        "200":
          description: 文件内容
          content:
            application/octet-stream: {}
        "404": { $ref: "#/components/responses/NotFound" }
  /api/v2/users/me/avatar:
    post:
      tags: [avatar]
      summary: 上传头像并可选裁剪（Task 9 实现）
      security:
        - bearerAuth: []
      requestBody:
        required: true
        content:
          multipart/form-data:
            schema:
              type: object
              required: [file]
              properties:
                file: { type: string, format: binary }
                crop_x: { type: integer, example: 0 }
                crop_y: { type: integer, example: 0 }
                crop_width: { type: integer, example: 256 }
                crop_height: { type: integer, example: 256 }
      responses:
        "200": { $ref: "#/components/responses/OK" }
        "400": { $ref: "#/components/responses/BadRequest" }
  /api/v1/threads:
    post:
      tags: [attachment]
      summary: 发帖并绑定附件（一期接口扩展）
      security:
        - bearerAuth: []
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                board_slug: { type: string }
                title: { type: string }
                content: { type: string }
                attachment_ids:
                  type: array
                  items: { type: integer }
      responses:
        "201": { $ref: "#/components/responses/OK" }
  /api/v1/threads/{id}:
    put:
      tags: [attachment]
      summary: 编辑帖子并替换附件（一期接口扩展）
      security:
        - bearerAuth: []
      parameters:
        - { name: id, in: path, required: true, schema: { type: integer } }
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                title: { type: string }
                content: { type: string }
                attachment_ids:
                  type: array
                  items: { type: integer }
      responses:
        "200": { $ref: "#/components/responses/OK" }
  /api/v1/threads/{id}/posts:
    post:
      tags: [attachment]
      summary: 回复并绑定附件（一期接口扩展）
      security:
        - bearerAuth: []
      parameters:
        - { name: id, in: path, required: true, schema: { type: integer } }
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                content: { type: string }
                parent_id: { type: integer }
                attachment_ids:
                  type: array
                  items: { type: integer }
      responses:
        "201": { $ref: "#/components/responses/OK" }
  /api/v1/posts/{id}:
    patch:
      tags: [attachment]
      summary: 编辑回复并替换附件（一期接口扩展）
      security:
        - bearerAuth: []
      parameters:
        - { name: id, in: path, required: true, schema: { type: integer } }
      requestBody:
        content:
          application/json:
            schema:
              type: object
              properties:
                content: { type: string }
                attachment_ids:
                  type: array
                  items: { type: integer }
      responses:
        "200": { $ref: "#/components/responses/OK" }
components:
  responses:
    OK:
      description: 成功
      content:
        application/json:
          schema: { $ref: "#/components/schemas/Envelope" }
    BadRequest:
      description: 请求错误
      content:
        application/json:
          schema: { $ref: "#/components/schemas/ErrorEnvelope" }
    Unauthorized:
      description: 未登录
      content:
        application/json:
          schema: { $ref: "#/components/schemas/ErrorEnvelope" }
    Forbidden:
      description: 无权限
      content:
        application/json:
          schema: { $ref: "#/components/schemas/ErrorEnvelope" }
    NotFound:
      description: 不存在
      content:
        application/json:
          schema: { $ref: "#/components/schemas/ErrorEnvelope" }
```

- [ ] **Step 5: 注册 v2 文档路由**

修改 `internal/server/docs.go`，追加第二个路由：

```go
	app.Get("/api/docs/openapi-v2.yaml", func(c fiber.Ctx) error {
		data, err := docsFS.ReadFile("docs/openapi-v2.yaml")
		if err != nil {
			return fiber.NewError(fiber.StatusNotFound, "文档不存在")
		}
		c.Set("Content-Type", "application/yaml")
		return c.Send(data)
	})
```

把一期 `openapi.yaml` 的 `description` 改为：

```yaml
  description: BBS 论坛后端 API(第一期完整契约)。二期附件能力文档见 /api/docs/openapi-v2.yaml
```

- [ ] **Step 6: 运行测试确认通过**

Run: `go test ./internal/server/ -run TestDocs`

Expected: PASS。

- [ ] **Step 7: 提交**

```bash
git add internal/storage/storage.go internal/server/docs.go internal/server/docs_test.go internal/server/docs/openapi-v2.yaml internal/server/docs/openapi.yaml
git commit -m "docs: 二期独立 OpenAPI v2 文档与存储工厂"
```

---

### Task 4: S3(MinIO) 存储适配

**Files:**
- Modify: `go.mod` / `go.sum`（新增 minio-go）
- Create: `internal/storage/s3.go`
- Create: `internal/storage/s3_integration_test.go`

**Interfaces:**
- Produces:
  - `type S3Options struct { Endpoint, AccessKey, SecretKey, Bucket, Region string; UseSSL bool }`
  - `func NewS3(opts S3Options) (*S3, error)`
  - `*S3` 实现 `Storage`。

- [ ] **Step 1: 添加依赖**

Run: `go get github.com/minio/minio-go/v7@latest`

Expected: 成功更新 `go.mod`。

- [ ] **Step 2: 写失败集成测试**

`internal/storage/s3_integration_test.go`：

```go
//go:build integration

package storage

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
)

func TestS3SaveOpenDelete(t *testing.T) {
	endpoint := os.Getenv("S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("未设置 S3_ENDPOINT")
	}
	ctx := context.Background()
	s, err := NewS3(S3Options{
		Endpoint:  endpoint,
		AccessKey: os.Getenv("S3_ACCESS_KEY"),
		SecretKey: os.Getenv("S3_SECRET_KEY"),
		Bucket:    os.Getenv("S3_BUCKET"),
		Region:    os.Getenv("S3_REGION"),
		UseSSL:    os.Getenv("S3_USE_SSL") == "true",
	})
	if err != nil {
		t.Fatalf("NewS3() error = %v", err)
	}
	key := "attachments/202608/itest.txt"
	if err := s.Save(ctx, key, strings.NewReader("minio"), 5, "text/plain"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	rc, err := s.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	data, _ := io.ReadAll(rc)
	rc.Close()
	if string(data) != "minio" {
		t.Errorf("data = %q, want minio", data)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
}
```

- [ ] **Step 3: 运行测试确认失败**

Run: `S3_ENDPOINT=http://127.0.0.1:9000 S3_ACCESS_KEY=minioadmin S3_SECRET_KEY=minioadmin S3_BUCKET=bbs S3_REGION=us-east-1 go test -tags=integration ./internal/storage/`

Expected: FAIL（`NewS3` 未定义）。

- [ ] **Step 4: 实现 S3 存储**

`internal/storage/s3.go`：

```go
package storage

import (
	"context"
	"io"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type S3Options struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	Region    string
	UseSSL    bool
}

type S3 struct {
	client *minio.Client
	bucket string
}

func NewS3(opts S3Options) (*S3, error) {
	client, err := minio.New(opts.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(opts.AccessKey, opts.SecretKey, ""),
		Secure: opts.UseSSL,
	})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	exists, err := client.BucketExists(ctx, opts.Bucket)
	if err != nil {
		return nil, err
	}
	if !exists {
		if err := client.MakeBucket(ctx, opts.Bucket, minio.MakeBucketOptions{Region: opts.Region}); err != nil {
			return nil, err
		}
	}
	return &S3{client: client, bucket: opts.Bucket}, nil
}

func (s *S3) Save(ctx context.Context, key string, src io.Reader, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, src, size, minio.PutObjectOptions{ContentType: contentType})
	return err
}

func (s *S3) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	return s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
}

func (s *S3) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}
```

- [ ] **Step 5: 运行测试确认通过**

Run: `S3_ENDPOINT=http://127.0.0.1:9000 S3_ACCESS_KEY=minioadmin S3_SECRET_KEY=minioadmin S3_BUCKET=bbs S3_REGION=us-east-1 go test -tags=integration ./internal/storage/`

Expected: PASS（需先执行 Task 10 的 `make minio-up` 启动 MinIO；若 MinIO 未启动，测试会失败，不要跳过）。

- [ ] **Step 6: 提交**

```bash
git add internal/storage/s3.go internal/storage/s3_integration_test.go go.mod go.sum
git commit -m "feat: S3 兼容(MinIO)存储适配"
```

---

### Task 5: 附件 Service 核心

**Files:**
- Create: `internal/attachment/dto.go`
- Create: `internal/attachment/repo.go`
- Create: `internal/attachment/service.go`
- Create: `internal/attachment/service_test.go`

**Interfaces:**
- Consumes: `storage.Storage`、`model.Attachment`、`config.Config`。
- Produces:
  - `type FileInput struct { Header *multipart.FileHeader; File multipart.File }`
  - `type AttachmentDTO struct`（字段见 Task 5 Step 3 代码）
  - `func ToAttachmentDTO(a *model.Attachment) AttachmentDTO`
  - `func NewService(db *gorm.DB, st storage.Storage, cfg *config.Config) *Service`
  - `func (s *Service) Upload(ctx context.Context, userID int64, files []FileInput) ([]AttachmentDTO, error)`
  - `func (s *Service) ListMine(ctx context.Context, userID int64, status string, page, pageSize int) ([]AttachmentDTO, int64, error)`
  - `func (s *Service) Delete(ctx context.Context, id, userID int64, role string) error`
  - `func (s *Service) OpenFile(ctx context.Context, id int64) (*model.Attachment, io.ReadCloser, error)`
  - `func (s *Service) Bind(ctx context.Context, ids []int64, userID int64, targetType string, targetID int64) error`
  - `func (s *Service) BindTx(tx *gorm.DB, ids []int64, userID int64, targetType string, targetID int64) error`
  - `func (s *Service) UnbindTarget(ctx context.Context, targetType string, targetID int64) error`
  - `func (s *Service) UnbindTargetTx(tx *gorm.DB, targetType string, targetID int64) error`
  - `func (s *Service) ListByTargets(ctx context.Context, targetType string, targetIDs []int64) (map[int64][]AttachmentDTO, error)`

- [ ] **Step 1: 写失败测试**

`internal/attachment/service_test.go`（integration tag）：

```go
//go:build integration

package attachment

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"os"
	"strconv"
	"testing"

	"gorm.io/gorm"

	"bbs/internal/config"
	"bbs/internal/database"
	"bbs/internal/model"
	"bbs/internal/storage"
)

func testService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("未设置 TEST_DATABASE_URL")
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	cfg := &config.Config{AttachmentMaxSizeMB: 20, AttachmentMaxFiles: 9, AttachmentMaxPerContent: 20}
	return NewService(db, storage.NewLocal(t.TempDir()), cfg), db
}

type mockFile struct{ *bytes.Reader }

func newMockFile(data string) *mockFile { return &mockFile{bytes.NewReader([]byte(data))} }

func makeFile(t *testing.T, name, content string) FileInput {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("files", name)
	_, _ = fw.Write([]byte(content))
	_ = w.Close()
	return FileInput{
		Header: &multipart.FileHeader{Filename: name, Size: int64(len(content))},
		File:   newMockFile(content),
	}
}

func createUser(t *testing.T, db *gorm.DB) int64 {
	t.Helper()
	u := &model.User{
		Username: "att_" + os.Getenv("ATT_TEST_ID"), Email: "att@example.com",
		PasswordHash: "x", Role: "user", Status: "normal",
	}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u.ID
}

func TestUploadCreatesPendingAttachment(t *testing.T) {
	svc, db := testService(t)
	uid := createUser(t, db)
	dtos, err := svc.Upload(context.Background(), uid, []FileInput{makeFile(t, "a.txt", "hello")})
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if len(dtos) != 1 {
		t.Fatalf("len = %d, want 1", len(dtos))
	}
	if dtos[0].Status != "pending" || dtos[0].Kind != "file" {
		t.Errorf("DTO = %+v, want pending/file", dtos[0])
	}
	if dtos[0].URL != "/api/v2/attachments/"+strconv.FormatInt(dtos[0].ID, 10)+"/file" {
		t.Errorf("URL = %q", dtos[0].URL)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `ATT_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go test -tags=integration ./internal/attachment/`

Expected: FAIL（`attachment` 包不存在）。

- [ ] **Step 3: 实现 DTO**

`internal/attachment/dto.go`：

```go
package attachment

import (
	"strconv"
	"time"

	"bbs/internal/model"
)

type AttachmentDTO struct {
	ID           int64     `json:"id"`
	UploaderID   int64     `json:"uploader_id"`
	TargetType   string    `json:"target_type"`
	TargetID     int64     `json:"target_id"`
	OriginalName string    `json:"original_name"`
	ContentType  string    `json:"content_type"`
	Size         int64     `json:"size"`
	SHA256       string    `json:"sha256"`
	Width        *int      `json:"width"`
	Height       *int      `json:"height"`
	Kind         string    `json:"kind"`
	Status       string    `json:"status"`
	URL          string    `json:"url"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func ToAttachmentDTO(a *model.Attachment) AttachmentDTO {
	return AttachmentDTO{
		ID: a.ID, UploaderID: a.UploaderID, TargetType: a.TargetType, TargetID: a.TargetID,
		OriginalName: a.OriginalName, ContentType: a.ContentType, Size: a.Size,
		SHA256: a.SHA256, Width: a.Width, Height: a.Height, Kind: a.Kind, Status: a.Status,
		URL:       "/api/v2/attachments/" + strconv.FormatInt(a.ID, 10) + "/file",
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
}
```

- [ ] **Step 4: 实现 Repo**

`internal/attachment/repo.go`：

```go
package attachment

import (
	"errors"

	"gorm.io/gorm"

	"bbs/internal/model"
)

var ErrNotFound = errors.New("记录不存在")

type Repo struct{ db *gorm.DB }

func NewRepo(db *gorm.DB) *Repo { return &Repo{db: db} }

func (r *Repo) Create(a *model.Attachment) error { return r.db.Create(a).Error }

func (r *Repo) FindByID(id int64) (*model.Attachment, error) {
	var a model.Attachment
	if err := r.db.First(&a, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (r *Repo) FindActiveByID(id int64) (*model.Attachment, error) {
	var a model.Attachment
	if err := r.db.Where("id = ? AND status = 'active'", id).First(&a).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &a, nil
}

func (r *Repo) ListMine(uploaderID int64, status string, page, pageSize int) ([]model.Attachment, int64, error) {
	q := r.db.Model(&model.Attachment{}).Where("uploader_id = ?", uploaderID)
	if status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.Attachment
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repo) FindPendingByIDsTx(tx *gorm.DB, ids []int64, userID int64) ([]model.Attachment, error) {
	var items []model.Attachment
	if err := tx.Where("id IN ? AND uploader_id = ? AND status = 'pending' AND target_type = '' AND deleted_at IS NULL", ids, userID).
		Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) BindTx(tx *gorm.DB, ids []int64, targetType string, targetID int64) error {
	return tx.Model(&model.Attachment{}).
		Where("id IN ? AND status = 'pending' AND target_type = '' AND deleted_at IS NULL", ids).
		Updates(map[string]any{"target_type": targetType, "target_id": targetID, "status": "active"}).Error
}

func (r *Repo) UnbindTargetTx(tx *gorm.DB, targetType string, targetID int64) error {
	return tx.Model(&model.Attachment{}).
		Where("target_type = ? AND target_id = ? AND status = 'active' AND deleted_at IS NULL", targetType, targetID).
		Updates(map[string]any{"target_type": "", "target_id": 0, "status": "pending"}).Error
}

func (r *Repo) ListByTargets(targetType string, targetIDs []int64) ([]model.Attachment, error) {
	var items []model.Attachment
	if err := r.db.Where("target_type = ? AND target_id IN ? AND status = 'active' AND deleted_at IS NULL", targetType, targetIDs).
		Order("id ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repo) SoftDelete(id int64) error {
	return r.db.Delete(&model.Attachment{}, id).Error
}
```

- [ ] **Step 5: 实现 Service**

`internal/attachment/service.go`：

```go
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
			cfg, err := image.DecodeConfig(f.File)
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
```

- [ ] **Step 6: 运行测试确认通过**

Run: `ATT_TEST_ID=$(date +%s) TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go test -tags=integration ./internal/attachment/ -run TestUploadCreatesPendingAttachment`

Expected: PASS（`mockFile` 已基于 `bytes.Reader`，无需额外修正）。

- [ ] **Step 7: 提交**

```bash
git add internal/attachment/ go.mod go.sum
git commit -m "feat: 附件上传/列表/删除/文件读取与绑定服务"
```

---

### Task 2: 配置新增

**Files:**
- Modify: `internal/config/config.go:15-32`
- Modify: `internal/config/config_test.go`
- Modify: `.env.example`

**Interfaces:**
- Produces: `config.Config` 新增字段：`StorageDriver string`、`S3Endpoint string`、`S3AccessKey string`、`S3SecretKey string`、`S3Bucket string`、`S3Region string`、`S3UseSSL bool`、`AttachmentMaxSizeMB int64`、`AttachmentMaxFiles int`、`AttachmentMaxPerContent int`。

- [ ] **Step 1: 写失败测试**

在 `internal/config/config_test.go` 追加：

```go
func TestLoadAttachmentDefaults(t *testing.T) {
	t.Setenv("STORAGE_DRIVER", "")
	t.Setenv("ATTACHMENT_MAX_SIZE_MB", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.StorageDriver != "local" {
		t.Errorf("StorageDriver = %q, want local", cfg.StorageDriver)
	}
	if cfg.S3Endpoint != "http://localhost:9000" {
		t.Errorf("S3Endpoint = %q", cfg.S3Endpoint)
	}
	if cfg.S3Bucket != "bbs" {
		t.Errorf("S3Bucket = %q, want bbs", cfg.S3Bucket)
	}
	if cfg.AttachmentMaxSizeMB != 20 {
		t.Errorf("AttachmentMaxSizeMB = %d, want 20", cfg.AttachmentMaxSizeMB)
	}
	if cfg.AttachmentMaxFiles != 9 {
		t.Errorf("AttachmentMaxFiles = %d, want 9", cfg.AttachmentMaxFiles)
	}
	if cfg.AttachmentMaxPerContent != 20 {
		t.Errorf("AttachmentMaxPerContent = %d, want 20", cfg.AttachmentMaxPerContent)
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/config/ -run TestLoadAttachmentDefaults`

Expected: FAIL（字段不存在）。

- [ ] **Step 3: 实现配置字段**

在 `internal/config/config.go` 的 `Config` 结构体中追加：

```go
	StorageDriver         string `env:"STORAGE_DRIVER" envDefault:"local"`
	S3Endpoint            string `env:"S3_ENDPOINT" envDefault:"http://localhost:9000"`
	S3AccessKey           string `env:"S3_ACCESS_KEY" envDefault:"minioadmin"`
	S3SecretKey           string `env:"S3_SECRET_KEY" envDefault:"minioadmin"`
	S3Bucket              string `env:"S3_BUCKET" envDefault:"bbs"`
	S3Region              string `env:"S3_REGION" envDefault:"us-east-1"`
	S3UseSSL              bool   `env:"S3_USE_SSL" envDefault:"false"`
	AttachmentMaxSizeMB   int64  `env:"ATTACHMENT_MAX_SIZE_MB" envDefault:"20"`
	AttachmentMaxFiles    int    `env:"ATTACHMENT_MAX_FILES" envDefault:"9"`
	AttachmentMaxPerContent int `env:"ATTACHMENT_MAX_PER_CONTENT" envDefault:"20"`
```

`.env.example` 追加：

```dotenv
# 存储
STORAGE_DRIVER=local
S3_ENDPOINT=http://localhost:9000
S3_ACCESS_KEY=minioadmin
S3_SECRET_KEY=minioadmin
S3_BUCKET=bbs
S3_REGION=us-east-1
S3_USE_SSL=false

# 附件
ATTACHMENT_MAX_SIZE_MB=20
ATTACHMENT_MAX_FILES=9
ATTACHMENT_MAX_PER_CONTENT=20
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/config/`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/config/config.go internal/config/config_test.go .env.example
git commit -m "feat: 附件与 S3 存储配置"
```

---

### Task 3: 存储抽象与本地实现

**Files:**
- Create: `internal/storage/storage.go`
- Create: `internal/storage/local.go`
- Create: `internal/storage/local_test.go`

**Interfaces:**
- Produces:
  - `type Storage interface { Save(ctx context.Context, key string, src io.Reader, size int64, contentType string) error; Open(ctx context.Context, key string) (io.ReadCloser, error); Delete(ctx context.Context, key string) error }`
  - `func NewLocal(root string) *Local`
  - `type Local struct{ root string }`

- [ ] **Step 1: 写失败测试**

`internal/storage/local_test.go`：

```go
package storage

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestLocalSaveOpenDelete(t *testing.T) {
	ctx := context.Background()
	s := NewLocal(t.TempDir())
	key := "attachments/202608/u1.jpg"

	if err := s.Save(ctx, key, strings.NewReader("hello"), 5, "image/jpeg"); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	rc, err := s.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer rc.Close()
	data, _ := io.ReadAll(rc)
	if string(data) != "hello" {
		t.Errorf("data = %q, want hello", data)
	}
	if err := s.Delete(ctx, key); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := s.Open(ctx, key); err == nil {
		t.Error("删除后 Open() 应报错")
	}
}

func TestLocalRejectsPathTraversal(t *testing.T) {
	s := NewLocal(t.TempDir())
	if err := s.Save(context.Background(), "../../evil.txt", strings.NewReader("x"), 1, "text/plain"); err == nil {
		t.Fatal("路径穿越 key 应被拒绝")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/storage/`

Expected: FAIL（`storage` 包不存在）。

- [ ] **Step 3: 实现接口与本地存储**

`internal/storage/storage.go`：

```go
package storage

import (
	"context"
	"io"
)

type Storage interface {
	Save(ctx context.Context, key string, src io.Reader, size int64, contentType string) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}
```

`internal/storage/local.go`：

```go
package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Local struct{ root string }

func NewLocal(root string) *Local { return &Local{root: root} }

func (s *Local) path(key string) (string, error) {
	cleanRoot := filepath.Clean(s.root)
	p := filepath.Clean(filepath.Join(cleanRoot, filepath.FromSlash(key)))
	if p != cleanRoot && !strings.HasPrefix(p, cleanRoot+string(filepath.Separator)) {
		return "", errors.New("非法存储路径")
	}
	return p, nil
}

func (s *Local) Save(ctx context.Context, key string, src io.Reader, _ int64, _ string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	dst, err := os.Create(p)
	if err != nil {
		return err
	}
	defer dst.Close()
	_, err = io.Copy(dst, src)
	return err
}

func (s *Local) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}

func (s *Local) Delete(ctx context.Context, key string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	err = os.Remove(p)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/storage/`

Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/storage/
git commit -m "feat: 存储抽象与本地磁盘实现"
```

---

### Task 1: 附件迁移与模型

**Files:**
- Create: `migrations/000007_attachments.up.sql`
- Create: `migrations/000007_attachments.down.sql`
- Create: `internal/model/attachment.go`
- Modify: `internal/database/migrate_test.go:26`

**Interfaces:**
- Produces: `model.Attachment` 结构体（字段见下方代码），后续 Task 5/6/9 使用。

- [ ] **Step 1: 写失败测试**

修改 `internal/database/migrate_test.go`，把核心表数量断言从 `13` 改为 `14`，并在表名列表中追加 `'attachments'`：

```go
	if err := db.Raw(
		"SELECT count(*) FROM information_schema.tables WHERE table_name IN ('users', 'refresh_tokens', 'boards', 'threads', 'posts', 'likes', 'favorites', 'notifications', 'messages', 'follows', 'reports', 'moderation_logs', 'sensitive_words', 'attachments')",
	).Scan(&n).Error; err != nil {
		t.Fatalf("查询表失败: %v", err)
	}
	if n != 14 {
		t.Errorf("核心表数量 = %d, want 14", n)
	}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go test -tags=integration ./internal/database/ -run TestMigrateUp`

Expected: FAIL（迁移尚未创建 attachments 表，计数为 13）。

- [ ] **Step 3: 添加迁移文件**

`migrations/000007_attachments.up.sql`：

```sql
CREATE TABLE attachments (
    id            BIGSERIAL PRIMARY KEY,
    uploader_id   BIGINT NOT NULL REFERENCES users(id),
    target_type   TEXT NOT NULL DEFAULT '',
    target_id     BIGINT NOT NULL DEFAULT 0,
    original_name TEXT NOT NULL,
    storage_key   TEXT NOT NULL UNIQUE,
    content_type  TEXT NOT NULL,
    size          BIGINT NOT NULL,
    sha256        TEXT NOT NULL DEFAULT '',
    width         INTEGER,
    height        INTEGER,
    kind          TEXT NOT NULL DEFAULT 'file',
    status        TEXT NOT NULL DEFAULT 'pending',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at    TIMESTAMPTZ
);

CREATE INDEX idx_attachments_uploader ON attachments (uploader_id, deleted_at);
CREATE INDEX idx_attachments_target ON attachments (target_type, target_id, deleted_at);
CREATE INDEX idx_attachments_status ON attachments (status, deleted_at);
```

`migrations/000007_attachments.down.sql`：

```sql
DROP TABLE attachments;
```

- [ ] **Step 4: 添加模型**

`internal/model/attachment.go`：

```go
package model

import (
	"time"

	"gorm.io/gorm"
)

type Attachment struct {
	ID           int64          `gorm:"primaryKey" json:"id"`
	UploaderID   int64          `gorm:"not null;index" json:"uploader_id"`
	TargetType   string         `gorm:"size:16;not null;default:''" json:"target_type"`
	TargetID     int64          `gorm:"not null;default:0" json:"target_id"`
	OriginalName string         `gorm:"size:255;not null" json:"original_name"`
	StorageKey   string         `gorm:"size:512;not null;uniqueIndex" json:"-"`
	ContentType  string         `gorm:"size:128;not null" json:"content_type"`
	Size         int64          `gorm:"not null" json:"size"`
	SHA256       string         `gorm:"size:64;not null;default:''" json:"sha256"`
	Width        *int           `json:"width"`
	Height       *int           `json:"height"`
	Kind         string         `gorm:"size:16;not null;default:file" json:"kind"`
	Status       string         `gorm:"size:16;not null;default:pending" json:"status"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`
}
```

- [ ] **Step 5: 运行迁移并验证测试通过**

Run: `DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go run ./cmd/migrate`

Run: `TEST_DATABASE_URL='postgres://bbs:bbs@localhost:5433/bbs?sslmode=disable' go test -tags=integration ./internal/database/ -run TestMigrateUp`

Expected: 迁移完成，测试 PASS。

- [ ] **Step 6: 提交**

```bash
git add migrations/000007_attachments.up.sql migrations/000007_attachments.down.sql internal/model/attachment.go internal/database/migrate_test.go
git commit -m "feat: 附件表迁移与模型"
```

---
