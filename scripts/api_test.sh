#!/usr/bin/env bash
#
# BBS API 全接口冒烟测试
#
# 用法:
#   scripts/api_test.sh
#
# 可选环境变量(默认值见下):
#   DATABASE_URL  PostgreSQL 连接串
#   REDIS_ADDR    Redis/Valkey 地址
#   PORT          测试服务监听端口(默认 18080)
#   JWT_SECRET    测试用 JWT 密钥
#   UPLOAD_DIR    头像上传目录(默认临时目录)
#
# 前置依赖: make/go/curl/jq/base64, 以及可达的 PostgreSQL 与 Redis。
#
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DATABASE_URL="${DATABASE_URL:-postgres://bbs:bbs@localhost:5432/bbs?sslmode=disable}"
REDIS_ADDR="${REDIS_ADDR:-localhost:6379}"
PORT="${PORT:-18080}"
BASE="http://127.0.0.1:${PORT}"
JWT_SECRET="${JWT_SECRET:-api-test-secret}"
UPLOAD_DIR="${UPLOAD_DIR:-$(mktemp -d /tmp/bbs-api-upload-XXXX)}"
WORK_DIR="$(mktemp -d /tmp/bbs-api-test-XXXX)"
SERVER_PID=""
PASS=0
FAIL=0
FAILED=()

STATUS=""
BODY=""
RESP_FILE="$WORK_DIR/response.json"

log() { printf '[%s] %s\n' "$(date +%H:%M:%S)" "$*"; }

cleanup() {
  if [[ -n "$SERVER_PID" ]] && kill -0 "$SERVER_PID" 2>/dev/null; then
    kill "$SERVER_PID" 2>/dev/null || true
    wait "$SERVER_PID" 2>/dev/null || true
  fi
  rm -rf "$WORK_DIR"
  if [[ "${UPLOAD_DIR:-}" == /tmp/bbs-api-upload-* ]]; then
    rm -rf "$UPLOAD_DIR"
  fi
}
trap cleanup EXIT

check() {
  local name=$1 expected=$2 actual=$3
  if [[ "$expected" == "$actual" ]]; then
    PASS=$((PASS + 1))
    log "PASS  $name"
  else
    FAIL=$((FAIL + 1))
    FAILED+=("$name")
    log "FAIL  $name (expected=$expected, actual=$actual)"
  fi
}

api() {
  local method=$1 path=$2 token=${3:-} body=${4:-} ctype=${5:-application/json}
  local args=(-sS -o "$RESP_FILE" -w '%{http_code}' -X "$method" "$BASE$path")
  if [[ -n "$token" ]]; then
    args+=(-H "Authorization: Bearer $token")
  fi
  if [[ -n "$body" ]]; then
    args+=(-H "Content-Type: $ctype" --data-binary "$body")
  fi
  STATUS="$(curl "${args[@]}")"
  BODY="$(cat "$RESP_FILE")"
}

field() { jq -r "$1" <<<"$BODY"; }

login() { # username password
  api POST /api/v1/auth/login "" "$(jq -nc --arg u "$1" --arg p "$2" '{username_or_email:$u,password:$p}')"
}

log "== 构建并准备环境 =="
(cd "$ROOT" && make build >/dev/null)

log "== 执行数据库迁移 =="
DATABASE_URL="$DATABASE_URL" "$ROOT/bin/migrate"

TS="$(date +%s)$((RANDOM % 1000))"
UNAME="api${TS}"
UNAME_NEW="${UNAME}_new"
EMAIL_A="${UNAME}@example.com"
EMAIL_B="apib${TS}@example.com"
UNAME_B="apib${TS}"
ADMIN_USER="adm${TS}"
ADMIN_PASS="AdminPass123"
ADMIN_EMAIL="${ADMIN_USER}@example.com"

log "== 创建初始管理员 =="
ADMIN_USERNAME="$ADMIN_USER" ADMIN_PASSWORD="$ADMIN_PASS" ADMIN_EMAIL="$ADMIN_EMAIL" \
  DATABASE_URL="$DATABASE_URL" "$ROOT/bin/initadmin"

