# BBS 论坛项目设计文档

- 日期:2026-07-31
- 状态:已确认
- 技术栈:Go + Fiber v3 + GORM + PostgreSQL

## 1. 背景与目标

开发一个面向真实上线的中型在线论坛(BBS)。第一期只交付**完整、生产可用的 REST API 后端与文档**,前端由后续团队或本人另行接入。

## 2. 规模与约束

- 定位:真实产品,准备上线运营
- 规模:注册用户几万 ~ 十几万,同时在线几千
- 部署:第一期裸机部署(systemd + nginx);架构保持 12-factor 与无状态,后续无痛迁移到 Docker
- 面向中文用户,界面语言为中文

## 3. 第一期功能范围

第一期必须包含:

- **用户体系(A)**:注册、登录、JWT 会话、邮箱验证、找回密码、个人资料与头像
- **内容功能(B)**:版块分类、发帖、回帖、楼中楼、点赞、收藏、置顶、精华
- **互动功能(C)**:通知(被回复 / 被点赞 / @提及)、私信、关注用户
- **社区治理(D)**:管理员/版主、举报与审核、敏感词过滤、封禁用户、删帖/移帖
- **搜索(E)**:PostgreSQL 全文搜索(标题 + 正文)

第二期预留(不在本期实现):

- 运营玩法(F):积分/等级、签到、排行榜、投票帖
- 完整附件能力(G):图片/文件批量上传、头像裁剪
- WebSocket 实时推送、第三方登录、Elasticsearch/Meilisearch 升级、Docker 化部署

头像上传说明:第一期头像存本地磁盘(配置 `UPLOAD_DIR`,server 提供静态访问),存储抽象为接口,后续可平滑切换 S3/OSS。

## 4. 架构方案

采用**模块化单体 + 异步任务**(已确认的方案 A):

- 一个 Go 代码库,按领域分包,边界清晰,后续可拆分为微服务
- 同步路径只做必要的事务写入,重操作(发邮件、写通知、更新索引、缓存失效)通过 asynq 异步执行
- PostgreSQL 存业务数据并承担全文搜索;Redis 承担缓存、限流、asynq 队列

进程组成(三个入口命令):

| 命令 | 职责 |
| --- | --- |
| `server` | Fiber API 服务,提供全部 REST 接口 |
| `worker` | asynq 任务消费(邮件、通知、索引、缓存失效) |
| `migrate` | golang-migrate 数据库迁移与 seed |

## 5. 技术选型

| 类别 | 选型 |
| --- | --- |
| 语言 | Go 1.24+(以 go.mod 锁定为准) |
| Web 框架 | Fiber v3 |
| ORM | GORM(PostgreSQL 驱动,底层 pgx) |
| 缓存/限流/队列 | go-redis v9 + asynq |
| 鉴权 | golang-jwt/v5(access + refresh) |
| 密码哈希 | argon2id(golang.org/x/crypto) |
| 参数校验 | go-playground/validator/v10 |
| 迁移 | golang-migrate(SQL 文件,不用 GORM AutoMigrate) |
| 日志 | 标准库 slog(JSON 结构化) |
| 指标 | prometheus/client_golang(/metrics) |
| API 文档 | swaggo/swag 自动生成 + Swagger UI |
| 测试 | 标准库 testing + testify |
| 全文搜索 | PostgreSQL FTS + pg_trgm(兼容中文子串),标题列 tsvector 索引 |

全文搜索说明:Postgres 默认分词对中文支持有限,第一期用 pg_trgm 实现中文子串匹配与标题加权,保证可用;预留独立搜索引擎(Meilisearch/ES)的升级路径,搜索逻辑收敛在 search 模块内。

## 6. 目录结构

