# BBS 二期：完整附件能力设计文档

- 日期：2026-08-16
- 状态：已确认（待用户 review）
- 技术栈：Go + Fiber v3 + GORM + PostgreSQL + Redis + MinIO（S3 兼容）

## 1. 背景与目标

一期只提供“头像单文件上传到本地磁盘”，没有通用附件、附件元数据、存储抽象或裁剪能力。本设计补齐二期“完整附件能力”：

- 帖子/回复支持批量上传图片与文件，绑定后随内容展示；
- 附件有独立元数据表，支持删除与访问控制；
- 存储抽象为接口，本地磁盘与 S3 兼容对象存储（MinIO）可配置切换，将来可直接对接云 OSS；
- 头像支持服务端裁剪与缩放；
- 二期接口使用独立的 OpenAPI 文档，不改动一期 OpenAPI 主文档。

## 2. 非目标

- 不做 WebSocket 实时通知；
- 不做视频/音频转码、病毒扫描、对象生命周期策略、CDN 签名 URL；
- 不做完整 Docker 化部署（仅提供本地 MinIO 编排文件）；
- 不做第三方登录、积分/签到/投票、独立搜索引擎；
- 不修改一期 `/api/docs/openapi.yaml` 的既有内容，只在其描述中增加指向二期文档的链接。

## 3. 总体架构

延续模块化单体，新增两个边界清晰的单元：

- `internal/attachment`：附件领域（上传校验、绑定/解绑、删除、文件流出、头像裁剪）；
- `internal/storage`：存储抽象与适配器（local / s3）。

服务在 `server.New` 中组合：先由 `storage.New(cfg)` 创建存储实例，再创建附件 Service 与 Handler，挂载到 `/api/v2`。

### 3.1 存储接口

```go
type Storage interface {
    Save(ctx context.Context, key string, src io.Reader, size int64, contentType string) error
    Open(ctx context.Context, key string) (io.ReadCloser, error)
    Delete(ctx context.Context, key string) error
}
```

- `LocalStorage`：写入 `UPLOAD_DIR` 对应子目录，key 由服务端生成，不存在路径穿越问题；
- `S3Storage`：基于 `github.com/minio/minio-go/v7`，连接 S3 兼容端点，启动时自动确保 bucket 存在；
- 通过 `STORAGE_DRIVER=local|s3` 切换；S3 模式使用 `S3_ENDPOINT / S3_ACCESS_KEY / S3_SECRET_KEY / S3_BUCKET / S3_REGION / S3_USE_SSL`。

对象 key 格式：

- 通用附件：`attachments/{yyyyMM}/{uuid}{ext}`
- 头像：`avatars/{userID}/{uuid}.jpg`

扩展名由服务端按检测出的 MIME 映射，不信任客户端文件名。

## 4. 数据模型

新增迁移 `000007_attachments`，表结构：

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

字段约定：

- `target_type` / `target_id`：`'' / 0` 表示未绑定（pending）；`thread` / `post` 表示绑定到帖子/回复；`avatar` 表示头像记录，`target_id` 为用户 ID；
- `kind`：`image`（图片，记录宽高）或 `file`（其他文件）；
- `status`：`pending`（未绑定）或 `active`（已绑定/头像，可公开访问）；
- 删除采用软删除（`deleted_at`），同时立即删除存储对象；存储删除失败仅记日志，URL 仍因软删除返回 404。

## 5. 上传与绑定流程

采用“上传与绑定分离”：

1. 客户端调 `POST /api/v2/attachments` 上传一个或多个文件，服务端校验、写入存储、记录元数据，返回附件列表（status=`pending`）；
2. 发帖/编辑帖子/回复时提交 `attachment_ids`，服务端校验归属后绑定，status 变为 `active`；
3. 绑定前文件不公开，`GET /api/v2/attachments/:id/file` 对 pending 记录返回 404。

帖子/回复的正文仍为纯文本，附件以 DTO 中的 `attachments` 列表返回，前端单独渲染。

### 5.1 绑定规则

- `attachment_ids` 必须全部属于当前用户；
- 每个附件必须为 `pending` 且未绑定；
- 单篇内容最多绑定 `ATTACHMENT_MAX_PER_CONTENT`（默认 20）个附件；
- 编辑内容时，新列表替换旧列表：未再引用的旧附件自动解绑回 `pending`，可复用或由用户删除；
- 删除帖子/回复时，其附件自动解绑为 `pending`，不删除存储对象。

## 6. 上传校验

- 单次请求最多 `ATTACHMENT_MAX_FILES`（默认 9）个文件；
- 单文件大小上限 `ATTACHMENT_MAX_SIZE_MB`（默认 20MB），单次请求总大小上限 50MB；
- 扩展名白名单：`jpg jpeg png gif webp pdf txt md zip doc docx xls xlsx ppt pptx`；
- 图片额外用 `http.DetectContentType` 校验真实类型并读取宽高；
- 保存时流式写入并通过 `io.TeeReader` 计算 SHA-256，不在内存中保存整个文件。

## 7. API 契约（二期）

所有响应沿用一期统一 Envelope 结构。

### 7.1 附件接口

