# BBS 二期：运营玩法（积分/等级、签到、排行榜、投票帖、附件付费解锁）设计文档

- 日期：2026-08-16
- 状态：已确认（待用户 review）
- 技术栈：Go + Fiber v3 + GORM + PostgreSQL + Redis + Docker Compose

## 1. 背景与目标

二期继续完善运营能力：

- 积分与等级：积分可赚取、可消耗、可后台配置；
- 每日签到与连续签到奖励；
- 积分/签到排行榜；
- 投票帖（论坛帖子的一种类型）；
- 帖子附件付费解锁：文件、外链或文本资源，未购买用户看不到真实内容，购买后永久解锁。

所有二期接口继续追加到独立 OpenAPI v2 文档，一期 OpenAPI 主文档不动。

## 2. 非目标

- 不做积分商城、徽章、头像框等兑换体系；
- 不做退款、积分过期、防刷风控；
- 不做投票加权（一票一权）；
- 不做作者分成（用户购买附件时作者不自动获得积分，后续可加）；
- 不做 WebSocket 实时通知、第三方登录、独立搜索引擎。

## 3. 总体架构

延续模块化单体，新增三个领域包：

- `internal/points`：积分规则/等级/账本/签到/排行榜；
- `internal/poll`：投票帖；
- `internal/resource`：帖子资源附件与付费解锁。

`forum` 与 `attachment` 通过依赖注入调用上述服务，保持现有模块边界。

## 4. 数据模型

新增迁移 `000008_operations`：

### 4.1 用户与帖子扩展

```sql
ALTER TABLE users ADD COLUMN points_balance INT NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN total_earned INT NOT NULL DEFAULT 0;
ALTER TABLE threads ADD COLUMN thread_type VARCHAR(16) NOT NULL DEFAULT 'normal';
```

- `points_balance`：可消耗余额；
- `total_earned`：累计获得积分，只增不减，决定等级；
- `thread_type`：`normal` 或 `poll`。

### 4.2 积分规则与等级