log "== 启动服务(PORT=$PORT, EMAIL_VERIFICATION_REQUIRED=false) =="
DATABASE_URL="$DATABASE_URL" \
REDIS_ADDR="$REDIS_ADDR" \
JWT_SECRET="$JWT_SECRET" \
HTTP_ADDR=":$PORT" \
APP_BASE_URL="$BASE" \
CORS_ALLOWED_ORIGINS='*' \
EMAIL_VERIFICATION_REQUIRED=false \
CAPTCHA_ENABLED=false \
UPLOAD_DIR="$UPLOAD_DIR" \
"$ROOT/bin/server" >"$WORK_DIR/server.log" 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 60); do
  if curl -sf "$BASE/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.5
done
if ! curl -sf "$BASE/healthz" >/dev/null 2>&1; then
  log "服务启动失败,server.log:"
  tail -50 "$WORK_DIR/server.log" || true
  exit 1
fi

log "== 基础设施 =="
api GET /healthz
check "healthz" 200 "$STATUS"
api GET /readyz
check "readyz" 200 "$STATUS"
api GET /api/docs/openapi.yaml
check "openapi 文档" 200 "$STATUS"
api GET /api/docs/openapi-v2.yaml
check "openapi v2 文档" 200 "$STATUS"
api GET /metrics
check "metrics" 200 "$STATUS"
api GET /api/v1/not-exist
check "404 兜底" 404 "$STATUS"

log "== 认证 =="
api GET /api/v1/auth/captcha
check "验证码" 200 "$STATUS"
check "验证码 ID 非空" ok "$(field '.data.captcha_id != "" and .data.image != "" | if . then "ok" else "empty" end')"

api POST /api/v1/auth/register "" "$(jq -nc --arg u "$UNAME" --arg e "$EMAIL_A" '{username:$u,email:$e,password:"Password123"}')"
check "注册" 201 "$STATUS"
A_ID="$(field '.data.id')"

api POST /api/v1/auth/register "" "$(jq -nc --arg u "$UNAME" --arg e "$EMAIL_A" '{username:$u,email:$e,password:"Password123"}')"
check "重复注册 409" 409 "$STATUS"

api POST /api/v1/auth/register "" "$(jq -nc --arg u "$UNAME_B" --arg e "$EMAIL_B" '{username:$u,email:$e,password:"Password123"}')"
check "注册用户B" 201 "$STATUS"
B_ID="$(field '.data.id')"

login "$UNAME" "Password123"
check "登录" 200 "$STATUS"
A_TOKEN="$(field '.data.access_token')"
A_REFRESH="$(field '.data.refresh_token')"
check "登录返回 access_token" ok "$([ -n "$A_TOKEN" ] && echo ok || echo empty)"

login "$UNAME_B" "Password123"
B_TOKEN="$(field '.data.access_token')"

log "== 用户 =="
api GET /api/v1/users/me "$A_TOKEN"
check "我的资料" 200 "$STATUS"
check "资料含用户名" "$UNAME" "$(field '.data.username')"

api PUT /api/v1/users/me "$A_TOKEN" "$(jq -nc --arg u "$UNAME_NEW" '{username:$u,bio:"API 测试签名"}')"
check "修改资料(用户名+签名)" 200 "$STATUS"
api GET /api/v1/users/me "$A_TOKEN"
check "新用户名生效" "$UNAME_NEW" "$(field '.data.username')"

printf '%s' 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==' | base64 -d >"$WORK_DIR/avatar.png"
STATUS="$(curl -sS -o "$RESP_FILE" -w '%{http_code}' -X POST "$BASE/api/v1/users/me/avatar" \
  -H "Authorization: Bearer $A_TOKEN" -F "file=@$WORK_DIR/avatar.png")"
BODY="$(cat "$RESP_FILE")"
check "上传头像" 200 "$STATUS"
check "头像 URL 非空" ok "$([ -n "$(field '.data.avatar_url')" ] && echo ok || echo empty)"
STATUS="$(curl -sS -o "$RESP_FILE" -w '%{http_code}' -X POST "$BASE/api/v2/users/me/avatar" \
  -H "Authorization: Bearer $A_TOKEN" \
  -F "file=@$WORK_DIR/avatar.png" -F "crop_x=0" -F "crop_y=0" -F "crop_width=1" -F "crop_height=1")"
