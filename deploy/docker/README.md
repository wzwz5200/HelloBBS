# Docker 化迁移说明(后续)

当前采用**裸机部署**(systemd + nginx)。架构自始至终保持 12-factor:

- 所有配置通过环境变量(`bbs.env` 与容器 `environment` 同源)
- 三个入口命令(`server` / `worker` / `migrate`)均为单二进制
- API 无状态,健康检查 `/healthz`、`/readyz` 可直接作为容器探针

后续 Docker 化的步骤:

1. 编写多阶段 `Dockerfile`(golang 构建 → 精简运行镜像,EXPOSE 8080,入口 `server`)
2. 编写 `docker-compose.yml` 编排 `api`、`worker`、`postgres`、`redis` 四个服务
3. `api` 与 `worker` 使用同一镜像、不同 command;`migrate` 作为一次性任务执行
4. 挂载卷:`/opt/bbs/uploads` → 持久化上传目录;PostgreSQL/Redis 数据卷
5. 健康检查:api 用 `/healthz`,依赖就绪用 `/readyz`
6. 环境变量保持与 `.env.example` 一致,`DATABASE_URL`/`REDIS_ADDR` 指向容器服务名

迁移时无需改动业务代码。