```text
bbs/
├── cmd/
│   ├── server/main.go
│   ├── worker/main.go
│   └── migrate/main.go
├── internal/
│   ├── config/        # 环境变量配置加载
│   ├── database/      # PostgreSQL 连接、迁移
│   ├── redis/         # Redis 客户端与缓存封装
│   ├── server/        # Fiber 组装、路由、中间件注册
│   ├── middleware/    # JWT、限流、CORS、日志、恢复、请求ID
│   ├── response/      # 统一响应与错误码
│   ├── auth/          # 注册/登录/令牌/验证/找回密码
│   ├── user/          # 资料/头像/关注
│   ├── forum/         # 版块/主题/回复/点赞/收藏/置顶/精华
│   ├── search/        # 全文搜索
│   ├── notification/  # 通知
│   ├── message/       # 私信
│   ├── admin/         # 角色/举报/审核/封禁/敏感词/审计
│   ├── task/          # asynq 任务定义与处理器
│   └── mailer/        # 邮件接口 + SMTP 实现
├── pkg/               # 可复用工具(敏感词过滤等)
├── migrations/        # SQL 迁移与 seed
├── deploy/
│   ├── systemd/       # server.service / worker.service
│   ├── nginx/         # 反向代理配置示例
│   └── docker/        # 占位说明(后续 Docker 化)
├── docs/superpowers/specs/
└── README.md
```

## 7. 领域模块职责

- **auth**:注册、登录、刷新令牌、退出、邮箱验证、找回密码
- **user**:个人资料、头像上传、关注用户/取消关注、用户主页
- **forum**:版块列表/详情、发帖、帖子详情/列表、回复(楼中楼)、点赞、收藏、置顶/精华、计数
- **search**:全文检索、热词缓存、分页
- **notification**:通知生成(回复/点赞/@)、通知列表、未读数、标记已读;预留 WebSocket 接口
- **message**:私信会话、发送私信、未读数、标记已读
- **admin**:角色鉴权(版主/管理员)、举报处理、审核(删帖/移帖/屏蔽)、封禁/解封用户、敏感词增删改、操作审计
- **task**:asynq 任务注册与处理(发邮件、写通知、更新索引、缓存失效)
- **mailer**:`Mailer` 接口 + SMTP 实现,后续可扩展阿里云 DirectMail 等

## 8. 数据模型

约定:主键统一 BIGINT 自增;所有表带 `created_at`/`updated_at`;users、threads、posts 用软删除(`deleted_at`),便于审计与恢复。

| 表 | 关键字段 |
| --- | --- |
| users | username、email、password_hash、role(user/mod/admin)、status(normal/banned)、avatar_url、bio、email_verified_at |
| boards | name、slug、description、sort_order、is_visible |
| threads | board_id、author_id、title、content、status(normal/auditing/hidden)、is_sticky、is_essence、view_count、reply_count、like_count、last_replied_at、last_replier_id |
| posts | thread_id、author_id、parent_id(楼中楼)、content、status、like_count |
| likes | user_id、target_type(thread/post)、target_id、唯一约束(user+target) |
| favorites | user_id、thread_id、唯一约束 |
| follows | follower_id、followee_id、唯一约束 |
| notifications | recipient_id、actor_id、type(reply/like/mention)、ref_type、ref_id、is_read |
| messages | sender_id、recipient_id、content、is_read、read_at |
| reports | reporter_id、target_type(thread/post/user)、target_id、reason、status(pending/processed/rejected)、handled_by、handled_at |
| moderation_logs | operator_id、action、target_type、target_id、reason、detail(jsonb) |
| sensitive_words | word、is_enabled |
| refresh_tokens | user_id、token_hash、expires_at、revoked_at、user_agent、ip |

计数策略:帖子的浏览/回复/点赞计数以数据库为准,点赞/未读等高频计数先用 Redis 缓存,定期落库。

## 9. 核心数据流

统一原则:**同步返回、异步收尾**。请求内只做必要事务,重操作入 asynq 队列。

- **注册**:校验(用户名/邮箱唯一、密码强度)→ argon2id 哈希 → 写入 users → 异步发验证邮件。`EMAIL_VERIFICATION_REQUIRED=false` 时跳过验证,注册即用(测试环境)
- **登录**:校验密码 + 账号状态(封禁拦截)→ 签发 15 分钟 access token + 30 天 refresh token(哈希入库)→ 返回令牌对
- **发帖**:鉴权 → 参数校验 → 敏感词过滤(命中返回明确错误)→ 事务写 threads + 计数 → 返回 201;异步更新搜索索引、失效缓存
- **回复**:事务写 posts + 更新 reply_count/last_replied_at → 返回;异步通知楼主、解析 @昵称并通知被提及者、更新索引
- **点赞/收藏**:唯一约束防重复 → Redis 计数更新 → 异步通知被点赞者
- **私信**:写入 messages → Redis 未读计数 +1 → 返回;读取时标记已读
- **找回密码**:生成一次性重置 token(短时效)→ 异步发邮件 → 重置后立即失效并撤销 refresh token
- **搜索**:清洗参数 → 查热词缓存 → tsquery 检索(标题权重高)→ 分页返回 → 写缓存
- **举报与审核**:写入 pending → 异步通知管理员 → 管理员处理(删除=软删除/移版块/驳回/封禁)→ 写 moderation_logs 审计
- **通知**:只存数据,未读数走 Redis,前端 REST 拉取;WebSocket 网关第一期只留接口