BODY="$(cat "$RESP_FILE")"
check "头像裁剪参数过小 400" 400 "$STATUS"

api GET "/api/v1/users/$A_ID"
check "公开主页" 200 "$STATUS"
api GET "/api/v1/users/$A_ID/threads"
check "用户帖子列表" 200 "$STATUS"
api GET "/api/v1/users/$A_ID/posts"
check "用户回复列表" 200 "$STATUS"

log "== 版块与帖子 =="
api GET /api/v1/boards
check "版块列表" 200 "$STATUS"
api GET /api/v1/boards/general
check "版块详情" 200 "$STATUS"

THREAD_TITLE="API测试标题${TS}"
THREAD_CONTENT="API 测试正文 ${TS}"
api POST /api/v1/threads "$A_TOKEN" "$(jq -nc --arg t "$THREAD_TITLE" --arg c "$THREAD_CONTENT" '{board_slug:"general",title:$t,content:$c}')"
check "发帖" 201 "$STATUS"
THREAD_ID="$(field '.data.id')"

api GET /api/v1/threads
check "帖子列表" 200 "$STATUS"
api GET "/api/v1/threads/$THREAD_ID" "$A_TOKEN"
check "帖子详情" 200 "$STATUS"
api PUT "/api/v1/threads/$THREAD_ID" "$A_TOKEN" "$(jq -nc --arg t "${THREAD_TITLE}_改" --arg c "$THREAD_CONTENT" '{board_slug:"general",title:$t,content:$c}')"
check "编辑帖子" 200 "$STATUS"

api POST "/api/v1/threads/$THREAD_ID/posts" "$A_TOKEN" "$(jq -nc '{content:"一楼回复"}')"
check "回复" 201 "$STATUS"
POST1_ID="$(field '.data.id')"
api GET "/api/v1/threads/$THREAD_ID/posts"
check "回复列表" 200 "$STATUS"
api POST "/api/v1/threads/$THREAD_ID/posts" "$A_TOKEN" "$(jq -nc --argjson p "$POST1_ID" '{content:"楼中楼回复",parent_id:$p}')"
check "楼中楼回复" 201 "$STATUS"
POST2_ID="$(field '.data.id')"
api PATCH "/api/v1/posts/$POST2_ID" "$A_TOKEN" "$(jq -nc '{content:"楼中楼回复(已编辑)"}')"
check "编辑回复" 200 "$STATUS"

api POST "/api/v1/threads/$THREAD_ID/like" "$A_TOKEN"
check "帖子点赞" 200 "$STATUS"
api POST "/api/v1/posts/$POST2_ID/like" "$A_TOKEN"
check "回复点赞" 200 "$STATUS"
api POST "/api/v1/threads/$THREAD_ID/favorite" "$A_TOKEN"
check "收藏帖子" 200 "$STATUS"
api GET /api/v1/users/me/favorites "$A_TOKEN"
check "我的收藏" 200 "$STATUS"
check "收藏包含目标帖" ok "$([ "$(jq --argjson id "$THREAD_ID" '[.data.items[]|select(.id==$id)]|length' <<<"$BODY")" -ge 1 ] && echo ok || echo empty)"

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

log "== 运营玩法 =="
api POST /api/v2/checkin "$A_TOKEN"
check "签到" 200 "$STATUS"
check "签到连续 1 天" 1 "$(field '.data.streak')"
api POST /api/v2/checkin "$A_TOKEN"
check "重复签到 400" 400 "$STATUS"
api GET /api/v2/users/me/points "$A_TOKEN"
check "我的积分" 200 "$STATUS"
api GET /api/v2/leaderboard/points "$A_TOKEN"
check "积分排行榜" 200 "$STATUS"