| 方法 | 路径 | 鉴权 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/v2/attachments` | 登录 | multipart 字段 `files`，多文件上传，返回附件列表 |
| GET | `/api/v2/attachments` | 登录 | 我的附件列表，支持 `status/page/page_size` |
| GET | `/api/v2/attachments/:id/file` | 公开 | 流出文件内容；pending/删除/不存在返回 404 |
| DELETE | `/api/v2/attachments/:id` | 登录 | 本人或 admin 删除（软删 + 删除存储对象） |

`AttachmentDTO`：

```json
{
  "id": 1,
  "uploader_id": 2,
  "target_type": "post",
  "target_id": 10,
  "original_name": "photo.png",
  "content_type": "image/png",
  "size": 102400,
  "width": 800,
  "height": 600,
  "kind": "image",
  "status": "active",
  "url": "/api/v2/attachments/1/file",
  "created_at": "...",
  "updated_at": "..."
}
```

文件流出时：

- 图片：`Content-Disposition: inline`，`Cache-Control: public, max-age=31536000, immutable`；
- 其他文件：`Content-Disposition: attachment; filename*=UTF-8''...`；
- 通过存储接口流式转发，不在内存中缓存整个文件。

### 7.2 头像裁剪

`POST /api/v2/users/me/avatar`（登录）：

- multipart 字段 `file`，允许 `jpeg/png/gif/webp`（gif 取首帧）；
- 可选裁剪参数 `crop_x / crop_y / crop_width / crop_height`，需为整数，裁剪框必须为正方形（边长 ≥ 16）且在图片范围内，否则 400；
- 未提供裁剪参数时自动取居中最大正方形；
- 服务端用 `golang.org/x/image` 裁剪并缩放到 256×256，输出 JPEG；
- 写入存储并创建 `target_type=avatar`、status=`active` 的附件记录，软删并删除旧头像对象，更新 `users.avatar_url` 为 `/api/v2/attachments/{id}/file`。

一期 `/api/v1/users/me/avatar` 保持不变。

### 7.3 论坛接口扩展

- `POST /api/v1/threads`、`PUT /api/v1/threads/:id`、`POST /api/v1/threads/:id/posts`、`PATCH /api/v1/posts/:id` 的请求体新增可选字段 `attachment_ids: []int64`；
- `ThreadDetail`、帖子列表、创建/编辑返回结果中的 DTO 新增 `attachments: []AttachmentDTO`；
- 帖子列表页不加载附件，避免列表性能开销。

## 8. 配置

`.env.example` 新增：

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

`config.Config` 同步增加字段与测试。

## 9. OpenAPI 文档策略

- 新建 `internal/server/docs/openapi-v2.yaml`，title 为 `BBS API v2（二期：附件能力）`，version `2.0.0`；
- 通过 `/api/docs/openapi-v2.yaml` 提供，注册逻辑复用现有 `docs.go` 的 embed 方式；
- v2 文档包含：附件上传/列表/文件访问/删除、头像裁剪、以及论坛接口新增的 `attachment_ids` 字段；
- 一期文档 `openapi.yaml` 仅在其 `info.description` 中追加二期文档链接，其余内容不变；
- `docs_test.go` 同时断言两个文档均可访问且以 `openapi:` 开头。

## 10. 本地 MinIO

新增 `deploy/docker/minio-compose.yml`：

- 服务 `minio`，镜像 `minio/minio:latest`，API 端口 `9000`，控制台端口 `9001`；
- 环境变量 `MINIO_ROOT_USER=minioadmin`、`MINIO_ROOT_PASSWORD=minioadmin`；
- 数据目录使用命名卷 `minio-data`；
- 默认 bucket `bbs` 由应用启动时通过 S3 客户端自动创建。

Makefile 新增：

```make
minio-up:   docker compose -f deploy/docker/minio-compose.yml up -d
minio-down: docker compose -f deploy/docker/minio-compose.yml down
```

## 11. 错误码

新增：`attachment_missing`、`attachment_too_large`、`attachment_type_invalid`、`attachment_limit_exceeded`、`attachment_not_found`、`attachment_forbidden`、`attachment_already_bound`、`attachment_not_bindable`、`crop_invalid`、`storage_error`。

## 12. 测试策略

- 单元测试：存储接口（local 临时目录 / s3 用可替换客户端）、上传校验、SHA-256、绑定/解绑/删除/文件流出、头像裁剪（构造测试图片断言尺寸与输出格式）；
- 集成测试：`STORAGE_DRIVER=s3` 时连接本地 MinIO 跑真实对象读写，标 `integration` tag；
- 接口测试：扩展 `scripts/api_test.sh`，覆盖“登录 → 上传附件 → 发帖绑定 → 公开访问文件 → 编辑解绑 → 删除附件 → 头像裁剪”；
- 回归：现有 `make vet`、`make test-unit`、`make test-integration` 全部保持通过。

## 13. 风险与说明

- MinIO 镜像首次启动需拉取镜像，离线环境可改用本地 MinIO 二进制（已有下载通道）；
- 头像统一输出 JPEG，PNG 透明区域会变为黑色，属可接受取舍；
- 大文件始终流式处理，服务内存占用可控；
- 帖子列表不加载附件，详情与回复列表才加载，避免 N+1 与列表体积膨胀。
