# BBS 论坛项目

一个面向真实上线的中型在线论坛后端,基于 **Go + Fiber v3 + GORM + PostgreSQL**,第一期交付完整 REST API。

## 技术栈

- Go 1.24+ / Fiber v3 / GORM(pgx)
- PostgreSQL(业务数据 + pg_trgm 中文全文搜索)
- Redis(缓存、限流、asynq 任务队列)
- asynq(异步任务:邮件、通知)
- Prometheus 指标、slog 结构化日志、golang-migrate SQL 迁移

## 目录结构

```text
cmd/server       # API 服务入口
cmd/worker       # asynq 异步任务消费
cmd/migrate      # 数据库迁移
cmd/initadmin    # 初始管理员创建
internal/        # auth/user/forum/search/notification/message/follow/admin 等领域
pkg/filter       # Aho-Corasick 敏感词过滤机
migrations/      # SQL 迁移与 seed
deploy/          # systemd、nginx、部署文档(Docker 化占位)
docs/            # 设计/计划文档
```

## 快速开始

前置依赖:PostgreSQL 15+、Redis 7+(本机无 Redis 时可直接用官方源码编译,见 deploy/README.md)。

```bash
cp .env.example .env          # 按需修改环境变量
export $(grep -v '^#' .env | xargs)
make migrate-up               # 建表 + seed(初始版块/敏感词)
make dev                      # 启动 API 服务
```

常用命令:

| 命令 | 说明 |
| --- | --- |
| `make build` | 编译 server/worker/migrate 到 bin/ |
| `make dev` | 运行 API 服务 |
| `make migrate-up` / `make migrate-down` | 迁移升级 / 回滚一个版本 |
| `make admin-user` | 创建初始管理员(需 ADMIN_USERNAME/ADMIN_PASSWORD/ADMIN_EMAIL) |
| `make test` | 单元 + 集成测试(集成需本机 PostgreSQL/Redis) |
| `make test-integration` | 仅集成测试 |
| `make vet` | 静态检查 |
| `make api-test` | 启动服务并冒烟测试全部 API(需本机 PostgreSQL/Redis) |
| `make minio-up` / `make minio-down` | 启动/停止本地 MinIO(S3 兼容对象存储) |

本地开发 OSS 功能：执行 `make minio-up` 启动 MinIO（API `localhost:9000`、控制台 `localhost:9001`，账号 `minioadmin`），`.env` 中设置 `STORAGE_DRIVER=s3` 即可使用 S3 兼容存储；无云服务成本。若 Docker Hub 不可达，可直接下载 MinIO 二进制运行（`curl -fsSL https://dl.min.io/server/minio/release/linux-amd64/minio -o /tmp/minio && chmod +x /tmp/minio`）。

## API 文档

启动服务后访问:

- OpenAPI 3.0:`/api/docs/openapi.yaml`
- 健康检查:`/healthz`(存活)、`/readyz`(依赖就绪)
- 指标:`/metrics`(Prometheus)

## 部署

推荐 **Docker 部署**：`docker compose up -d --build` 一键启动 PostgreSQL、Redis、MinIO、API 与 worker，详见 [deploy/docker/README.md](deploy/docker/README.md)。

裸机部署(systemd + nginx)步骤见 [deploy/README.md](deploy/README.md)。

## 测试

```bash
make vet
make test-unit
make test-integration   # 需要 TEST_DATABASE_URL / TEST_REDIS_ADDR(默认指向本机)
make api-test           # 全接口冒烟测试:自动迁移、创建管理员、启动服务并逐项断言
```

`scripts/api_test.sh` 默认连接 `postgres://bbs:bbs@localhost:5432/bbs` 与 `localhost:6379`,
可通过 `DATABASE_URL`、`REDIS_ADDR`、`PORT` 环境变量覆盖;邮箱验证与验证码在测试服务中默认关闭。

CI(GitHub Actions)在 push/PR 时自动执行全部检查,PostgreSQL/Redis 由 CI services 提供。

## 第一期功能

- 用户:注册、登录、JWT 双令牌、邮箱验证、找回密码、图形验证码、资料、头像
- 论坛:版块、发帖、回复(楼中楼)、点赞、收藏、置顶/精华
- 互动:站内通知(回复/点赞/@)、私信、关注
- 搜索:PostgreSQL pg_trgm 中文全文搜索 + 热词缓存
- 治理:举报审核、删帖/移帖、封禁、敏感词过滤、审计日志
- 基础设施:统一响应/错误码、限流预留、指标、健康检查、优雅停机、迁移、CI

## 后续演进(第二期)

运营玩法(积分/签到/投票)、完整附件能力、WebSocket 实时通知、第三方登录、Docker 化部署、独立搜索引擎。

二期已交付：完整附件能力（批量上传/绑定/删除/访问、本地与 MinIO 存储、头像裁剪），OpenAPI v2 文档见 `/api/docs/openapi-v2.yaml`。WebSocket 实时通知不在本期范围。

二期继续交付：运营玩法（积分/等级、签到、排行榜、投票帖、付费附件解锁）。