api POST /api/v2/polls "$A_TOKEN" "$(jq -nc --arg t "投票测试${TS}" '{board_slug:"general",title:$t,content:"选一个",options:["A","B"]}')"
check "创建投票帖" 201 "$STATUS"
POLL_ID="$(field '.data.poll.id')"
api GET "/api/v2/polls/$POLL_ID" "$A_TOKEN"
check "投票详情" 200 "$STATUS"
OPTION_ID="$(field '.data.options[0].id')"
api POST "/api/v2/polls/$POLL_ID/vote" "$A_TOKEN" "$(jq -nc --argjson o "$OPTION_ID" '{option_id:$o}')"
check "投票" 200 "$STATUS"
api POST "/api/v2/polls/$POLL_ID/vote" "$A_TOKEN" "$(jq -nc --argjson o "$OPTION_ID" '{option_id:$o}')"
check "重复投票 400" 400 "$STATUS"

api POST /api/v1/threads "$A_TOKEN" "$(jq -nc --arg t "付费资源${TS}" --arg c "正文" '{board_slug:"general",title:$t,content:$c,resource:{type:"text",price:1000,text_content:"secret"}}')"
check "创建付费资源帖" 201 "$STATUS"
RES_THREAD_ID="$(field '.data.id')"
api GET "/api/v1/threads/$RES_THREAD_ID" "$B_TOKEN"
check "他人视角资源锁定" true "$(field '.data.resource.locked')"
api POST "/api/v2/threads/$RES_THREAD_ID/unlock" "$B_TOKEN"
check "积分不足解锁 400" 400 "$STATUS"

log "== 互动:关注/私信/通知 =="
api POST "/api/v1/users/$B_ID/follow" "$A_TOKEN"
check "关注用户B" 200 "$STATUS"
api GET "/api/v1/users/$B_ID/followers"
check "粉丝列表" 200 "$STATUS"
check "粉丝包含A" ok "$([ "$(jq --argjson id "$A_ID" '[.data.items[]|select(.==$id)]|length' <<<"$BODY")" -ge 1 ] && echo ok || echo empty)"
api GET "/api/v1/users/$A_ID/following"
check "关注列表" 200 "$STATUS"

api POST /api/v1/users/me/messages "$A_TOKEN" "$(jq -nc --argjson r "$B_ID" '{recipient_id:$r,content:"你好,测试私信"}')"
check "发送私信" 201 "$STATUS"
MSG_ID="$(field '.data.id')"
api GET /api/v1/users/me/messages "$B_TOKEN"
check "私信会话列表" 200 "$STATUS"
api GET /api/v1/users/me/messages/unread-count "$B_TOKEN"
check "私信未读数" 200 "$STATUS"
api GET "/api/v1/users/me/messages/with/$A_ID" "$B_TOKEN"
check "会话详情" 200 "$STATUS"
api POST "/api/v1/users/me/messages/$MSG_ID/read" "$B_TOKEN"
check "私信已读" 200 "$STATUS"
api DELETE "/api/v1/users/me/messages/with/$A_ID" "$B_TOKEN"
check "删除会话" 200 "$STATUS"
api GET "/api/v1/users/me/messages/with/$A_ID" "$B_TOKEN"
check "删除后会话为空" 0 "$(field '.data.total')"

api GET /api/v1/users/me/notifications "$A_TOKEN"
check "通知列表" 200 "$STATUS"
api GET /api/v1/users/me/notifications/unread-count "$A_TOKEN"
check "通知未读数" 200 "$STATUS"
api POST /api/v1/users/me/notifications/read-all "$A_TOKEN"
check "通知全部已读" 200 "$STATUS"
api POST /api/v1/users/me/notifications/999999999/read "$A_TOKEN"
check "通知单条已读(不存在 404)" 404 "$STATUS"
api DELETE /api/v1/users/me/notifications/999999999 "$A_TOKEN"
check "通知删除(不存在 404)" 404 "$STATUS"

log "== 搜索 =="
api GET "/api/v1/search?q=${THREAD_TITLE}"
check "搜索" 200 "$STATUS"
check "搜索有结果" ok "$([ "$(jq '.data.items|length' <<<"$BODY")" -ge 1 ] && echo ok || echo empty)"

