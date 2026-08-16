ALTER TABLE users ADD COLUMN points_balance INT NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN total_earned INT NOT NULL DEFAULT 0;
ALTER TABLE threads ADD COLUMN thread_type VARCHAR(16) NOT NULL DEFAULT 'normal';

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

INSERT INTO point_rules (action, name, points, enabled) VALUES
('thread_create', '发帖', 5, true),
('post_create', '回复', 2, true),
('checkin', '每日签到', 1, true),
('like_received', '被点赞', 1, true),
('favorite_received', '被收藏', 2, true),
('essence', '帖子加精', 10, true);

INSERT INTO levels (level, min_points, title) VALUES
(1, 0, '新手'), (2, 100, '见习'), (3, 300, '初级'), (4, 600, '中级'),
(5, 1000, '高级'), (6, 1600, '资深'), (7, 2400, '精英'), (8, 3400, '达人'),
(9, 4600, '大师'), (10, 6000, '传奇');
