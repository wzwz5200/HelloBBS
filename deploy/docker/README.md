# Docker 部署指南

本项目已提供完整的 Docker 化部署：`Dockerfile` 多阶段构建，`docker-compose.yml` 一键编排数据库、缓存、对象存储、API 与异步 worker。

## 服务清单

| 服务 | 镜像 | 端口 | 说明 |
| --- | --- | --- | --- |
| `postgres` | postgres:16-alpine | 5432 | 业务数据库，数据卷持久化 |
| `redis` | redis:7-alpine | 6379 | 缓存/限流/asynq 队列，AOF 持久化 |
| `minio` | minio/minio:latest | 9000 / 9001 | S3 兼容对象存储（附件/头像） |
| `migrate` | 项目构建 | - | 一次性任务：建表 + seed，跑完退出 |
| `api` | 项目构建 | 8080 | BBS REST API |
| `worker` | 项目构建 | - | asynq 异步任务消费 |
| `initadmin` | 项目构建 | - | 手动执行：创建初始管理员 |

常驻容器共 5 个（postgres / redis / minio / api / worker），`migrate` 与 `initadmin` 为一次性任务。

## 快速开始

前置要求：Docker 24+、Docker Compose v2。

```bash
cp .env.example .env
# 按需修改 .env，至少确认 JWT_SECRET、数据库密码等

docker compose up -d --build
```

首次启动会自动完成：

1. 构建项目镜像（server / worker / migrate / initadmin 四个二进制）
2. 启动 postgres、redis、minio 并等待健康检查通过
3. 执行数据库迁移与 seed
4. 启动 api（8080）与 worker

验证：

```bash
docker compose ps
curl http://localhost:8080/healthz
curl http://localhost:8080/readyz
curl http://localhost:8080/api/docs/openapi-v2.yaml
```

## 创建初始管理员

```bash
ADMIN_USERNAME=admin \
ADMIN_PASSWORD='强密码' \
ADMIN_EMAIL=admin@example.com \
docker compose --profile tools run --rm initadmin
```

未显式设置时默认 `admin / Admin@123456 / admin@example.com`，仅建议本地开发使用。该服务带有 `tools` profile，不会随 `docker compose up` 自动启动。

## 常用命令

```bash
make docker-up          # 构建并启动全部服务
make docker-down        # 停止全部服务(保留数据卷)
make docker-logs        # 跟踪日志
make docker-migrate     # 手动重跑迁移
make docker-admin       # 创建管理员(需 ADMIN_* 环境变量)
```

## 数据与卷

- `postgres_data`：PostgreSQL 数据
- `redis_data`：Redis AOF 数据
- `minio_data`：MinIO 对象数据
- `./uploads`：本地上传目录（`STORAGE_DRIVER=local` 时使用），已挂载到容器

清理并重置全部数据（不可恢复，谨慎使用）：

```bash
docker compose down -v
```

## 附件存储

默认 `STORAGE_DRIVER=local`，文件写入 `./uploads`。若启用 S3 兼容存储：

```dotenv
STORAGE_DRIVER=s3
S3_ENDPOINT=http://minio:9000
S3_ACCESS_KEY=minioadmin
S3_SECRET_KEY=minioadmin
S3_BUCKET=bbs
```

MinIO 控制台：http://localhost:9001（`minioadmin / minioadmin`）。bucket 由应用启动时自动创建。

## 生产注意事项

- 修改 `.env` 中的 `JWT_SECRET`、数据库密码、MinIO 密码；生产环境不要使用默认值
- 如数据库/Redis/MinIO 不需要对外暴露，可移除 `docker-compose.yml` 中对应 `ports` 段，仅保留 api 的 8080
- 上传目录与数据卷请定期备份（`pg_dump`、Redis RDB/AOF、MinIO 数据）
- 日志收集：`docker compose logs` 或接入外部日志系统；`/metrics` 可接 Prometheus
