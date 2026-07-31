CREATE TABLE boards (
    id BIGSERIAL PRIMARY KEY,
    name VARCHAR(32) NOT NULL,
    slug VARCHAR(32) NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    icon VARCHAR(255) NOT NULL DEFAULT '',
    sort_order INT NOT NULL DEFAULT 0,
    is_visible BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE threads (
    id BIGSERIAL PRIMARY KEY,
    board_id BIGINT NOT NULL REFERENCES boards(id),
    author_id BIGINT NOT NULL REFERENCES users(id),
    title VARCHAR(100) NOT NULL,
    content TEXT NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'normal',
    is_sticky BOOLEAN NOT NULL DEFAULT FALSE,
    is_essence BOOLEAN NOT NULL DEFAULT FALSE,
    view_count BIGINT NOT NULL DEFAULT 0,
    reply_count INT NOT NULL DEFAULT 0,
    like_count INT NOT NULL DEFAULT 0,
    last_replied_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_replier_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ
);
CREATE INDEX idx_threads_board_created ON threads (board_id, created_at DESC);
CREATE INDEX idx_threads_board_sticky_last ON threads (board_id, is_sticky DESC, last_replied_at DESC);
CREATE INDEX idx_threads_author ON threads (author_id);

CREATE TABLE posts (
    id BIGSERIAL PRIMARY KEY,
    thread_id BIGINT NOT NULL REFERENCES threads(id),
    author_id BIGINT NOT NULL REFERENCES users(id),
    parent_id BIGINT,
    content TEXT NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'normal',
    like_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ
);
CREATE INDEX idx_posts_thread_created ON posts (thread_id, created_at);
CREATE INDEX idx_posts_parent ON posts (parent_id);

CREATE TABLE likes (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    target_type VARCHAR(16) NOT NULL,
    target_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, target_type, target_id)
);
CREATE INDEX idx_likes_target ON likes (target_type, target_id);

CREATE TABLE favorites (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    thread_id BIGINT NOT NULL REFERENCES threads(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, thread_id)
);
CREATE INDEX idx_favorites_user ON favorites (user_id);

INSERT INTO boards (name, slug, description, sort_order) VALUES
('综合讨论', 'general', '闲聊灌水,什么都可以聊', 1),
('技术交流', 'tech', '技术问题与经验分享', 2),
('资源分享', 'resources', '资料、工具、素材分享', 3),
('站务反馈', 'feedback', '意见建议与问题反馈', 4)
ON CONFLICT (slug) DO NOTHING;