log "== 举报与治理 =="
api POST /api/v1/reports "$A_TOKEN" "$(jq -nc --argjson t "$THREAD_ID" '{target_type:"thread",target_id:$t,reason:"API 测试举报"}')"
check "创建举报" 201 "$STATUS"
REPORT_ID="$(field '.data.id')"

login "$ADMIN_USER" "$ADMIN_PASS"
check "管理员登录" 200 "$STATUS"
ADMIN_TOKEN="$(field '.data.access_token')"
api PUT "/api/v2/admin/point-rules/thread_create" "$ADMIN_TOKEN" "$(jq -nc '{points:6,enabled:true}')"
check "更新积分规则" 200 "$STATUS"
api POST "/api/v2/admin/users/$B_ID/points" "$ADMIN_TOKEN" "$(jq -nc '{change:2000,remark:"冒烟测试加分"}')"
check "手动加分" 200 "$STATUS"
api POST "/api/v2/threads/$RES_THREAD_ID/unlock" "$B_TOKEN"
check "解锁付费资源" 200 "$STATUS"
check "资源已解锁" false "$(field '.data.locked')"

api GET "/api/v1/admin/reports?status=pending" "$ADMIN_TOKEN"
check "举报列表" 200 "$STATUS"
api POST "/api/v1/admin/reports/$REPORT_ID/process" "$ADMIN_TOKEN" "$(jq -nc '{action:"dismiss",note:"测试处理"}')"
check "处理举报" 200 "$STATUS"
api GET /api/v1/admin/logs "$ADMIN_TOKEN"
check "审计日志" 200 "$STATUS"

log "== 管理后台 =="
BOARD_NAME="API测试版块${TS}"
BOARD_SLUG="slg${TS}"
api POST /api/v1/admin/boards "$ADMIN_TOKEN" "$(jq -nc --arg n "$BOARD_NAME" --arg s "$BOARD_SLUG" '{name:$n,slug:$s,description:"测试用版块"}')"
check "创建版块" 201 "$STATUS"
BOARD_ID="$(field '.data.id')"
api PATCH "/api/v1/admin/boards/$BOARD_ID" "$ADMIN_TOKEN" "$(jq -nc --arg n "${BOARD_NAME}_改" '{name:$n}')"
check "编辑版块" 200 "$STATUS"
api GET /api/v1/admin/boards "$ADMIN_TOKEN"
check "管理版块列表" 200 "$STATUS"
api POST "/api/v1/admin/threads/$THREAD_ID/sticky" "$ADMIN_TOKEN" "$(jq -nc '{value:true}')"
check "设置置顶" 200 "$STATUS"
api POST "/api/v1/admin/threads/$THREAD_ID/essence" "$ADMIN_TOKEN" "$(jq -nc '{value:true}')"
check "设置精华" 200 "$STATUS"
api POST "/api/v1/admin/threads/$THREAD_ID/move" "$ADMIN_TOKEN" "$(jq -nc --arg s "$BOARD_SLUG" '{board_slug:$s}')"
check "移帖" 200 "$STATUS"
api POST "/api/v1/admin/threads/$THREAD_ID/move" "$ADMIN_TOKEN" "$(jq -nc '{board_slug:"general"}')"
check "移帖回原版块" 200 "$STATUS"
api GET /api/v1/admin/users "$ADMIN_TOKEN"
check "管理用户列表" 200 "$STATUS"
api GET /api/v1/admin/threads "$ADMIN_TOKEN"
check "管理帖子列表" 200 "$STATUS"
api GET /api/v1/admin/posts "$ADMIN_TOKEN"
check "管理回复列表" 200 "$STATUS"
api GET /api/v1/admin/stats "$ADMIN_TOKEN"
check "管理统计" 200 "$STATUS"

WORD="测试敏感词${TS}"
api POST /api/v1/admin/sensitive-words "$ADMIN_TOKEN" "$(jq -nc --arg w "$WORD" '{word:$w}')"
check "新增敏感词" 201 "$STATUS"
WORD_ID="$(field '.data.id')"
api GET /api/v1/admin/sensitive-words "$ADMIN_TOKEN"
check "敏感词列表" 200 "$STATUS"
api DELETE "/api/v1/admin/sensitive-words/$WORD_ID" "$ADMIN_TOKEN"
check "删除敏感词" 200 "$STATUS"

