# 裸机部署指南

本文档描述 BBS 后端在生产裸机上的部署步骤(单机即可承载几万注册用户/几千并发的量级)。

## 环境要求

- Ubuntu 22.04+ / Debian 12+
- PostgreSQL 15+
- Redis 7+
- Go 1.24+(仅编译时需要)
- nginx(可选,推荐做 TLS 反代)

## 1. 编译

```bash
make build
```

产出:`bin/server`、`bin/worker`、`bin/migrate`。

## 2. 目录规划

```text
/opt/bbs/
├── bin/            # 三个可执行文件
├── uploads/        # 上传目录(头像等)
└── migrations/     # 可选:保留源码用于迁移
/etc/bbs/bbs.env    # 环境变量(仅 root 可读)
```

```bash
sudo mkdir -p /opt/bbs/bin /opt/bbs/uploads /etc/bbs
sudo cp bin/server bin/worker bin/migrate /opt/bbs/bin/
sudo chown -R www-data:www-data /opt/bbs
```

## 3. 环境变量

参考项目根目录 `.env.example`,写入 `/etc/bbs/bbs.env`:

```bash
APP_ENV=production
HTTP_ADDR=:8080
APP_BASE_URL=https://forum.example.com
CORS_ALLOWED_ORIGINS=https://forum.example.com
JWT_SECRET=<强随机字符串,例如 openssl rand -hex 32>
DATABASE_URL=postgres://bbs:密码@127.0.0.1:5432/bbs?sslmode=disable
REDIS_ADDR=127.0.0.1:6379
EMAIL_VERIFICATION_REQUIRED=true
CAPTCHA_ENABLED=true
SMTP_HOST=smtp.example.com
SMTP_PORT=587
SMTP_USER=...
SMTP_PASSWORD=...
SMTP_FROM=noreply@forum.example.com
UPLOAD_DIR=/opt/bbs/uploads
```

```bash
sudo chmod 600 /etc/bbs/bbs.env
```

## 4. 初始化数据库

创建角色与库(示例,密码自行更换):

```bash
sudo -u postgres psql -c "CREATE ROLE bbs LOGIN PASSWORD '密码';"
sudo -u postgres createdb -O bbs bbs
```

执行迁移与 seed:

```bash
set -a; source /etc/bbs/bbs.env; set +a
cd /opt/bbs && ./bin/migrate
```

创建初始管理员:

```bash
export ADMIN_USERNAME=admin ADMIN_PASSWORD=强密码 ADMIN_EMAIL=admin@example.com
./bin/initadmin
```

## 5. systemd 服务

```bash
sudo cp deploy/systemd/bbs-server.service deploy/systemd/bbs-worker.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now bbs-server bbs-worker
```

查看状态/日志:

```bash
systemctl status bbs-server
journalctl -u bbs-server -f
```

## 6. nginx 反向代理

```bash
sudo cp deploy/nginx/bbs.conf /etc/nginx/sites-available/bbs
sudo ln -s /etc/nginx/sites-available/bbs /etc/nginx/sites-enabled/
sudo nginx -t && sudo systemctl reload nginx
```

生产建议启用 HTTPS(Let's Encrypt / certbot)。`APP_BASE_URL` 与 `CORS_ALLOWED_ORIGINS` 必须与对外域名一致。

## 7. 备份

每日定时备份数据库与上传目录(建议 cron):

```bash
30 3 * * * pg_dump -U bbs bbs | gzip > /var/backups/bbs/$(date +\%F).sql.gz
30 4 * * * rsync -a --delete /opt/bbs/uploads/ /var/backups/bbs/uploads/
```

恢复:`gunzip -c <备份> | psql -U bbs bbs`。

## 8. 运维要点

- 升级:重新编译 → 覆盖 `bin/` → `systemctl restart bbs-server bbs-worker`
- 磁盘:监控 `uploads/` 与 PostgreSQL 数据目录
- 安全:`JWT_SECRET` 更换后所有 access token 立即失效(30 天内 refresh 仍可刷新,需同时清空 `refresh_tokens` 表强制全员重新登录)
- 监控:`/metrics` 接入 Prometheus + Grafana;`/healthz` `/readyz` 用于探活

## 常见问题

- **readyz 503**:PostgreSQL 或 Redis 未启动,检查依赖服务
- **迁移失败**:确认 `DATABASE_URL` 有权限执行 `CREATE EXTENSION pg_trgm`(通常需超级用户或相应权限)
- **邮件不发送**:`SMTP_HOST` 为空时邮件被跳过并记日志(开发模式);生产必须配置 SMTP