```sql
CREATE TABLE point_rules (
    id         BIGSERIAL PRIMARY KEY,
    action     VARCHAR(64) NOT NULL UNIQUE,
    name       VARCHAR(64) NOT NULL,
    points     INT NOT NULL,
    enabled    BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE levels (
    level      INT PRIMARY KEY,
    min_points INT NOT NULL,
    title      VARCHAR(64) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

Seed 规则（后台可改数值/开关）：

| action | 名称 | 默认积分 |
| --- | --- | --- |
| thread_create | 发帖 | 5 |
| post_create | 回复 | 2 |
| checkin | 每日签到 | 1 |
| like_received | 被点赞 | 1 |
| favorite_received | 被收藏 | 2 |
| essence | 帖子加精 | 10 |

Seed 等级（按 `total_earned`）：

| 等级 | 累计积分下限 | 称号 |
| --- | --- | --- |
| 1 | 0 | 新手 |
| 2 | 100 | 见习 |
| 3 | 300 | 初级 |
| 4 | 600 | 中级 |
| 5 | 1000 | 高级 |
| 6 | 1600 | 资深 |
| 7 | 2400 | 精英 |
| 8 | 3400 | 达人 |
| 9 | 4600 | 大师 |
| 10 | 6000 | 传奇 |

### 4.3 积分明细与签到

```sql
CREATE TABLE point_transactions (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT NOT NULL REFERENCES users(id),
    change        INT NOT NULL,
    balance_after INT NOT NULL,
    action        VARCHAR(64) NOT NULL,
    ref_type      VARCHAR(32) NOT NULL DEFAULT '',
    ref_id        BIGINT NOT NULL DEFAULT 0,
    remark        TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_point_tx_user ON point_transactions (user_id, created_at DESC);

CREATE TABLE checkins (
    id             BIGSERIAL PRIMARY KEY,
    user_id        BIGINT NOT NULL REFERENCES users(id),
    checkin_date   DATE NOT NULL,
    points_awarded INT NOT NULL DEFAULT 0,
    streak         INT NOT NULL DEFAULT 1,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, checkin_date)
);
```

### 4.4 帖子资源与购买记录

```sql
CREATE TABLE thread_resources (
    id                  BIGSERIAL PRIMARY KEY,
    thread_id           BIGINT NOT NULL UNIQUE REFERENCES threads(id),
    resource_type       VARCHAR(16) NOT NULL,
    file_attachment_id  BIGINT REFERENCES attachments(id),
    external_url        TEXT NOT NULL DEFAULT '',
    text_content        TEXT NOT NULL DEFAULT '',
    price               INT NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE attachment_purchases (
    id            BIGSERIAL PRIMARY KEY,
    thread_id     BIGINT NOT NULL REFERENCES threads(id),
    attachment_id BIGINT REFERENCES attachments(id),
    user_id       BIGINT NOT NULL REFERENCES users(id),
    price_paid    INT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, thread_id)
);
```

约束：

- `thread_resources.thread_id` 唯一，一帖一资源；
- `resource_type`：`file | link | text`；
- `price = 0` 表示免费资源；
- `file` 时 `file_attachment_id` 必填；`link` 时 `external_url` 必填；`text` 时 `text_content` 必填；
- 购买记录 `unique(user_id, thread_id)` 保证幂等。

### 4.5 投票帖

```sql
CREATE TABLE polls (
    id         BIGSERIAL PRIMARY KEY,
    thread_id  BIGINT NOT NULL UNIQUE REFERENCES threads(id),
    status     VARCHAR(16) NOT NULL DEFAULT 'open',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE poll_options (
    id         BIGSERIAL PRIMARY KEY,
    poll_id    BIGINT NOT NULL REFERENCES polls(id),
    content    VARCHAR(255) NOT NULL,
    vote_count INT NOT NULL DEFAULT 0,
    sort_order INT NOT NULL DEFAULT 0
);

CREATE TABLE poll_votes (
    id         BIGSERIAL PRIMARY KEY,
    poll_id    BIGINT NOT NULL REFERENCES polls(id),
    option_id  BIGINT NOT NULL REFERENCES poll_options(id),
    user_id    BIGINT NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (poll_id, user_id)
);
```

## 5. 积分引擎

### 5.1 积分规则

`points.Service` 提供：

- `Award(ctx, userID, action, refType, refID)`：读取规则，规则启用才发放；更新 `total_earned` 与 `points_balance`，写 `point_transactions`；
- `AwardTx(tx, ...)`：供发帖/回帖等主流程事务内调用；
- `DeductTx(tx, userID, amount, refType, refID)`：校验余额，不足返回 `points_insufficient`；扣除并写负数明细；
- 等级由 `total_earned` 查 `levels` 表得到，不因消耗降低。

积分发放挂接点：

- 发帖成功 → `thread_create`（事务内）；
- 回复成功 → `post_create`（事务内）；
- 被点赞/取消点赞 → 只点赞时发放 `like_received`，取消不扣回；
- 被收藏 → 只收藏时发放 `favorite_received`，取消不扣回；
- 管理员设置精华 → `essence`；
- 每日签到 → `checkin` + 连续签到加成。

### 5.2 后台配置

- `GET /api/v2/admin/point-rules`：规则列表；
- `PUT /api/v2/admin/point-rules/:action`：修改 `points` 与 `enabled`；
- `GET /api/v2/admin/levels`：等级列表；
- `PUT /api/v2/admin/levels/:level`：修改 `min_points` 与 `title`；
- `POST /api/v2/admin/users/:id/points`：手动加减分（body：`change`、`remark`），禁止把余额扣成负数。

### 5.3 用户积分接口

- `GET /api/v2/users/me/points`：返回 `balance / total_earned / level / level_title / next_level / next_min_points`；
- `GET /api/v2/users/me/point-transactions?page=&page_size=`：分页明细。

## 6. 签到

- `POST /api/v2/checkin`（登录）：当天已签返回 `already_checked_in`；
- 连续天数：昨天有签到则 `streak = 昨天streak + 1`，否则 1；
- 积分：`checkin` 规则积分 + 连续加成；连续第 3 天起每天额外 `min(streak-2, 4)` 积分；
- `GET /api/v2/checkin/status`：今日是否已签、当前连续天数、累计天数；
- `GET /api/v2/checkin/history?month=YYYY-MM`：当月签到日期列表。

## 7. 排行榜

- `GET /api/v2/leaderboard/points?type=total|weekly&limit=20`：
  - `total`：按 `total_earned` 倒序；
  - `weekly`：按本周（周一起）`point_transactions` 中正分合计倒序；
- `GET /api/v2/leaderboard/checkin?limit=20`：按当前连续签到天数倒序；
- 返回 `{rank, user_id, username, avatar_url, value}`；
- Redis 缓存 60 秒，key 形如 `bbs:lb:points:total`。

## 8. 投票帖

- `POST /api/v2/polls`（登录）：body `board_slug / title / content / options[]`（2~10 项，每项 ≤ 255 字）；创建 `thread_type=poll` 的帖子与投票；
- `GET /api/v2/polls/:id`（可选登录）：未投票用户只看到选项内容（不显示票数）；已投票用户看到票数与自己的选项；关闭后所有人可见结果；
- `POST /api/v2/polls/:id/vote`（登录）：body `option_id`；一人一票，重复投票返回 `already_voted`；成功后自增选项票数；
- `POST /api/v2/polls/:id/close`（登录）：仅作者或 admin；关闭后不可再投票；
- 帖子详情中 `thread_type=poll` 时附带 `poll` 摘要（选项、票数、状态、我的选项）。

## 9. 附件付费解锁

### 9.1 发帖/编辑

`POST /api/v1/threads` 与 `PUT /api/v1/threads/:id` 新增可选字段：

```json
{
  "resource": {
    "type": "file | link | text",
    "price": 10,
    "file_attachment_id": 12,
    "external_url": "https://pan.example.com/...",
    "text_content": "网盘密码: abc123"
  }
}
```

规则：

- `price` 默认 0（免费），必须 ≥ 0；
- `type=file` 时 `file_attachment_id` 必须属于当前作者且为可绑定附件；
- `type=link` / `type=text` 时对应字段必填且非空；
- 编辑时 `resource` 缺省表示不修改；传 `resource: null` 表示删除资源；
- 创建/更新在帖子事务内完成，与附件绑定逻辑一致。

### 9.2 可见性与访问控制

- 免费资源：所有人可见真实内容；
- 付费资源：未购买用户（含未登录）只看到 `{type, price, locked:true}`，不返回 URL / 文本 / 附件真实内容；
- 文件接口 `GET /api/v2/attachments/:id/file` 改为可选登录鉴权；若附件属于付费资源且未购买，统一返回 404；
- 已购买用户：帖子详情直接返回真实资源信息，文件接口正常流出；
- 作者本人：始终可见自己帖子的资源。

### 9.3 解锁接口

`POST /api/v2/threads/:id/unlock`（登录）：

1. 校验帖子存在且资源 `price > 0`；
2. 已购买 → 直接返回真实资源信息（不扣分）；
3. 余额不足 → `points_insufficient`；
4. 事务内：扣积分、写 `point_transactions`（action=`unlock_attachment`，change 为负数）、创建 `attachment_purchases`、返回真实资源信息；
5. 并发重复请求由 `unique(user_id, thread_id)` 保证只扣一次。

## 10. 错误码

新增：`already_checked_in`、`points_insufficient`、`already_voted`、`poll_closed`、`poll_invalid`、`resource_exists`、`resource_not_found`、`resource_invalid`、`already_unlocked`、`rule_not_found`、`level_not_found`、`points_adjust_invalid`。

## 11. OpenAPI 文档策略

- 继续使用独立 `internal/server/docs/openapi-v2.yaml`；
- 新增 tags：`points`、`checkin`、`leaderboard`、`poll`、`resource`；
- 一期 OpenAPI 主文档仍不修改；
- `docs_test.go` 保持断言两个文档可访问。

## 12. Docker 与迁移

- 新增迁移 `000008_operations`（建表 + seed）；
- `docker compose up -d --build` 自动执行迁移；无需新增基础设施服务；
- `scripts/api_test.sh` 增加运营玩法冒烟流程。

## 13. 测试策略

- 单元测试：等级换算、签到连续天数与加成、规则开关；
- 集成测试：发帖/回复/点赞/收藏/精华积分发放、签到幂等、排行榜、投票一人一票、付费资源访问控制、解锁扣分与幂等、余额不足、后台改规则；
- 接口冒烟：`make api-test` 扩展后全量通过；
- 回归：`make vet`、`make test-unit`、`make test-integration` 全部保持通过。

## 14. 风险与说明

- 积分发放为事务内或事后补偿，网络/DB 故障可能丢积分；当前接受，后续可加补偿任务；
- 排行榜与高频计数走 Redis 缓存，避免实时聚合压力；
- 付费附件防刷仅做幂等与余额校验，不做设备/IP 风控；
- 解锁不退款；作者不分成，后续运营需求再扩展。