## 10. API 约定与错误处理

- 前缀:`/api/v1`,健康检查 `/healthz`、`/readyz`,文档 `/swagger/*`
- 统一响应:`{ code, message, data, request_id }`
- 业务错误码按领域分组(`auth_*`、`forum_*` 等),HTTP 状态码粗粒度映射:400/401/403/404/409/429/500
- 校验错误返回字段级提示
- GORM 错误统一映射:记录不存在 → 404,唯一冲突 → 409
- 全局 panic recovery 中间件,兜底 500 并带 request_id

## 11. 安全设计

- 密码 argon2id;access token 15 分钟 + refresh token 30 天可撤销
- Redis 限流:登录/注册/发帖/搜索分别限流,登录连续失败加锁
- 邮箱验证与图形验证码均为配置开关:生产强制开启、测试可关;图形验证码第一期采用简单自研实现(算术/字符图),生产默认开启,第三方(极验/腾讯防水墙)后续接入
- 敏感词过滤:Aho-Corasick 内存词库,支持后台增删、即时生效
- CORS 白名单、安全响应头、GORM 参数化查询防注入;内容原文存储,转义交给前端
- 权限模型:普通用户/版主/管理员三级,中间件校验;资源操作校验所有权

## 12. 可观测性与运维

- slog JSON 结构化日志,request_id 贯穿请求
- Prometheus 指标:请求量/延迟分布、DB 与 Redis 连接池、任务队列积压
- 健康检查 `/healthz`(存活)、`/readyz`(依赖就绪)
- 优雅停机:先停接收请求,再等 worker 收尾

## 13. 测试策略

- 单元测试:service 层与工具模块(敏感词、JWT、密码哈希、校验),仓库层用 mock
- 集成测试:真实 PostgreSQL + Redis(本地原生安装或 CI services,不依赖 Docker),覆盖注册 → 登录 → 发帖 → 回复 → 通知 → 举报 → 审核 → 搜索全链路
- 接口测试:httptest 验证路由、鉴权、权限
- 核心业务覆盖率目标 70%+
- CI:GitHub Actions 执行 lint、go vet、单元测试、集成测试、构建

## 14. 交付物与部署(裸机)

第一期交付:

- 完整 REST API 源码(server / worker / migrate 三个命令)
- OpenAPI/Swagger 文档 + 内置 Swagger UI
- README:架构说明、快速开始、配置说明
- 裸机部署文档 `deploy/README.md`:编译、初始化数据库、迁移与 seed、环境变量、nginx 反向代理、开机自启、备份建议
- systemd 单元:`deploy/systemd/server.service`、`deploy/systemd/worker.service`
- nginx 配置示例:`deploy/nginx/bbs.conf`
- `.env.example` + golang-migrate SQL 迁移与 seed(初始版块、初始管理员、初始敏感词)
- `deploy/docker/README.md` 占位说明:记录后续 Docker 化的迁移步骤与注意事项

裸机部署拓扑(后续 Docker 化时保持一致):

```text
nginx(443/TLS) → server(8080) + worker(消费 asynq)
                    ├── PostgreSQL(5432)
                    └── Redis(6379)
```

## 15. 后续演进(第二期)

- 运营玩法:积分/等级、签到、排行榜、投票帖
- 完整附件能力:批量图片/文件上传、对象存储、头像裁剪
- WebSocket 实时通知
- 第三方登录(微信/QQ/GitHub)
- Docker 化部署(Dockerfile + docker-compose,结构与裸机保持一致)
- 独立搜索引擎(Meilisearch/Elasticsearch)替换 Postgres FTS