api POST "/api/v1/admin/users/$B_ID/ban" "$ADMIN_TOKEN" "$(jq -nc '{reason:"API 测试封禁"}')"
check "封禁用户" 200 "$STATUS"
login "$UNAME_B" "Password123"
check "封禁后登录 403" 403 "$STATUS"
api POST "/api/v1/admin/users/$B_ID/unban" "$ADMIN_TOKEN" "$(jq -nc '{reason:"测试解封"}')"
check "解封用户" 200 "$STATUS"
login "$UNAME_B" "Password123"
check "解封后登录" 200 "$STATUS"

api POST /api/v1/threads "$A_TOKEN" "$(jq -nc --arg t "待删除帖${TS}" --arg c "待删除正文" '{board_slug:"general",title:$t,content:$c}')"
check "创建待删帖2" 201 "$STATUS"
THREAD2_ID="$(field '.data.id')"
api DELETE "/api/v1/threads/$THREAD2_ID" "$A_TOKEN"
check "删除自己的帖子" 200 "$STATUS"

api POST /api/v1/threads "$A_TOKEN" "$(jq -nc --arg t "治理删除帖${TS}" --arg c "治理删除正文" '{board_slug:"general",title:$t,content:$c}')"
check "创建治理删除帖" 201 "$STATUS"
THREAD3_ID="$(field '.data.id')"
api POST "/api/v1/admin/threads/$THREAD3_ID/delete" "$ADMIN_TOKEN"
check "治理删除帖子" 200 "$STATUS"

api POST "/api/v1/threads/$THREAD_ID/posts" "$A_TOKEN" "$(jq -nc '{content:"治理删除回复"}')"
check "创建治理删除回复" 201 "$STATUS"
POST3_ID="$(field '.data.id')"
api POST "/api/v1/admin/posts/$POST3_ID/delete" "$ADMIN_TOKEN"
check "治理删除回复" 200 "$STATUS"

api DELETE "/api/v1/admin/boards/$BOARD_ID" "$ADMIN_TOKEN"
check "删除空版块" 200 "$STATUS"

log "== 邮箱与密码安全 =="
api POST /api/v1/auth/resend-verification "" "$(jq -nc --arg e "$EMAIL_A" '{email:$e}')"
check "重发验证邮件(开关关闭仍 200)" 200 "$STATUS"
api POST /api/v1/auth/verify-email "" "$(jq -nc '{token:"invalid-token"}')"
check "无效验证 token 400" 400 "$STATUS"
api POST /api/v1/auth/forgot-password "" "$(jq -nc --arg e "$EMAIL_A" '{email:$e}')"
check "忘记密码" 200 "$STATUS"
api POST /api/v1/auth/reset-password "" "$(jq -nc '{token:"invalid-token",new_password:"NewPass1234"}')"
check "无效重置 token 400" 400 "$STATUS"

api POST /api/v1/auth/change-password "$A_TOKEN" "$(jq -nc '{old_password:"Password123",new_password:"NewPass1234"}')"
check "修改密码" 200 "$STATUS"
login "$UNAME_NEW" "Password123"
check "旧密码登录 401" 401 "$STATUS"
login "$UNAME_NEW" "NewPass1234"
check "新密码登录" 200 "$STATUS"
A_TOKEN="$(field '.data.access_token')"
A_REFRESH="$(field '.data.refresh_token')"

api POST /api/v1/auth/refresh "" "$(jq -nc --arg r "$A_REFRESH" '{refresh_token:$r}')"
check "刷新令牌" 200 "$STATUS"
A_REFRESH="$(field '.data.refresh_token')"
api POST /api/v1/auth/logout "" "$(jq -nc --arg r "$A_REFRESH" '{refresh_token:$r}')"
check "退出登录" 200 "$STATUS"

log ""
log "== 汇总: PASS=$PASS FAIL=$FAIL =="
if [[ "$FAIL" -gt 0 ]]; then
  log "失败项:"
  for name in "${FAILED[@]}"; do
    log "  - $name"
  done
  exit 1
fi
log "全部 API 测试通过"
